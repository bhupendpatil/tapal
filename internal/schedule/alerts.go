package schedule

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const (
	alertAgain = 10 * time.Minute // after an alert that did not arrive
	alertLines = 5
	loginEarly = 7 * 24 * time.Hour
)

// A post needs the user once Tapal can do nothing more for it.
const needsUser = `(status IN ('failed', 'missed') OR status = 'unknown' AND check_at = 0 OR comment_status IN ('failed', 'unknown'))`

// told is what an alert was about, saved once it has arrived so nothing is told twice.
type told struct{ query, id, about string }

// alerts tells the user what needs them, in one message. It runs before anything is sent, so a post
// that is tried again is always seen here first, and is told again if it fails again.
func (s *Scheduler) alerts() error {
	if _, err := s.Store.DB.Exec(`UPDATE targets SET alerted = '' WHERE alerted <> '' AND NOT ` + needsUser); err != nil {
		return err
	}
	if s.Alert == nil || s.Now().UnixMilli() < s.quiet.Load() || !s.alerting.CompareAndSwap(false, true) {
		return nil
	}
	lines, news, err := s.news()
	if err != nil || len(lines) == 0 {
		s.alerting.Store(false)
		return err
	}
	text := "Tapal needs you:\n"
	if n := len(lines) - alertLines; n > 0 {
		lines = append(lines[:alertLines], fmt.Sprintf("And %d more.", n))
	}
	text += strings.Join(lines, "\n") + "\nOpen Tapal to sort it out."
	s.wg.Go(func() {
		defer s.alerting.Store(false)
		if err := s.Alert(context.Background(), text); err != nil {
			log.Printf("an alert did not arrive, and is sent again later: %v", err)
			s.quiet.Store(s.Now().Add(alertAgain).UnixMilli())
			return
		}
		for _, n := range news {
			if _, err := s.Store.DB.Exec(n.query, n.about, n.id); err != nil {
				log.Printf("saving that an alert was sent: %v", err)
				s.quiet.Store(s.Now().Add(alertAgain).UnixMilli()) // or it would be sent every two seconds
			}
		}
	})
	return nil
}

// place is where the user is.
func (s *Scheduler) place() (*time.Location, error) {
	zone, err := s.Store.Zone()
	if err != nil || zone == "" {
		return time.Local, err
	}
	return time.LoadLocation(zone)
}

func platformName(platform string) string {
	if platform == "lp" {
		return "LinkedIn Page"
	}
	return media.Platforms[platform].Name
}

// news leaves out what the posts say, because an alert may pass through someone else's server.
func (s *Scheduler) news() (lines []string, news []told, err error) {
	place, err := s.place()
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.Store.DB.Query(`SELECT t.id, a.platform, p.run_at, t.status, t.comment_status, t.sent <> '', ? IN (t.error, t.comment_error) FROM targets t
		JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id
		WHERE p.draft = 0 AND `+needsUser+` AND t.alerted <> t.status || ' ' || t.comment_status ORDER BY p.run_at, t.id`, post.ByHand{}.Error())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, platform, status, comment string
		var at int64
		var begun, hand bool
		if err := rows.Scan(&id, &platform, &at, &status, &comment, &begun, &hand); err != nil {
			return nil, nil, err
		}
		what := "the first comment may be missing"
		switch {
		case begun && (status == store.Failed || status == store.Missed):
			what = "only the first parts of the chain went out"
		case status == store.Failed:
			what = "the post did not go out"
		case status == store.Missed:
			what = "the post was missed, because Tapal was not running"
		case status == store.Unknown && hand:
			what = "it is time to post this by hand, and Tapal has it ready for you"
		case status == store.Unknown:
			what = "the post may or may not be out, so look there first"
		case hand:
			what = "the post is out, and it is time to add your first reply by hand"
		case comment == store.Failed:
			what = "the post is out, but not its first comment"
		}
		lines = append(lines, fmt.Sprintf("- %s, %s: %s.", platformName(platform), time.UnixMilli(at).In(place).Format("2 Jan 15:04"), what))
		news = append(news, told{`UPDATE targets SET alerted = ? WHERE id = ?`, id, status + " " + comment})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close() // there is only one connection

	now := s.Now()
	logins, err := s.Store.DB.Query(`SELECT id, platform, expires_at, alerted FROM accounts WHERE token IS NOT NULL AND expires_at < ?`, now.Add(loginEarly).UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	defer logins.Close()
	for logins.Next() {
		var id, platform, alerted string
		var ends int64
		if err := logins.Scan(&id, &platform, &ends, &alerted); err != nil {
			return nil, nil, err
		}
		about, line := fmt.Sprint("soon ", ends), fmt.Sprintf("- Your %s login ends on %s. Connect again in Settings.", platformName(platform), time.UnixMilli(ends).In(place).Format("2 Jan"))
		if ends <= now.UnixMilli() {
			about, line = fmt.Sprint("ended ", ends), fmt.Sprintf("- Your %s login has ended. Nothing goes out there until you connect again in Settings.", platformName(platform))
		}
		if about != alerted {
			lines, news = append(lines, line), append(news, told{`UPDATE accounts SET alerted = ? WHERE id = ?`, id, about})
		}
	}
	return lines, news, logins.Err()
}
