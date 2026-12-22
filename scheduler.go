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
}

// Publisher sends one post to one account and returns a link to it.
// Any error that is not a Rejected or RetryLater means the post may have gone out.
type Publisher interface {
	Publish(context.Context, Job) (url string, err error)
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
	if _, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ? WHERE status = ? AND tries = 0
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at < ?)`,
		missed, "Tapal was not running at this time, so this was not sent.", scheduled, now.Add(-missedAfter).UnixMilli()); err != nil {
		return err
	}
	ids, err := s.claim(now)
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.wg.Go(func() { s.send(id) })
	}
	return nil
}

// claim saves due targets as publishing in one step, before anything is sent.
func (s *Scheduler) claim(now time.Time) ([]int64, error) {
	rows, err := s.store.db.Query(`UPDATE targets SET status = ? WHERE status = ? AND next_try <= ?
		AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ?) RETURNING id`,
		publishing, scheduled, now.UnixMilli(), now.UnixMilli())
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
		s.finish(id, failed, "Tapal could not read this post: "+err.Error(), "", tries, 0)
		return
	}
	link, err := s.publish(job)
	tries++
	var no Rejected
	var later RetryLater
	switch {
	case err == nil:
		s.finish(id, published, "", link, tries, 0)
	case errors.As(err, &no):
		s.finish(id, failed, no.Reason, "", tries, 0)
	case errors.As(err, &later) && tries < maxTries:
		s.finish(id, scheduled, later.Reason, "", tries, s.now().Add(later.After).UnixMilli())
	case errors.As(err, &later):
		s.finish(id, failed, later.Reason, "", tries, 0)
	default:
		s.finish(id, unknown, "No clear answer came back, so this may or may not have gone out. ("+err.Error()+")", "", tries, 0)
	}
}

func (s *Scheduler) publish(job Job) (link string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	// Not tied to shutdown: cutting off a send is what makes a post unknown.
	ctx, cancel := context.WithTimeout(context.Background(), publishTimeout)
	defer cancel()
	return s.pub.Publish(ctx, job)
}

func (s *Scheduler) load(id int64) (Job, int, error) {
	job, tries := Job{target: id}, 0
	var media string
	var own sql.NullString
	err := s.store.db.QueryRow(`SELECT t.account_id, a.platform, p.text, t.text, p.media, t.tries FROM targets t
		JOIN posts p ON p.id = t.post_id JOIN accounts a ON a.id = t.account_id WHERE t.id = ?`, id).
		Scan(&job.Account, &job.Platform, &job.Text, &own, &media, &tries)
	if err != nil {
		return job, tries, err
	}
	if own.Valid {
		job.Text = own.String
	}
	return job, tries, json.Unmarshal([]byte(media), &job.Media)
}

// If saving fails here, the target stays as publishing and Recover marks it unknown at the next start.
func (s *Scheduler) finish(id int64, status, msg, link string, tries int, nextTry int64) {
	if _, err := s.store.db.Exec(`UPDATE targets SET status = ?, error = ?, url = ?, tries = ?, next_try = ? WHERE id = ? AND status = ?`,
		status, msg, link, tries, nextTry, id, publishing); err != nil {
		log.Printf("saving the result of target %d (%s): %v", id, status, err)
	}
}
