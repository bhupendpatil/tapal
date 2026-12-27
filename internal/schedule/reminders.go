package schedule

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const (
	commentsAfter = time.Hour        // after a post went out
	together      = 15 * time.Minute // posts that went out this close to each other share a message
	noteHour      = 9
	noteEarly     = time.Hour     // before the first post, if that is earlier than noteHour
	remindUntil   = 3 * time.Hour // later than this, a reminder is dropped
)

// mark is what a reminder was about, and what was saved about it before.
type mark struct {
	table        string
	id, was, now int64
}

func (s *Scheduler) mark(m mark, to int64) error {
	_, err := s.Store.DB.Exec(`UPDATE `+m.table+` SET reminded = ? WHERE id = ?`, to, m.id)
	return err
}

// remind sends the reminders that the user turned on. They have a way of their own, so they never hold back an alert.
// Unlike an alert, a reminder is marked as told before it is sent: one that is lost matters less than one that comes twice.
func (s *Scheduler) remind() error {
	if s.Alert == nil || s.Now().UnixMilli() < s.remindAt.Load() || !s.reminding.CompareAndSwap(false, true) {
		return nil
	}
	lines, marks, err := s.reminders()
	for _, m := range marks {
		if err == nil {
			err = s.mark(m, m.now)
		}
	}
	if err != nil || len(lines) == 0 {
		s.reminding.Store(false)
		return err
	}
	s.wg.Go(func() {
		defer s.reminding.Store(false)
		err := s.Alert(context.Background(), strings.Join(lines, "\n"))
		if err == nil {
			return
		}
		var later post.RetryLater
		if !errors.As(err, &later) {
			log.Printf("a reminder may not have arrived, and is not sent again: %v", err)
			return
		}
		log.Printf("a reminder did not arrive, and is sent again later: %v", err)
		s.remindAt.Store(s.Now().Add(alertAgain).UnixMilli())
		for _, m := range marks {
			if err := s.mark(m, m.was); err != nil {
				log.Printf("saving that a reminder was not sent: %v", err)
			}
		}
	})
	return nil
}

func (s *Scheduler) reminders() (lines []string, marks []mark, err error) {
	comments, notes, err := s.Store.Reminders()
	if err != nil {
		return nil, nil, err
	}
	if comments > 0 {
		if lines, marks, err = s.commentsDue(time.UnixMilli(comments)); err != nil {
			return nil, nil, err
		}
	}
	if notes > 0 {
		line, more, err := s.notesDue(time.UnixMilli(notes))
		if err != nil {
			return nil, nil, err
		}
		lines, marks = append(lines, line...), append(marks, more...)
	}
	return lines, marks, nil
}

// commentsDue has no links to the posts: a link leads to what a post says, and some posts are not for everyone.
func (s *Scheduler) commentsDue(since time.Time) ([]string, []mark, error) {
	due := s.Now().Add(-commentsAfter)
	from := due.Add(-remindUntil)
	if on := since.Add(-commentsAfter); on.After(from) {
		from = on
	}
	// attempt_at is when a post, or the last part of a chain, was sent. After an unclear answer it still is.
	rows, err := s.Store.DB.Query(`SELECT t.id, a.platform, t.attempt_at FROM targets t JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id
		WHERE t.status = ? AND t.reminded = 0 AND t.attempt_at >= ? AND t.attempt_at <= ? AND NOT (a.platform IN ('fb', 'ig')
			AND coalesce(CASE WHEN t.sent <> '' THEN json_extract(t.sent, '$.options.kind') ELSE json_extract(p.options, '$.kind') END, '') = 'story')
		AND NOT (a.platform = 'yt' AND (coalesce(json_extract(CASE WHEN t.sent <> '' THEN t.sent ELSE json_object('options', json(p.options)) END, '$.options.kids'), 0)
			OR coalesce(json_extract(CASE WHEN t.sent <> '' THEN t.sent ELSE json_object('options', json(p.options)) END, '$.options.visible'), '') = 'private'))
		ORDER BY t.attempt_at, t.id`, store.Published, from.UnixMilli(), due.Add(together).UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var names []string
	var marks []mark
	for rows.Next() {
		var id, at int64
		var platform string
		if err := rows.Scan(&id, &platform, &at); err != nil {
			return nil, nil, err
		}
		if len(marks) == 0 && at > due.UnixMilli() {
			return nil, nil, nil // not even the first has waited long enough
		}
		if name := platformName(platform); !slices.Contains(names, name) {
			names = append(names, name)
		}
		marks = append(marks, mark{"targets", id, 0, 1})
	}
	if err := rows.Err(); err != nil || len(marks) == 0 {
		return nil, nil, err
	}
	what, where := "Your post is", names[0]
	if len(marks) > 1 {
		what = "Your posts are"
	}
	if n := len(names) - 1; n > 0 {
		where = strings.Join(names[:n], ", ") + " and " + names[n]
	}
	return []string{fmt.Sprintf("%s out on %s. It is a good time to answer comments.", what, where)}, marks, nil
}

func (s *Scheduler) notesDue(since time.Time) ([]string, []mark, error) {
	place, err := s.place()
	if err != nil {
		return nil, nil, err
	}
	now := s.Now()
	y, m, d := now.Add(noteEarly).In(place).Date() // a post just after midnight is told the evening before
	from, to := time.Date(y, m, d, 0, 0, 0, 0, place).UnixMilli(), time.Date(y, m, d+1, 0, 0, 0, 0, place).UnixMilli()
	// reminded is the end of the last day that was told, so a post that moves within that day is not told again.
	rows, err := s.Store.DB.Query(`SELECT i.id, i.reminded, min(p.run_at),
			min(CASE WHEN p.run_at > ? AND EXISTS (SELECT 1 FROM targets WHERE post_id = p.id AND status = ?) THEN p.run_at END) AS next
		FROM ideas i JOIN posts p ON p.idea_id = i.id
		WHERE trim(i.notes, ' ' || char(9, 10, 13)) <> '' AND p.draft = 0 AND p.run_at >= ? AND p.run_at < ? AND p.run_at >= i.reminded
		GROUP BY i.id HAVING next IS NOT NULL ORDER BY next`, now.UnixMilli(), store.Scheduled, from, to)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var marks []mark
	var before string
	due := false
	for rows.Next() {
		var id, was, first, next int64
		if err := rows.Scan(&id, &was, &first, &next); err != nil {
			return nil, nil, err
		}
		at := time.Date(y, m, d, noteHour, 0, 0, 0, place)
		if early := time.UnixMilli(first).Add(-noteEarly); early.Before(at) {
			at = early
		}
		if at.Before(since) || now.After(at.Add(remindUntil)) {
			continue
		}
		due = due || !now.Before(at) // once one is due, the others of that day come with it
		if len(marks) == 0 {
			before = time.UnixMilli(next).In(place).Format("15:04")
		}
		marks = append(marks, mark{"ideas", id, was, to})
	}
	if err := rows.Err(); err != nil || !due {
		return nil, nil, err
	}
	if len(marks) > 1 {
		return []string{fmt.Sprintf("Notes of %d ideas are waiting in Tapal. Read them before your first post at %s.", len(marks), before)}, marks, nil
	}
	return []string{"A note is waiting in Tapal. Read it before your post at " + before + "."}, marks, nil
}
