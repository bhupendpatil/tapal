package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fakePub struct {
	mu    sync.Mutex
	sent  []Job
	reply func(Job) error
}

func (f *fakePub) Publish(_ context.Context, j Job) (string, error) {
	f.mu.Lock()
	f.sent = append(f.sent, j)
	f.mu.Unlock()
	if f.reply != nil {
		if err := f.reply(j); err != nil {
			return "", err
		}
	}
	return "https://example.com/" + j.Account, nil
}

type rig struct {
	*testing.T
	path  string
	store *Store
	pub   *fakePub
	s     *Scheduler
	clock time.Time
}

func newRig(t *testing.T) *rig {
	r := &rig{T: t, path: filepath.Join(t.TempDir(), "a folder #1", "..", "tapal test.db"), pub: &fakePub{}, clock: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	r.path = filepath.Clean(r.path)
	r.open()
	for _, a := range []string{"fb", "x"} {
		if _, err := r.store.db.Exec(`INSERT INTO accounts (id, platform, name) VALUES (?, ?, ?)`, a, a, a); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { r.store.Close() })
	return r
}

func (r *rig) must(err error) {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
}

func (r *rig) open() {
	st, err := OpenStore(r.path)
	r.must(err)
	r.store = st
	r.s = &Scheduler{store: st, pub: r.pub, now: func() time.Time { return r.clock }}
}

func (r *rig) add(in time.Duration, asDraft bool, acc ...string) *Post {
	r.Helper()
	p := &Post{Date: r.clock.Add(in), Text: "hello", Acc: acc}
	r.must(r.store.SavePost(p, asDraft))
	return p
}

func (r *rig) tick() {
	r.Helper()
	r.must(r.s.Tick())
	r.s.wg.Wait()
}

func (r *rig) want(id int64, status string, sent int) *Post {
	r.Helper()
	posts, err := r.store.Posts()
	r.must(err)
	for _, p := range posts {
		if p.ID == id {
			if p.Status != status || len(r.pub.sent) != sent {
				r.Fatalf("got status %q after %d sends, want %q after %d", p.Status, len(r.pub.sent), status, sent)
			}
			return p
		}
	}
	r.Fatalf("post %d not found", id)
	return nil
}

func TestPublishesOnceWhenDue(t *testing.T) {
	r := newRig(t)
	p := r.add(time.Minute, false, "fb", "x")
	r.tick()
	r.want(p.ID, scheduled, 0)
	r.clock = r.clock.Add(time.Minute)
	r.tick()
	r.tick()
	if got := r.want(p.ID, published, 2); got.Targets["fb"].URL != "https://example.com/fb" {
		t.Fatalf("link not saved: %+v", got.Targets)
	}
}

func TestDraftIsNeverSent(t *testing.T) {
	r := newRig(t)
	p := r.add(-time.Minute, true, "fb")
	r.tick()
	r.want(p.ID, draft, 0)
}

func TestCrashWhilePublishingNeverSendsTwice(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	// Stopped after the claim was saved: the platform may or may not have the post.
	if ids, err := r.s.claim(r.clock); err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	r.must(r.store.Close())
	r.open()
	r.must(r.s.Recover())
	r.tick()
	r.want(p.ID, unknown, 0)
	if err := r.store.SavePost(p, false); !errors.Is(err, errCheck) {
		t.Fatalf("an unknown post was rescheduled without a check: %v", err)
	}

	r.must(r.store.Resolve(p.ID, false))
	r.tick()
	r.want(p.ID, draft, 0)
	r.must(r.store.SavePost(p, false))
	r.tick()
	r.want(p.ID, published, 1)
}

func TestStopBeforeClaimStillSends(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	r.must(r.store.Close())
	r.open()
	r.must(r.s.Recover())
	r.tick()
	r.want(p.ID, published, 1)
}

func TestUnclearAnswerIsNotRetried(t *testing.T) {
	for name, reply := range map[string]func(Job) error{
		"timeout": func(Job) error { return errors.New("connection reset") },
		"panic":   func(Job) error { panic("boom") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.pub.reply = reply
			p := r.add(0, false, "fb")
			r.tick()
			r.clock = r.clock.Add(30 * time.Minute)
			r.tick()
			r.want(p.ID, unknown, 1)
			r.must(r.store.Resolve(p.ID, true))
			r.want(p.ID, published, 1)
		})
	}
}

func TestMissedAfterAnHour(t *testing.T) {
	r := newRig(t)
	late := r.add(-59*time.Minute, false, "fb")
	tooLate := r.add(-61*time.Minute, false, "fb")
	r.tick()
	r.want(late.ID, published, 1)
	r.want(tooLate.ID, missed, 1)
	tooLate.Date = r.clock
	r.must(r.store.SavePost(tooLate, false))
	r.tick()
	r.want(tooLate.ID, published, 2)
}

func TestRetriesThenFails(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(Job) error { return RetryLater{"busy", 50 * time.Minute} }
	p := r.add(0, false, "fb")
	r.tick()
	r.tick() // too early to try again
	r.want(p.ID, scheduled, 1)
	for range 4 { // goes past an hour late, but a started post is retried, not missed
		r.clock = r.clock.Add(51 * time.Minute)
		r.tick()
	}
	r.want(p.ID, failed, maxTries)
}

func TestRetryOnlyTheAccountThatFailed(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(j Job) error {
		if j.Account == "x" {
			return Rejected{"too long"}
		}
		return nil
	}
	p := r.add(0, false, "fb", "x")
	r.tick()
	if got := r.want(p.ID, failed, 2); got.Targets["fb"].Status != published || got.Targets["x"].Error != "too long" {
		t.Fatalf("%+v", got.Targets)
	}
	r.pub.reply = nil
	p.Per = map[string]string{"x": "short"}
	r.must(r.store.SavePost(p, false))
	r.tick()
	r.want(p.ID, published, 3)
	if last := r.pub.sent[2]; last.Account != "x" || last.Text != "short" {
		t.Fatalf("resent the wrong thing: %+v", last)
	}
	if err := r.store.SavePost(p, false); !errors.Is(err, errNoTarget) {
		t.Fatalf("a fully published post was accepted again: %v", err)
	}
}

func TestCannotChangeWhileSending(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	r.pub.reply = func(Job) error {
		if err := r.store.SavePost(p, false); !errors.Is(err, errBusy) {
			t.Errorf("save: %v", err)
		}
		if err := r.store.DeletePost(p.ID); !errors.Is(err, errBusy) {
			t.Errorf("delete: %v", err)
		}
		return nil
	}
	r.tick()
	r.want(p.ID, published, 1)
	r.must(r.store.DeletePost(p.ID))
}
