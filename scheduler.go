package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	checkEvery     = 2 * time.Second
	missedAfter    = time.Hour
	maxTries       = 3
	publishTimeout = 15 * time.Minute
	stopGrace      = 30 * time.Second
)

type Job struct {
	target            int64
	Account, Platform string
	Text              string
	Media             []int64
	Alt               map[int64]string // image descriptions, by media id
	Comment           string           // first comment or reply, empty if none
	Options           Options
	RemoteID          string // the platform's id of the post, once it is out
}

// Receipt is what a platform gives back for a post that went out.
type Receipt struct{ ID, URL string }

// Publisher sends one post to one account. Comment adds job.Comment under the post job.RemoteID.
// Any error that is not a Rejected or RetryLater means the post may have gone out.
type Publisher interface {
	Publish(context.Context, Job) (Receipt, error)
	Comment(context.Context, Job) error
}

// Rejected means the platform definitely did not publish the post, and trying again will not help.
type Rejected struct{ Reason string }

func (e Rejected) Error() string { return e.Reason }

// RetryLater means the platform definitely did not publish the post, but may do so later.
type RetryLater struct {
	Reason string
	After  time.Duration
}

func (e RetryLater) Error() string { return e.Reason }

type Scheduler struct {
	store *Store
	pub   Publisher
	now   func() time.Time
	wg    sync.WaitGroup
}

// Recover must run once at start-up, before the first Tick. Anything still marked as
// publishing was cut off, so nobody knows whether it went out. It is never sent again blindly.
func (s *Scheduler) Recover() error {
	_, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ? WHERE status = ?`,
		unknown, "Tapal stopped while sending this, so it may or may not have gone out.", publishing)
	if err != nil {
		return err
	}
	_, err = s.store.db.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE comment_status = ?`,
		unknown, "Tapal stopped while adding this comment, so it may or may not be there.", publishing)
	return err
}

func (s *Scheduler) Run(ctx context.Context) {
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		if err := s.Tick(); err != nil {
			log.Printf("scheduler: %v", err)
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			done := make(chan struct{})
			go func() { s.wg.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(stopGrace):
			}
			return
		}
	}
}

