package schedule_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestPreparesEarlyAndPublishesOnTime(t *testing.T) {
	r := testkit.New(t)
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error { return j.Keep("box-" + j.Account) }
	p := r.Add(61*time.Minute, false, "fb")
	r.Tick()
	if len(r.Pub.Prepared) != 0 {
		t.Fatal("prepared more than an hour early")
	}
	r.Clock = r.Clock.Add(time.Minute)
	r.Tick()
	r.Tick()
	r.Want(p.ID, store.Scheduled, 0)
	r.Clock = r.Clock.Add(time.Hour)
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	if len(r.Pub.Prepared) != 1 || r.Pub.Sent[0].Prepared != "box-fb" {
		t.Fatalf("%+v", r.Pub)
	}
}

func TestOldVersionNeverGoesOut(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(30*time.Minute, false, "fb")
	var kept error
	first := true
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error {
		if first { // the user edits while the old version is still uploading
			first = false
			p.Text = "new"
			r.Must(r.Store.SavePost(p, false))
			r.Must(r.S.Tick()) // the new version starts and finishes meanwhile
			time.Sleep(50 * time.Millisecond)
			kept = j.Keep("old")
			return nil
		}
		return j.Keep("new")
	}
	r.Tick()
	r.Clock = r.Clock.Add(30 * time.Minute)
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	if !errors.Is(kept, post.ErrChanged) || r.Pub.Sent[0].Text != "new" || r.Pub.Sent[0].Prepared != "new" {
		t.Fatalf("%v %+v", kept, r.Pub.Sent)
	}

	// Already prepared, then edited: it is prepared again.
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error { return j.Keep(j.Text) }
	p = r.Add(30*time.Minute, false, "fb")
	r.Tick()
	p.Text = "changed"
	r.Must(r.Store.SavePost(p, false))
	r.Clock = r.Clock.Add(30 * time.Minute)
	r.Tick()
	if last := r.Pub.Sent[1]; last.Text != "changed" || last.Prepared != "changed" {
		t.Fatalf("%+v", last)
	}
}

func TestOldUploadFinishesWhileTheNewOneRuns(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	running, oldDone := make(chan bool), make(chan bool)
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error {
		if j.Text == "new" {
			close(running)
			<-oldDone
			return j.Keep("new")
		}
		p.Text = "new"
		r.Must(r.Store.SavePost(p, false))
		r.Must(r.S.Tick())
		<-running
		if err := j.Keep("old"); !errors.Is(err, post.ErrChanged) {
			t.Error("the old upload was kept:", err)
		}
		time.AfterFunc(100*time.Millisecond, func() { close(oldDone) }) // after the old one has returned
		return nil
	}
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	if got := r.Pub.Sent[0]; got.Text != "new" || got.Prepared != "new" {
		t.Fatalf("sent before its own upload was done: %+v", got)
	}
}

func TestDeletedWhilePreparing(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	var next *post.Post
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error {
		if j.Post == p.ID {
			r.Must(r.Store.DeletePost(p.ID))
			next = r.Add(time.Hour, false, "fb") // takes over the deleted row's id
			_, err := r.Store.DB.Exec(`UPDATE targets SET prep = 'preparing', prep_revision = 1`)
			r.Must(err)
		}
		return nil
	}
	r.Tick()
	r.Want(next.ID, store.Scheduled, 0)
	var prep string
	r.Must(r.Store.DB.QueryRow(`SELECT prep FROM targets`).Scan(&prep))
	if prep != "preparing" {
		t.Fatal("the deleted post's upload counted for another post")
	}
}

func TestPrepareProblems(t *testing.T) {
	r := testkit.New(t)
	r.Pub.OnPrepare = func(context.Context, post.Job) error { return errors.New("connection reset") }
	p := r.Add(30*time.Minute, false, "fb")
	start := r.Clock
	r.Tick()
	r.Tick() // too early to try again
	if got := r.Want(p.ID, store.Scheduled, 0); len(r.Pub.Prepared) != 1 || !strings.Contains(got.Targets["fb"].Error, "connection reset") {
		t.Fatalf("%+v", got)
	}
	for r.Clock.Before(start.Add(29 * time.Minute)) { // it keeps trying until the time to post
		r.Clock = r.Clock.Add(time.Minute)
		r.Tick()
		r.Want(p.ID, store.Scheduled, 0)
	}
	if n := len(r.Pub.Prepared); n < 4 || n > 10 {
		t.Fatal(n, "tries in half an hour")
	}
	for range 30 {
		r.Clock = r.Clock.Add(time.Minute)
		r.Tick()
	}
	r.Want(p.ID, store.Failed, 0)
	r.Pub.OnPrepare = func(context.Context, post.Job) error { panic("boom") }
	p = r.Add(0, false, "fb")
	r.Tick()
	r.Want(p.ID, store.Scheduled, 0)
	r.Pub.OnPrepare = func(context.Context, post.Job) error { return post.Rejected{Reason: "too big"} }
	p = r.Add(time.Minute, false, "fb")
	r.Tick()
	if got := r.Want(p.ID, store.Failed, 0); got.Targets["fb"].Error != "too big" {
		t.Fatalf("%+v", got)
	}
}

func TestSlowUploadIsLateNotMissed(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	r.Pub.OnPrepare = func(context.Context, post.Job) error {
		r.Clock = r.Clock.Add(schedule.PrepareTimeout + 30*time.Second) // the longest it can take
		if _, err := r.Store.DB.Exec(`UPDATE targets SET error = error`); err != nil {
			t.Error(err)
		}
		return r.S.Tick()
	}
	r.Tick()
	r.Want(p.ID, store.Published, 1)

	// Ready in time, but Tapal was off for more than an hour.
	r.Pub.OnPrepare = nil
	p = r.Add(time.Hour, false, "fb")
	r.Tick()
	r.Clock = r.Clock.Add(121 * time.Minute)
	r.Tick()
	r.Want(p.ID, store.Missed, 1)
}

func TestStopWhilePreparingStartsAgain(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	stop, cancel := context.WithCancel(context.Background())
	r.S.Stop = stop
	r.Pub.OnPrepare = func(ctx context.Context, j post.Job) error {
		r.Must(j.Keep("half"))
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}
	r.Tick()
	r.Want(p.ID, store.Scheduled, 0)
	r.Must(r.Store.Close())
	r.Open()
	r.Pub.OnPrepare = nil
	r.Must(r.S.Recover())
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	if r.Pub.Prepared[1].Prepared != "half" {
		t.Fatal("what was already uploaded was forgotten")
	}
}

func TestSleepWhilePreparing(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "x")
	r.Pub.OnPrepare = func(context.Context, post.Job) error { r.Clock = r.Clock.Add(10 * time.Hour); return nil }
	r.Tick()
	r.Tick()
	r.Want(p.ID, store.Missed, 0)

	q := r.Add(0, false, "x")
	r.Pub.OnPrepare = func(context.Context, post.Job) error { r.Clock = r.Clock.Add(50 * time.Minute); return nil } // only a slow upload
	r.Tick()
	r.Want(q.ID, store.Published, 1)
}
