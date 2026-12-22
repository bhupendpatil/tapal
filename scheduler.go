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
	prepareEarly   = time.Hour // time for a large video to upload and be processed
	prepareTimeout = time.Hour
	firstCheck     = time.Minute // a post can take a moment to show up
	maxChecks      = 5
	stopGrace      = 30 * time.Second
)

type Scheduler struct {
	store    *Store
	pub      Publisher
	now      func() time.Time
	wg       sync.WaitGroup
	stop     context.Context // ends when Tapal stops; nil in tests
	mediaDir string
}

// Recover must run once at start-up, before the first Tick. Anything still marked as
// publishing was cut off, so nobody knows whether it went out. It is never sent again blindly.
func (s *Scheduler) Recover() error {
	_, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ?, tries = tries + 1, checks = 0, check_at = attempt_at + ? WHERE status = ?`,
		unknown, "Tapal stopped while sending this, so it may or may not have gone out.", firstCheck.Milliseconds(), publishing)
	if err != nil {
		return err
	}
	// Nothing is public yet, so this can simply be done again.
	if _, err := s.store.db.Exec(`UPDATE targets SET prep = '' WHERE prep = 'preparing'`); err != nil {
		return err
	}
	_, err = s.store.db.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE comment_status = ?`,
		unknown, "Tapal stopped while adding this comment, so it may or may not be there.", publishing)
	return err
}

