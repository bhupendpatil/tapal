package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPreparesEarlyAndPublishesOnTime(t *testing.T) {
	r := newRig(t)
	r.pub.prepare = func(_ context.Context, j Job) error { return j.Keep("box-" + j.Account) }
	p := r.add(61*time.Minute, false, "fb")
	r.tick()
	if len(r.pub.prepared) != 0 {
		t.Fatal("prepared more than an hour early")
	}
	r.clock = r.clock.Add(time.Minute)
	r.tick()
	r.tick()
	r.want(p.ID, scheduled, 0)
	r.clock = r.clock.Add(time.Hour)
	r.tick()
	r.want(p.ID, published, 1)
	if len(r.pub.prepared) != 1 || r.pub.sent[0].Prepared != "box-fb" {
		t.Fatalf("%+v", r.pub)
	}
}

func TestOldVersionNeverGoesOut(t *testing.T) {
	r := newRig(t)
	p := r.add(30*time.Minute, false, "fb")
	var kept error
	first := true
	r.pub.prepare = func(_ context.Context, j Job) error {
		if first { // the user edits while the old version is still uploading
			first = false
			p.Text = "new"
			r.must(r.store.SavePost(p, false))
			r.must(r.s.Tick()) // the new version starts and finishes meanwhile
			time.Sleep(50 * time.Millisecond)
			kept = j.Keep("old")
			return nil
		}
		return j.Keep("new")
	}
	r.tick()
	r.clock = r.clock.Add(30 * time.Minute)
	r.tick()
	r.want(p.ID, published, 1)
	if !errors.Is(kept, errChanged) || r.pub.sent[0].Text != "new" || r.pub.sent[0].Prepared != "new" {
		t.Fatalf("%v %+v", kept, r.pub.sent)
	}

	// Already prepared, then edited: it is prepared again.
	r.pub.prepare = func(_ context.Context, j Job) error { return j.Keep(j.Text) }
	p = r.add(30*time.Minute, false, "fb")
	r.tick()
	p.Text = "changed"
	r.must(r.store.SavePost(p, false))
	r.clock = r.clock.Add(30 * time.Minute)
	r.tick()
	if last := r.pub.sent[1]; last.Text != "changed" || last.Prepared != "changed" {
		t.Fatalf("%+v", last)
	}
}

func TestOldUploadFinishesWhileTheNewOneRuns(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	running, oldDone := make(chan bool), make(chan bool)
	r.pub.prepare = func(_ context.Context, j Job) error {
		if j.Text == "new" {
			close(running)
			<-oldDone
			return j.Keep("new")
		}
		p.Text = "new"
		r.must(r.store.SavePost(p, false))
		r.must(r.s.Tick())
		<-running
		if err := j.Keep("old"); !errors.Is(err, errChanged) {
			t.Error("the old upload was kept:", err)
		}
		time.AfterFunc(100*time.Millisecond, func() { close(oldDone) }) // after the old one has returned
		return nil
	}
	r.tick()
	r.want(p.ID, published, 1)
	if got := r.pub.sent[0]; got.Text != "new" || got.Prepared != "new" {
		t.Fatalf("sent before its own upload was done: %+v", got)
	}
}

func TestDeletedWhilePreparing(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	var next *Post
	r.pub.prepare = func(_ context.Context, j Job) error {
		if j.post == p.ID {
			r.must(r.store.DeletePost(p.ID))
			next = r.add(time.Hour, false, "fb") // takes over the deleted row's id
			_, err := r.store.db.Exec(`UPDATE targets SET prep = 'preparing', prep_revision = 1`)
			r.must(err)
		}
		return nil
	}
	r.tick()
	r.want(next.ID, scheduled, 0)
	var prep string
	r.must(r.store.db.QueryRow(`SELECT prep FROM targets`).Scan(&prep))
	if prep != "preparing" {
		t.Fatal("the deleted post's upload counted for another post")
	}
}

func TestPrepareProblems(t *testing.T) {
	r := newRig(t)
	r.pub.prepare = func(context.Context, Job) error { return errors.New("connection reset") }
	p := r.add(30*time.Minute, false, "fb")
	start := r.clock
	r.tick()
	r.tick() // too early to try again
	if got := r.want(p.ID, scheduled, 0); len(r.pub.prepared) != 1 || !strings.Contains(got.Targets["fb"].Error, "connection reset") {
		t.Fatalf("%+v", got)
	}
	for r.clock.Before(start.Add(29 * time.Minute)) { // it keeps trying until the time to post
		r.clock = r.clock.Add(time.Minute)
		r.tick()
		r.want(p.ID, scheduled, 0)
	}
	if n := len(r.pub.prepared); n < 4 || n > 10 {
		t.Fatal(n, "tries in half an hour")
	}
	for range 30 {
		r.clock = r.clock.Add(time.Minute)
		r.tick()
	}
	r.want(p.ID, failed, 0)
	r.pub.prepare = func(context.Context, Job) error { panic("boom") }
	p = r.add(0, false, "fb")
	r.tick()
	r.want(p.ID, scheduled, 0)
	r.pub.prepare = func(context.Context, Job) error { return Rejected{"too big"} }
	p = r.add(time.Minute, false, "fb")
	r.tick()
	if got := r.want(p.ID, failed, 0); got.Targets["fb"].Error != "too big" {
		t.Fatalf("%+v", got)
	}
}

func TestSlowUploadIsLateNotMissed(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	r.pub.prepare = func(context.Context, Job) error {
		r.clock = r.clock.Add(prepareTimeout + 30*time.Second) // the longest it can take
		if _, err := r.store.db.Exec(`UPDATE targets SET error = error`); err != nil {
			t.Error(err)
		}
		return r.s.Tick()
	}
	r.tick()
	r.want(p.ID, published, 1)

	// Ready in time, but Tapal was off for more than an hour.
	r.pub.prepare = nil
	p = r.add(time.Hour, false, "fb")
	r.tick()
	r.clock = r.clock.Add(121 * time.Minute)
	r.tick()
	r.want(p.ID, missed, 1)
}

func TestStopWhilePreparingStartsAgain(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	stop, cancel := context.WithCancel(context.Background())
	r.s.stop = stop
	r.pub.prepare = func(ctx context.Context, j Job) error {
		r.must(j.Keep("half"))
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}
	r.tick()
	r.want(p.ID, scheduled, 0)
	r.must(r.store.Close())
	r.open()
	r.pub.prepare = nil
	r.must(r.s.Recover())
	r.tick()
	r.want(p.ID, published, 1)
	if r.pub.prepared[1].Prepared != "half" {
		t.Fatal("what was already uploaded was forgotten")
	}
}

func TestSleepWhilePreparing(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "x")
	r.pub.prepare = func(context.Context, Job) error { r.clock = r.clock.Add(10 * time.Hour); return nil }
	r.tick()
	r.tick()
	r.want(p.ID, missed, 0)

	q := r.add(0, false, "x")
	r.pub.prepare = func(context.Context, Job) error { r.clock = r.clock.Add(50 * time.Minute); return nil } // only a slow upload
	r.tick()
	r.want(q.ID, published, 1)
}
