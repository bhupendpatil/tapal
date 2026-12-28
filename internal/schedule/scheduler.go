// Package schedule gets posts ready, sends them on time, and checks unclear answers.
package schedule

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const (
	checkEvery     = 2 * time.Second
	missedAfter    = time.Hour
	MaxTries       = 3
	publishTimeout = 15 * time.Minute
	prepareEarly   = time.Hour // time for a large video to upload and be processed
	PrepareTimeout = time.Hour
	FirstCheck     = time.Minute // a post can take a moment to show up
	MaxChecks      = 5
	stopGrace      = 30 * time.Second
)

type Scheduler struct {
	Store    *store.Store
	Pub      post.Publisher
	Now      func() time.Time
	wg       sync.WaitGroup
	mu       sync.Mutex
	unsaved  []func() error  // results that the database did not take, such as on a full disk
	Stop     context.Context // ends when Tapal stops; nil in tests
	MediaDir string
	Alert    func(context.Context, string) error // sends the user a message; nil without an address

	alerting atomic.Bool
	quiet    atomic.Int64 // no alert before this time

	reminding atomic.Bool
	remindAt  atomic.Int64 // no reminder before this time

	asking    atomic.Bool
	resultsAt atomic.Int64        // no look at results before this time
	asked     map[int64]time.Time // when a target's results were last asked for
	pageAsked []time.Time         // the same for the LinkedIn Page, in the last day
}