// Tick starts every post that is due. Sending happens in the background.
func (s *Scheduler) Tick() error {
	now := s.now()
	if _, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ? WHERE status = ? AND next_try < ?
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at < ?)`,
		missed, "Tapal was not running at this time, so this was not sent.", scheduled, now.Add(-missedAfter).UnixMilli(), now.Add(-missedAfter).UnixMilli()); err != nil {
		return err
	}
	ids, err := s.claimPosts(now)
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.send(id) })
	}
	// Comments wait here only once their post is out.
	ids, err = s.claim(`UPDATE targets SET comment_status = ? WHERE comment_status = ? AND next_try <= ? RETURNING id`, publishing, scheduled, now.UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.comment(id) })
	}
	return nil
}

func (s *Scheduler) claimPosts(now time.Time) ([]int64, error) {
	return s.claim(`UPDATE targets SET status = ? WHERE status = ? AND next_try <= ?
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ?) RETURNING id`,
		publishing, scheduled, now.UnixMilli(), now.UnixMilli())
}

// claim saves what is due as publishing in one step, before anything is sent.
func (s *Scheduler) claim(query string, args ...any) ([]int64, error) {
	rows, err := s.store.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Scheduler) send(id int64) {
	job, tries, err := s.load(id)
	if err != nil {
		s.finish(id, failed, "Tapal could not read this post: "+err.Error(), tries, 0)
		return
	}
	var got Receipt
	err = guard(func(ctx context.Context) (err error) { got, err = s.pub.Publish(ctx, job); return })
	if err != nil {
		status, msg, next := s.outcome(err, tries+1, "this may or may not have gone out")
		s.finish(id, status, msg, tries+1, next)
		return
	}
	comment, why := "", ""
	switch {
	case job.Comment != "" && got.ID == "":
		comment, why = failed, "Tapal got no link to this post, so it cannot add the comment."
	case job.Comment != "":
		comment = scheduled
	}
	sent, err := json.Marshal(Sent{s.now().UTC(), job.Text, append([]int64{}, job.Media...), job.Alt, job.Comment, job.Options})
	if err != nil {
		log.Printf("keeping a copy of what was sent: %v", err)
	}
	// Saved together, so a crash can never leave a live post without its comment waiting.
	s.save(id, `UPDATE targets SET status = ?, error = '', url = ?, remote_id = ?, comment_status = ?, comment_error = ?, sent = ?, tries = 0, next_try = 0 WHERE id = ? AND status = ?`,
		published, got.URL, got.ID, comment, why, string(sent), id, publishing)
}

func (s *Scheduler) comment(id int64) {
	job, tries, err := s.load(id)
	status, msg, next := published, "", int64(0)
	if err != nil {
		status, msg = failed, "Tapal could not read this comment: "+err.Error()
	} else if err := guard(func(ctx context.Context) error { return s.pub.Comment(ctx, job) }); err != nil {
		status, msg, next = s.outcome(err, tries+1, "the comment may or may not be there")
	}
	s.save(id, `UPDATE targets SET comment_status = ?, comment_error = ?, tries = ?, next_try = ? WHERE id = ? AND comment_status = ?`,
		status, msg, tries+1, next, id, publishing)
}

// outcome decides what an error means after this many tries.
func (s *Scheduler) outcome(err error, tries int, unclear string) (status, msg string, nextTry int64) {
	var no Rejected
	var later RetryLater
	switch {
	case errors.As(err, &no):
		return failed, no.Reason, 0
	case errors.As(err, &later) && tries < maxTries:
		return scheduled, later.Reason, s.now().Add(later.After).UnixMilli()
	case errors.As(err, &later):
		return failed, later.Reason, 0
	}
	return unknown, "No clear answer came back, so " + unclear + ". (" + err.Error() + ")", 0
}

// guard runs one call to a platform, and turns a crash in it into an error.
func guard(f func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	// Not tied to shutdown: cutting off a send is what makes a post unknown.
	ctx, cancel := context.WithTimeout(context.Background(), publishTimeout)
	defer cancel()
	return f(ctx)
}

func (s *Scheduler) load(id int64) (Job, int, error) {
	job, tries := Job{target: id}, 0
	var media, alt, options string
	var own sql.NullString
	err := s.store.db.QueryRow(`SELECT t.account_id, a.platform, p.text, t.text, p.media, p.alt, t.tries, t.remote_id,
		coalesce(json_extract(nullif(t.sent, ''), '$.comment'), p.comment), p.options FROM targets t
		JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id WHERE t.id = ?`, id).
		Scan(&job.Account, &job.Platform, &job.Text, &own, &media, &alt, &tries, &job.RemoteID, &job.Comment, &options)
	if err != nil {
		return job, tries, err
	}
	if own.Valid {
		job.Text = own.String
	}
	err = errors.Join(json.Unmarshal([]byte(media), &job.Media), json.Unmarshal([]byte(alt), &job.Alt), json.Unmarshal([]byte(options), &job.Options))
	if job.Options.Kind == "story" && (job.Platform == "fb" || job.Platform == "ig") {
		job.Comment = "" // a Story has no comments
	}
	return job, tries, err
}

// If saving fails here, the target stays as publishing and Recover marks it unknown at the next start.
func (s *Scheduler) finish(id int64, status, msg string, tries int, nextTry int64) {
	s.save(id, `UPDATE targets SET status = ?, error = ?, tries = ?, next_try = ? WHERE id = ? AND status = ?`, status, msg, tries, nextTry, id, publishing)
}

func (s *Scheduler) save(id int64, query string, args ...any) {
	if _, err := s.store.db.Exec(query, args...); err != nil {
		log.Printf("saving the result of target %d: %v", id, err)
	}
}
