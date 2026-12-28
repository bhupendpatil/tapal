package schedule

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

const (
	resultsFrom    = time.Hour // after a post went out, and the shortest time between two looks
	resultsRest    = 3 * 24 * time.Hour
	resultsFor     = 30 * 24 * time.Hour
	resultsRecheck = 25 * 24 * time.Hour // YouTube lets nobody keep numbers for more than 30 days without asking again
	resultsPause   = 24 * time.Hour      // after a platform refused
	storyLast      = 23 * time.Hour      // Instagram forgets the numbers of a Story after a day
	askAgain       = 5 * time.Minute     // when the user asks
	askTimeout     = 30 * time.Second
	pageAsks       = 40 // a day: LinkedIn allows a new Page app 100 requests, for posting too
)

// Measures returns the one to ask how posts did, or nil. X charges for it, and LinkedIn does not tell it about a profile.
func Measures(pub post.Publisher, platform string) post.Measurer {
	switch p := pub.(type) {
	case ByHand:
		return Measures(p.Publisher, platform)
	case Live:
		pub = p[platform]
	}
	if platform == "x" || platform == "li" {
		return nil
	}
	m, _ := pub.(post.Measurer)
	return m
}

// measurable is for target t of account a. The owner is compared, because the account may be someone else's by now.
const measurable = `t.status = 'published' AND t.remote_id <> '' AND t.stats_next >= 0 AND t.owner <> '' AND t.owner = a.remote_id AND a.token IS NOT NULL AND a.expires_at > ?`

// results asks how posts did, one at a time and in the background, so nothing waits for it.
func (s *Scheduler) results() {
	now := s.Now()
	if now.UnixMilli() < s.resultsAt.Load() || !s.asking.CompareAndSwap(false, true) {
		return
	}
	s.wg.Go(func() {
		defer s.asking.Store(false)
		asked, err := s.askDue(now)
		if err != nil {
			log.Printf("results: %v", err)
		}
		if !asked || err != nil {
			s.resultsAt.Store(now.Add(time.Minute).UnixMilli())
		}
	})
}

// askDue asks about one post of each account.
func (s *Scheduler) askDue(now time.Time) (some bool, err error) {
	if err := s.Store.DropOldStats(now); err != nil {
		return false, err
	}
	at := now.UnixMilli()
	for _, platform := range []string{"fb", "ig", "th", "yt", "lp"} {
		if Measures(s.Pub, platform) == nil {
			continue
		}
		ids, err := s.claim(`SELECT t.id FROM targets t JOIN accounts a ON a.id = t.account_id WHERE `+measurable+`
			AND a.platform = ? AND a.stats_next <= ? AND t.stats_next <= ? ORDER BY t.stats_next, t.id DESC LIMIT 50`, at, platform, at, at)
		if err != nil {
			return some, err
		}
		for _, id := range ids {
			asked, err := s.ask(s.stopping(), id, now, false)
			if err != nil {
				return some, err
			}
			if asked {
				some = true
				break
			}
		}
	}
	return some, nil
}