// Recover must run once at start-up, before the first Tick. Anything still marked as
// publishing was cut off, so nobody knows whether it went out. It is never sent again blindly.
func (s *Scheduler) Recover() error {
	_, err := s.Store.DB.Exec(`UPDATE targets SET status = ?, error = ?, tries = tries + 1, checks = 0, check_at = attempt_at + ? WHERE status = ?`,
		store.Unknown, "Tapal stopped while sending this, so it may or may not have gone out.", FirstCheck.Milliseconds(), store.Publishing)
	if err != nil {
		return err
	}
	// Nothing is public yet, so this can simply be done again.
	if _, err := s.Store.DB.Exec(`UPDATE targets SET prep = '' WHERE prep = 'preparing'`); err != nil {
		return err
	}
	_, err = s.Store.DB.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE comment_status = ?`,
		store.Unknown, "Tapal stopped while adding this comment, so it may or may not be there.", store.Publishing)
	return err
}

func (s *Scheduler) Run(ctx context.Context) {
	s.Stop = ctx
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
			go func() { s.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(stopGrace):
			}
			return
		}
	}
}

// Wait returns once everything that Tick started has finished.
func (s *Scheduler) Wait() { s.wg.Wait() }

// Tick starts everything that is due: getting posts ready, sending them, checking on them, and comments.
// The work itself happens in the background.
func (s *Scheduler) Tick() error {
	if err := s.alerts(); err != nil {
		log.Printf("alerts: %v", err) // never a reason to hold back posts
	}
	s.saveAgain()
	if err := s.remind(); err != nil {
		log.Printf("reminders: %v", err)
	}
	now := s.Now()
	if _, err := s.Store.DB.Exec(`UPDATE targets SET status = ?, error = ? WHERE status = ? AND next_try < ? AND prep <> 'preparing'
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at < ?)`,
		store.Missed, "Tapal was not running at this time, so this was not sent.", store.Scheduled, now.Add(-missedAfter).UnixMilli(), now.Add(-missedAfter).UnixMilli()); err != nil {
		return err
	}
	ids, err := s.claim(`UPDATE targets SET prep = 'preparing', prep_revision = (SELECT revision FROM posts WHERE id = post_id)
		WHERE status = ? AND prep = '' AND next_try <= ? AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ?) RETURNING id`,
		store.Scheduled, now.UnixMilli(), now.Add(prepareEarly).UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.prepare(id) })
	}
	if ids, err = s.ClaimDue(0); err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.send(id) })
	}
	// If Tapal stops during a check, it is due again after the longest time a check can take.
	ids, err = s.claim(`UPDATE targets SET check_at = ? WHERE status = ? AND check_at > 0 AND check_at <= ? RETURNING id`,
		now.Add(publishTimeout+time.Minute).UnixMilli(), store.Unknown, now.UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.check(id) })
	}
	// Comments wait here only once their post is out.
	ids, err = s.claim(`UPDATE targets SET comment_status = ? WHERE comment_status = ? AND next_try <= ? RETURNING id`, store.Publishing, store.Scheduled, now.UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.comment(id) })
	}
	s.results()
	return nil
}

// ClaimDue claims every post that is ready and due, or only the given target.
func (s *Scheduler) ClaimDue(only int64) ([]int64, error) {
	now := s.Now().UnixMilli()
	return s.claim(`UPDATE targets SET status = ?, attempt_at = ?, owner = (SELECT remote_id FROM accounts WHERE id = account_id) WHERE status = ? AND prep = 'ready' AND next_try <= ? AND (? = 0 OR id = ?)
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ? AND revision = prep_revision) RETURNING id`,
		store.Publishing, now, store.Scheduled, now, only, only, now)
}

// claim saves what is due as publishing in one step, before anything is sent.
func (s *Scheduler) claim(query string, args ...any) ([]int64, error) {
	rows, err := s.Store.DB.Query(query, args...)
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
		s.save(id, `UPDATE targets SET status = ?, error = ? WHERE id = ? AND status = ?`, store.Failed, "Tapal could not read this post: "+err.Error(), id, store.Publishing)
		return
	}
	var got post.Receipt
	err = guard(context.Background(), publishTimeout, func(ctx context.Context) (err error) {
		if job.Options.Cover != 0 && job.Platform == "fb" { // Facebook takes a cover only together with the post, or after it
			remove, err := s.addFiles(&job, false)
			if err != nil {
				return notSent(err)
			}
			defer remove()
		}
		got, err = s.Pub.Publish(ctx, job)
		return err
	})
	if err == nil {
		s.out(job, got, store.Publishing, s.Now())
		return
	}
	status, msg, next := s.outcome(err, tries+1, "this may or may not have gone out")
	checkAt := int64(0)
	if status == store.Unknown && !errors.Is(err, post.ByHand{}) && !errors.As(err, new(post.LookFirst)) {
		checkAt = s.Now().Add(FirstCheck).UnixMilli()
	}
	// If saving fails here, the target stays as publishing and Recover marks it unknown at the next start.
	s.save(id, `UPDATE targets SET status = ?, error = ?, tries = ?, next_try = ?, check_at = ?, checks = 0 WHERE id = ? AND status = ?`,
		status, msg, tries+1, next, checkAt, id, store.Publishing)
}

// out records that a post, or one part of a chain, is live.
func (s *Scheduler) out(job post.Job, got post.Receipt, from string, at time.Time) {
	sent := job.Sent.With(post.Part{Text: job.Text, Media: job.Media}, job.Alt, at, job.Options)
	status, why, next, comment, commentWhy := store.Published, got.Warning, int64(0), "", ""
	switch {
	case job.Part+1 < job.Parts && got.ID == "":
		status, why = store.Failed, store.NoLink
	case job.Part+1 < job.Parts:
		// The next part goes through everything a post goes through, starting now.
		status, next = store.Scheduled, s.Now().UnixMilli()
	default:
		sent.Comment = job.Comment
		if job.Comment != "" {
			comment = store.Scheduled
			if got.ID == "" {
				comment, commentWhy = store.Failed, "Tapal got no link to this post, so it cannot add the comment."
			}
		}
	}
	copy, err := json.Marshal(sent)
	if err != nil {
		log.Printf("keeping a copy of what was sent: %v", err)
	}
	// Saved together, so a crash can never leave a live post without its comment waiting, or send a part again.
	s.save(job.Target, `UPDATE targets SET status = ?, error = ?, url = CASE WHEN ? = 0 THEN ? ELSE url END, first_id = CASE WHEN ? = 0 THEN ? ELSE first_id END, remote_id = ?, comment_status = ?, comment_error = ?, sent = ?, tries = 0, next_try = ?, check_at = 0,
		prep = '', prep_state = '' WHERE id = ? AND post_id = ? AND status = ? AND attempt_at = ?`,
		status, why, job.Part, got.URL, job.Part, got.ID, got.ID, comment, commentWhy, string(copy), next, job.Target, job.Post, from, job.Attempt.UnixMilli())
}

// check finds out what happened to a post that got no clear answer, where the platform allows it.
// Otherwise it stays unknown and the user looks.
func (s *Scheduler) check(id int64) {
	job, tries, err := s.load(id)
	if err != nil {
		log.Printf("checking target %d: %v", id, err)
		return
	}
	var got post.Receipt
	err = guard(context.Background(), publishTimeout, func(ctx context.Context) (err error) { got, err = s.Pub.Check(ctx, job); return })
	if err == nil {
		s.out(job, got, store.Unknown, job.Attempt)
		return
	}
	// The attempt is named, so an answer about an old attempt never settles a newer one.
	const mine = ` WHERE id = ? AND post_id = ? AND status = 'unknown' AND attempt_at = ?`
	at := job.Attempt.UnixMilli()
	var later post.RetryLater
	var look post.LookFirst
	switch {
	case errors.As(err, &look):
		s.save(id, `UPDATE targets SET error = ?, check_at = 0`+mine, look.Reason, id, job.Post, at)
	case errors.Is(err, post.NotThere{}) && tries < MaxTries:
		// The attempt counts for the rule about late posts: a long upload may have ended after the planned time.
		s.save(id, `UPDATE targets SET status = ?, error = '', next_try = attempt_at, check_at = 0`+mine, store.Scheduled, id, job.Post, at)
	case errors.Is(err, post.NotThere{}):
		s.save(id, `UPDATE targets SET status = ?, error = ?, check_at = 0`+mine, store.Failed, fmt.Sprintf("Tapal tried %d times and checked: it did not go out.", tries), id, job.Post, at)
	case errors.Is(err, post.ErrCannotCheck):
		s.save(id, `UPDATE targets SET check_at = 0`+mine, id, job.Post, at)
	default:
		wait := 2 * time.Minute
		if errors.As(err, &later) {
			wait = later.After
		}
		s.save(id, `UPDATE targets SET checks = checks + 1, check_at = CASE WHEN checks + 1 < ? THEN ? ELSE 0 END`+mine, MaxChecks, s.Now().Add(wait).UnixMilli(), id, job.Post, at)
	}
}

func (s *Scheduler) comment(id int64) {
	job, tries, err := s.load(id)
	status, msg, next := store.Published, "", int64(0)
	if err != nil {
		status, msg = store.Failed, "Tapal could not read this comment: "+err.Error()
	} else if err := guard(context.Background(), publishTimeout, func(ctx context.Context) error { return s.Pub.Comment(ctx, job) }); err != nil {
		status, msg, next = s.outcome(err, tries+1, "the comment may or may not be there")
	}
	s.save(id, `UPDATE targets SET comment_status = ?, comment_error = ?, tries = ?, next_try = ? WHERE id = ? AND comment_status = ?`,
		status, msg, tries+1, next, id, store.Publishing)
}

// outcome decides what an error means after this many tries.
func (s *Scheduler) outcome(err error, tries int, unclear string) (status, msg string, nextTry int64) {
	var look post.LookFirst
	var no post.Rejected
	var later post.RetryLater
	switch {
	case errors.As(err, &look):
		return store.Unknown, look.Reason, 0
	case errors.Is(err, post.ByHand{}):
		return store.Unknown, err.Error(), 0
	case errors.As(err, &no):
		return store.Failed, no.Reason, 0
	case errors.As(err, &later) && tries < MaxTries:
		return store.Scheduled, later.Reason, s.Now().Add(later.After).UnixMilli()
	case errors.As(err, &later):
		return store.Failed, later.Reason, 0
	}
	return store.Unknown, "No clear answer came back, so " + unclear + ". (" + err.Error() + ")", 0
}

// guard runs one call to a platform, and turns a crash in it into an error.
// Only Prepare is tied to shutdown: cutting off a send is what makes a post unknown.
func guard(parent context.Context, limit time.Duration, f func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	return f(ctx)
}

// load reads what is to be sent next. Of a chain, that is the first part that is not out yet.
func (s *Scheduler) load(id int64) (post.Job, int, error) {
	job, tries := post.Job{Target: id}, 0
	var p post.Post
	var status, files, more, chosen, sent string
	var own sql.NullString
	var attempt, due int64
	err := s.Store.DB.QueryRow(`SELECT t.account_id, a.platform, t.status, p.text, t.text, `+store.Attached+`, p.more, t.tries, t.remote_id, t.sent, p.comment, p.options,
		p.id, p.revision, t.prep, t.prep_revision, t.prep_state, t.attempt_at, p.run_at FROM targets t
		JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id WHERE t.id = ?`, id).
		Scan(&job.Account, &job.Platform, &status, &p.Text, &own, &files, &more, &tries, &job.RemoteID, &sent, &job.Comment, &chosen,
			&job.Post, &job.Revision, &job.Prep, &job.Claimed, &job.Prepared, &attempt, &due)
	if err != nil {
		return job, tries, err
	}
	job.Attempt, job.Due = time.UnixMilli(attempt), time.UnixMilli(due)
	if own.Valid {
		p.Per = map[string]string{job.Account: own.String}
	}
	if err := json.Unmarshal([]byte(chosen), &p.Options); err != nil {
		return job, tries, err
	}
	if err := store.ReadParts(files, more, &p); err != nil {
		return job, tries, err
	}
	if sent != "" {
		if err := json.Unmarshal([]byte(sent), &job.Sent); err != nil {
			return job, tries, err
		}
	}
	parts := p.Parts(job.Account, job.Platform)
	job.Part, job.Parts = len(job.Sent.Parts()), len(parts)
	options := p.Options
	if status == store.Published { // only its comment is left
		job.Part = 0
		if job.Sent != nil {
			job.Comment, options = job.Sent.Comment, job.Sent.Options // the post may have been changed for another place since
		}
	}
	if job.Part >= len(parts) {
		return job, tries, errors.New("no part is left to send")
	}
	job.Text, job.Media, job.Alt, job.Options = parts[job.Part].Text, parts[job.Part].Media, p.Alt, options
	if job.Part > 0 {
		job.Options.Poll = nil // it belongs to the first part
	}
	if job.Options.Kind == "story" && (job.Platform == "fb" || job.Platform == "ig") {
		job.Comment = "" // a Story has no comments
	}
	if job.Platform == "yt" && (job.Options.Kids || job.Options.Visible == "private") {
		job.Comment = "" // nor has a video that is private or made for kids
	}
	return job, tries, nil
}

// save reports whether the target was still in the state that the query asks for.
func (s *Scheduler) save(id int64, query string, args ...any) bool {
	saved, err := s.exec(query, args...)
	if err != nil {
		log.Printf("saving the result of target %d, and trying again soon: %v", id, err)
		s.mu.Lock()
		s.unsaved = append(s.unsaved, func() error { _, err := s.exec(query, args...); return err })
		s.mu.Unlock()
	}
	return saved
}

func (s *Scheduler) exec(query string, args ...any) (bool, error) {
	r, err := s.Store.DB.Exec(query, args...)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// saveAgain saves what could not be saved before, or the post would stay locked until the next start.
// That is safe at any later time, because every query names the state it expects.
func (s *Scheduler) saveAgain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.unsaved) > 0 {
		if err := s.unsaved[0](); err != nil {
			log.Printf("saving results again: %v", err)
			return
		}
		s.unsaved = s.unsaved[1:]
	}
}