func (s *Scheduler) Run(ctx context.Context) {
	s.stop = ctx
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

// Tick starts everything that is due: getting posts ready, sending them, checking on them, and comments.
// The work itself happens in the background.
func (s *Scheduler) Tick() error {
	now := s.now()
	if _, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ? WHERE status = ? AND next_try < ? AND prep <> 'preparing'
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at < ?)`,
		missed, "Tapal was not running at this time, so this was not sent.", scheduled, now.Add(-missedAfter).UnixMilli(), now.Add(-missedAfter).UnixMilli()); err != nil {
		return err
	}
	ids, err := s.claim(`UPDATE targets SET prep = 'preparing', prep_revision = (SELECT revision FROM posts WHERE id = post_id)
		WHERE status = ? AND prep = '' AND next_try <= ? AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ?) RETURNING id`,
		scheduled, now.UnixMilli(), now.Add(prepareEarly).UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.prepare(id) })
	}
	if ids, err = s.claimDue(0); err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.send(id) })
	}
	// If Tapal stops during a check, it is due again after the longest time a check can take.
	ids, err = s.claim(`UPDATE targets SET check_at = ? WHERE status = ? AND check_at > 0 AND check_at <= ? RETURNING id`,
		now.Add(publishTimeout+time.Minute).UnixMilli(), unknown, now.UnixMilli())
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.check(id) })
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

// claimDue claims every post that is ready and due, or only the given target.
func (s *Scheduler) claimDue(only int64) ([]int64, error) {
	now := s.now().UnixMilli()
	return s.claim(`UPDATE targets SET status = ?, attempt_at = ? WHERE status = ? AND prep = 'ready' AND next_try <= ? AND (? = 0 OR id = ?)
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ? AND revision = prep_revision) RETURNING id`,
		publishing, now, scheduled, now, only, only, now)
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
		s.save(id, `UPDATE targets SET status = ?, error = ? WHERE id = ? AND status = ?`, failed, "Tapal could not read this post: "+err.Error(), id, publishing)
		return
	}
	var got Receipt
	err = guard(context.Background(), publishTimeout, func(ctx context.Context) (err error) { got, err = s.pub.Publish(ctx, job); return })
	if err == nil {
		s.out(job, got, publishing, s.now())
		return
	}
	status, msg, next := s.outcome(err, tries+1, "this may or may not have gone out")
	checkAt := int64(0)
	if status == unknown {
		checkAt = s.now().Add(firstCheck).UnixMilli()
	}
	// If saving fails here, the target stays as publishing and Recover marks it unknown at the next start.
	s.save(id, `UPDATE targets SET status = ?, error = ?, tries = ?, next_try = ?, check_at = ?, checks = 0 WHERE id = ? AND status = ?`,
		status, msg, tries+1, next, checkAt, id, publishing)
}

// out records that a post is live.
func (s *Scheduler) out(job Job, got Receipt, from string, at time.Time) {
	comment, why := "", ""
	switch {
	case job.Comment != "" && got.ID == "":
		comment, why = failed, "Tapal got no link to this post, so it cannot add the comment."
	case job.Comment != "":
		comment = scheduled
	}
	sent, err := json.Marshal(Sent{at.UTC(), job.Text, append([]int64{}, job.Media...), job.Alt, job.Comment, job.Options})
	if err != nil {
		log.Printf("keeping a copy of what was sent: %v", err)
	}
	// Saved together, so a crash can never leave a live post without its comment waiting.
	s.save(job.target, `UPDATE targets SET status = ?, error = '', url = ?, remote_id = ?, comment_status = ?, comment_error = ?, sent = ?, tries = 0, next_try = 0, check_at = 0
		WHERE id = ? AND post_id = ? AND status = ? AND attempt_at = ?`,
		published, got.URL, got.ID, comment, why, string(sent), job.target, job.post, from, job.Attempt.UnixMilli())
}

// check finds out what happened to a post that got no clear answer, where the platform allows it.
// Otherwise it stays unknown and the user looks.
func (s *Scheduler) check(id int64) {
	job, tries, err := s.load(id)
	if err != nil {
		log.Printf("checking target %d: %v", id, err)
		return
	}
	var got Receipt
	err = guard(context.Background(), publishTimeout, func(ctx context.Context) (err error) { got, err = s.pub.Check(ctx, job); return })
	if err == nil {
		s.out(job, got, unknown, job.Attempt)
		return
	}
	// The attempt is named, so an answer about an old attempt never settles a newer one.
	const mine = ` WHERE id = ? AND post_id = ? AND status = 'unknown' AND attempt_at = ?`
	at := job.Attempt.UnixMilli()
	var later RetryLater
	switch {
	case errors.Is(err, NotThere{}) && tries < maxTries:
		// next_try is 0, so the usual rule for late posts applies.
		s.save(id, `UPDATE targets SET status = ?, error = '', next_try = 0, check_at = 0`+mine, scheduled, id, job.post, at)
	case errors.Is(err, NotThere{}):
		s.save(id, `UPDATE targets SET status = ?, error = ?, check_at = 0`+mine, failed, fmt.Sprintf("Tapal tried %d times and checked: it did not go out.", tries), id, job.post, at)
	case errors.Is(err, errCannotCheck):
		s.save(id, `UPDATE targets SET check_at = 0`+mine, id, job.post, at)
	default:
		wait := 2 * time.Minute
		if errors.As(err, &later) {
			wait = later.After
		}
		s.save(id, `UPDATE targets SET checks = checks + 1, check_at = CASE WHEN checks + 1 < ? THEN ? ELSE 0 END`+mine, maxChecks, s.now().Add(wait).UnixMilli(), id, job.post, at)
	}
}

func (s *Scheduler) comment(id int64) {
	job, tries, err := s.load(id)
	status, msg, next := published, "", int64(0)
	if err != nil {
		status, msg = failed, "Tapal could not read this comment: "+err.Error()
	} else if err := guard(context.Background(), publishTimeout, func(ctx context.Context) error { return s.pub.Comment(ctx, job) }); err != nil {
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

func (s *Scheduler) load(id int64) (Job, int, error) {
	job, tries := Job{target: id}, 0
	var files, options string
	var own sql.NullString
	var attempt, due int64
	err := s.store.db.QueryRow(`SELECT t.account_id, a.platform, p.text, t.text, `+attached+`, t.tries, t.remote_id,
		coalesce(json_extract(nullif(t.sent, ''), '$.comment'), p.comment), p.options,
		p.id, p.revision, t.prep, t.prep_revision, t.prep_state, t.attempt_at, p.run_at FROM targets t
		JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id WHERE t.id = ?`, id).
		Scan(&job.Account, &job.Platform, &job.Text, &own, &files, &tries, &job.RemoteID, &job.Comment, &options,
			&job.post, &job.revision, &job.prep, &job.claimed, &job.Prepared, &attempt, &due)
	if err != nil {
		return job, tries, err
	}
	job.Attempt, job.due = time.UnixMilli(attempt), time.UnixMilli(due)
	if own.Valid {
		job.Text = own.String
	}
	if err = json.Unmarshal([]byte(options), &job.Options); err != nil {
		return job, tries, err
	}
	job.Media, job.Alt, err = readAttached(files, &job.Options)
	if job.Options.Kind == "story" && (job.Platform == "fb" || job.Platform == "ig") {
		job.Comment = "" // a Story has no comments
	}
	return job, tries, err
}

// save reports whether the target was still in the state that the query asks for.
func (s *Scheduler) save(id int64, query string, args ...any) bool {
	r, err := s.store.db.Exec(query, args...)
	if err != nil {
		log.Printf("saving the result of target %d: %v", id, err)
		return false
	}
	n, err := r.RowsAffected()
	return err == nil && n > 0
}
