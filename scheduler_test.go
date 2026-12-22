package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fakePub struct {
	mu           sync.Mutex
	sent         []Job
	reply        func(Job) error
	comments     []Job
	commentReply func(Job) error
	prepared     []Job
	prepare      func(context.Context, Job) error
	checked      []Job
	check        func(Job) (Receipt, error)
}

func (f *fakePub) Prepare(ctx context.Context, j Job) error {
	f.mu.Lock()
	f.prepared = append(f.prepared, j)
	f.mu.Unlock()
	if f.prepare != nil {
		return f.prepare(ctx, j)
	}
	return nil
}

func (f *fakePub) Check(_ context.Context, j Job) (Receipt, error) {
	f.mu.Lock()
	f.checked = append(f.checked, j)
	f.mu.Unlock()
	if f.check != nil {
		return f.check(j)
	}
	return Receipt{}, errCannotCheck
}

func (f *fakePub) Publish(_ context.Context, j Job) (Receipt, error) {
	f.mu.Lock()
	f.sent = append(f.sent, j)
	f.mu.Unlock()
	if f.reply != nil {
		if err := f.reply(j); err != nil {
			return Receipt{}, err
		}
	}
	return Receipt{"id-" + j.Account, "https://example.com/" + j.Account}, nil
}

func (f *fakePub) Comment(_ context.Context, j Job) error {
	f.mu.Lock()
	f.comments = append(f.comments, j)
	f.mu.Unlock()
	if f.commentReply != nil {
		return f.commentReply(j)
	}
	return nil
}

func TestFirstComment(t *testing.T) {
	r := newRig(t)
	post := func() *Post {
		p := &Post{Date: r.clock, Text: "x", Acc: []string{"fb"}, Comment: "https://example.com"}
		r.must(r.store.SavePost(p, false))
		return p
	}
	want := func(id int64, status string, comments int) {
		t.Helper()
		got := r.want(id, published, -1).Targets // the post itself always stays posted
		if got["fb"].Comment != status || len(r.pub.comments) != comments {
			t.Fatalf("%+v, %d comments sent, want %s, %d", got, len(r.pub.comments), status, comments)
		}
	}
	p := post()
	r.tick()
	want(p.ID, scheduled, 0)
	r.tick()
	want(p.ID, published, 1)
	if c := r.pub.comments[0]; c.RemoteID != "id-fb" || c.Comment != "https://example.com" {
		t.Fatalf("%+v", c)
	}

	story := &Post{Date: r.clock, Acc: []string{"fb"}, Comment: "hi", Options: Options{Kind: "story"}}
	r.must(r.store.SavePost(story, false))
	r.tick()
	r.tick()
	want(story.ID, "", 1)

	r.pub.commentReply = func(Job) error { return Rejected{"no"} }
	p = post()
	r.tick()
	r.tick()
	r.tick()
	want(p.ID, failed, 2)
	r.pub.commentReply = nil
	r.must(r.store.ResolveComment(p.ID, "fb", false))
	r.tick()
	want(p.ID, published, 3)
	if r.store.ResolveComment(p.ID, "fb", false) == nil {
		t.Fatal("a comment that is there was sent again")
	}

	r.pub.commentReply = func(Job) error { return RetryLater{"busy", time.Minute} }
	p = post()
	r.tick()
	r.tick()
	r.tick()
	want(p.ID, scheduled, 4)
	r.pub.commentReply = nil
	r.clock = r.clock.Add(2 * time.Minute)
	r.tick()
	want(p.ID, published, 5)

	// Cut off while the comment is being sent.
	p = post()
	r.tick()
	_, err := r.store.db.Exec(`UPDATE targets SET comment_status = ? WHERE post_id = ? AND account_id = 'fb'`, publishing, p.ID)
	r.must(err)
	if err := r.store.DeletePost(p.ID); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	r.must(r.s.Recover())
	r.tick()
	want(p.ID, unknown, 5)
	r.must(r.store.ResolveComment(p.ID, "fb", true))
	r.tick()
	want(p.ID, published, 5)
}