// AskNow asks about every place that has the post, for a user who does not want to wait.
func (s *Scheduler) AskNow(ctx context.Context, id int64) error {
	now := s.Now()
	at := now.UnixMilli()
	ids, err := s.claim(`SELECT t.id FROM targets t JOIN accounts a ON a.id = t.account_id WHERE `+measurable+`
		AND t.post_id = ? AND NOT (a.stats_error <> '' AND a.stats_next > ?)`, at, id, at)
	if err != nil {
		return err
	}
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() { _, errs[i] = s.ask(ctx, id, now, true) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// ask reports whether the platform was asked. What the platform says is saved, and is never an error here.
func (s *Scheduler) ask(parent context.Context, id int64, now time.Time, byUser bool) (bool, error) {
	set := func(next int64) (bool, error) {
		_, err := s.exec(`UPDATE targets SET stats_next = ? WHERE id = ?`, next, id)
		return false, err
	}
	job, _, err := s.load(id)
	if err != nil {
		log.Printf("results of target %d: %v", id, err)
		return set(now.Add(resultsPause).UnixMilli())
	}
	m := Measures(s.Pub, job.Platform)
	if m == nil {
		return false, nil
	}
	var first, owner string
	if err := s.Store.DB.QueryRow(`SELECT first_id, owner FROM targets WHERE id = ?`, id).Scan(&first, &owner); err != nil {
		return false, err
	}
	if job.Sent == nil || first == "" && len(job.Sent.More) > 0 {
		return set(-1)
	}
	job.RemoteID = cmp.Or(first, job.RemoteID) // the results of a chain are those of its first part
	age := now.Sub(job.Sent.At)
	switch {
	case age < resultsFrom && !byUser:
		return set(job.Sent.At.Add(resultsFrom).UnixMilli())
	case age > resultsFor+24*time.Hour && job.Platform != "yt":
		return set(-1)
	case !s.mayAsk(id, job.Platform, now):
		return false, nil
	}

	var got post.Stats
	err = guard(parent, askTimeout, func(ctx context.Context) (err error) { got, err = m.Stats(ctx, job); return })
	if err != nil && parent.Err() != nil {
		return true, nil // Tapal stops, or the user went away
	}
	next, pause, why := nextLook(age, job), time.Duration(0), ""
	if job.Platform == "lp" {
		pause = time.Hour
	}
	var no post.Rejected
	var later post.RetryLater
	switch {
	case err == nil:
	case errors.Is(err, post.ErrNoStats):
		next = -1
	case errors.As(err, &no):
		next, pause, why = 0, resultsPause, no.Reason
		s.mu.Lock()
		delete(s.asked, id) // or the user could not try again right after connecting
		s.mu.Unlock()
	default:
		errors.As(err, &later)
		if next > 0 {
			next = max(min(next, 24*time.Hour), later.After)
		}
		pause = max(pause, 10*time.Minute, later.After)
		log.Printf("results of target %d, and asking again later: %v", id, post.WithoutURL(err))
	}
	at := int64(-1)
	if next >= 0 {
		at = now.Add(next).UnixMilli()
	}
	// The owner is named, so an answer that comes after the account was disconnected is thrown away.
	const mine = ` WHERE id = ? AND owner = (SELECT remote_id FROM accounts WHERE id = account_id)`
	if _, err := s.exec(`UPDATE targets SET stats_next = ?`+mine, at, id); err != nil {
		return true, err
	}
	if errors.Is(err, post.ErrNoStats) && job.Platform == "yt" { // by YouTube's rules, the numbers go with the video
		if _, err := s.exec(`UPDATE targets SET stats = '', stats_at = 0`+mine, id); err != nil {
			return true, err
		}
	}
	if err == nil && len(got) > 0 {
		numbers, err := json.Marshal(got)
		if err != nil {
			return true, err
		}
		// A number that is missing this time stays, except that YouTube's have to be as new as they look.
		if _, err := s.exec(`UPDATE targets SET stats = CASE WHEN stats = '' OR ? = 'yt' THEN ? ELSE json_patch(stats, ?) END, stats_at = ?`+mine,
			job.Platform, string(numbers), string(numbers), now.UnixMilli(), id); err != nil {
			return true, err
		}
	}
	_, saved := s.exec(`UPDATE accounts SET stats_next = ?, stats_error = CASE WHEN ? THEN '' WHEN ? <> '' THEN ? ELSE stats_error END WHERE id = ? AND remote_id = ?`,
		now.Add(pause).UnixMilli(), err == nil, why, why, job.Account, owner)
	return true, saved
}

// nextLook is how long to wait after a look at a post of this age, or -1 for ever.
func nextLook(age time.Duration, j post.Job) time.Duration {
	switch {
	case j.Platform == "ig" && j.Options.Kind == "story":
		if age < storyLast {
			return min(max(age/2, resultsFrom), storyLast-age)
		}
		return -1
	case age < resultsFor:
		return min(max(age/2, resultsFrom), resultsRest, resultsFor-age)
	case j.Platform == "yt":
		return resultsRecheck
	}
	return -1
}

// mayAsk also writes down that the platform is asked now.
// shortcut: a restart forgets the count for LinkedIn, keep it in the database if anyone restarts many times a day
func (s *Scheduler) mayAsk(id int64, platform string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.asked, func(_ int64, at time.Time) bool { return now.Sub(at) >= askAgain })
	s.pageAsked = slices.DeleteFunc(s.pageAsked, func(at time.Time) bool { return now.Sub(at) >= 24*time.Hour })
	if _, just := s.asked[id]; just || platform == "lp" && len(s.pageAsked) >= pageAsks {
		return false
	}
	if s.asked == nil {
		s.asked = map[int64]time.Time{}
	}
	s.asked[id] = now
	if platform == "lp" {
		s.pageAsked = append(s.pageAsked, now)
	}
	return true
}

// stopping ends when Tapal stops.
func (s *Scheduler) stopping() context.Context {
	if s.Stop == nil {
		return context.Background()
	}
	return s.Stop
}