func TestEachAccountIsCheckedOnItsOwn(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(Job) error { return errors.New("lost") }
	p := r.add(0, false, "fb", "x")
	r.tick()
	r.want(p.ID, unknown, 2)
	r.pub.reply = nil
	r.must(r.store.Resolve(p.ID, "fb", true))
	r.want(p.ID, unknown, 2) // X still has to be checked
	r.must(r.store.Resolve(p.ID, "x", false))
	r.want(p.ID, failed, 2)
	r.tick()
	r.must(r.store.SavePost(p, false))
	r.tick()
	r.want(p.ID, published, 3)
	if last := r.pub.sent[2].Account; last != "x" {
		t.Fatal("sent again to", last)
	}
}

func TestLateUndoDoesNotHideALivePost(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	r.tick()
	if err := r.store.SavePost(p, true); !errors.Is(err, errPosted) {
		t.Fatal(err)
	}
	r.want(p.ID, published, 1)
}

func TestOldRetryIsMissed(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(Job) error { return RetryLater{"busy", time.Minute} }
	p := r.add(0, false, "fb")
	r.tick()
	r.clock = r.clock.Add(72 * time.Hour)
	r.tick()
	r.want(p.ID, missed, 1)
}

func TestSentCopyIsKept(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(j Job) error {
		if j.Account == "x" {
			return Rejected{"no"}
		}
		return nil
	}
	p := &Post{Date: r.clock, Text: "first", Acc: []string{"fb", "x"}, Comment: "link"}
	r.must(r.store.SavePost(p, false))
	r.tick()
	p.Text, p.Comment = "second", "" // edited for X while Facebook's comment waits
	r.must(r.store.SavePost(p, false))
	r.tick()
	got := r.want(p.ID, failed, 3).Targets["fb"]
	if got.Sent == nil || got.Sent.Text != "first" || got.Sent.Comment != "link" || got.Comment != published || r.pub.comments[0].Comment != "link" {
		t.Fatalf("%+v", got)
	}
}

func TestAltText(t *testing.T) {
	r := newRig(t)
	for _, f := range []string{"a.png", "b.png"} {
		_, err := r.store.db.Exec(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1)`, f, f)
		r.must(err)
	}
	p := &Post{Date: r.clock, Text: "x", Acc: []string{"fb"}, Media: []int64{1, 2}, Alt: map[int64]string{1: " A red kettle ", 2: "  ", 9: "not on this post"}}
	r.must(r.store.SavePost(p, false))
	r.tick()
	if got := r.pub.sent[0].Alt; len(got) != 1 || got[1] != "A red kettle" {
		t.Fatal(got)
	}
	if got := r.want(p.ID, published, 1).Alt; len(got) != 1 || got[1] != "A red kettle" {
		t.Fatal(got)
	}
}

func TestOldDatabaseIsUpgraded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `; INSERT INTO posts (text, media, run_at, draft) VALUES ('kept', '[]', 0, 1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // the second time there is nothing left to do
		s, err := OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		if posts, err := s.Posts(); err != nil || len(posts) != 1 || posts[0].Text != "kept" {
			t.Fatal(posts, err)
		}
		s.Close()
	}
	db, _ = sql.Open("sqlite", path)
	db.Exec(`PRAGMA user_version = 999`)
	db.Close()
	if s, err := OpenStore(path); err == nil {
		s.Close()
		t.Fatal("opened data from a newer Tapal")
	}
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
			if p.Status != status || sent >= 0 && len(r.pub.sent) != sent {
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
	_, err := r.store.db.Exec(`UPDATE targets SET prep = 'ready', prep_revision = 1`)
	r.must(err)
	if ids, err := r.s.claimDue(0); err != nil || len(ids) != 1 {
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

	r.must(r.store.Resolve(p.ID, "fb", false))
	r.tick()
	r.want(p.ID, failed, 0)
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
			r.must(r.store.Resolve(p.ID, "fb", true))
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
