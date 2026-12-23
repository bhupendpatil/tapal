package schedule_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestFirstComment(t *testing.T) {
	r := testkit.New(t)
	add := func() *post.Post {
		p := &post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb"}, Comment: "https://example.com"}
		r.Must(r.Store.SavePost(p, false))
		return p
	}
	want := func(id int64, status string, comments int) {
		t.Helper()
		got := r.Want(id, store.Published, -1).Targets // the post itself always stays posted
		if got["fb"].Comment != status || len(r.Pub.Comments) != comments {
			t.Fatalf("%+v, %d comments sent, want %s, %d", got, len(r.Pub.Comments), status, comments)
		}
	}
	p := add()
	r.Tick()
	want(p.ID, store.Scheduled, 0)
	r.Tick()
	want(p.ID, store.Published, 1)
	if c := r.Pub.Comments[0]; c.RemoteID != "id-fb" || c.Comment != "https://example.com" {
		t.Fatalf("%+v", c)
	}

	story := &post.Post{Date: r.Clock, Acc: []string{"fb"}, Comment: "hi", Options: post.Options{Kind: "story"}}
	r.Must(r.Store.SavePost(story, false))
	r.Tick()
	r.Tick()
	want(story.ID, "", 1)

	r.Pub.CommentReply = func(post.Job) error { return post.Rejected{Reason: "no"} }
	p = add()
	r.Tick()
	r.Tick()
	r.Tick()
	want(p.ID, store.Failed, 2)
	r.Pub.CommentReply = nil
	r.Must(r.Store.ResolveComment(p.ID, "fb", false))
	r.Tick()
	want(p.ID, store.Published, 3)
	if r.Store.ResolveComment(p.ID, "fb", false) == nil {
		t.Fatal("a comment that is there was sent again")
	}

	r.Pub.CommentReply = func(post.Job) error { return post.RetryLater{Reason: "busy", After: time.Minute} }
	p = add()
	r.Tick()
	r.Tick()
	r.Tick()
	want(p.ID, store.Scheduled, 4)
	r.Pub.CommentReply = nil
	r.Clock = r.Clock.Add(2 * time.Minute)
	r.Tick()
	want(p.ID, store.Published, 5)

	// Cut off while the comment is being sent.
	p = add()
	r.Tick()
	_, err := r.Store.DB.Exec(`UPDATE targets SET comment_status = ? WHERE post_id = ? AND account_id = 'fb'`, store.Publishing, p.ID)
	r.Must(err)
	if err := r.Store.DeletePost(p.ID); !errors.Is(err, store.ErrBusy) {
		t.Fatal(err)
	}
	r.Must(r.S.Recover())
	r.Tick()
	want(p.ID, store.Unknown, 5)
	r.Must(r.Store.ResolveComment(p.ID, "fb", true))
	r.Tick()
	want(p.ID, store.Published, 5)
}

func TestEachAccountIsCheckedOnItsOwn(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(post.Job) error { return errors.New("lost") }
	p := r.Add(0, false, "fb", "x")
	r.Tick()
	r.Want(p.ID, store.Unknown, 2)
	r.Pub.Reply = nil
	r.Must(r.Store.Resolve(p.ID, "fb", true))
	r.Want(p.ID, store.Unknown, 2) // X still has to be checked
	r.Must(r.Store.Resolve(p.ID, "x", false))
	r.Want(p.ID, store.Failed, 2)
	r.Tick()
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Want(p.ID, store.Published, 3)
	if last := r.Pub.Sent[2].Account; last != "x" {
		t.Fatal("sent again to", last)
	}
}

func TestLateUndoDoesNotHideALivePost(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	r.Tick()
	if err := r.Store.SavePost(p, true); !errors.Is(err, store.ErrPosted) {
		t.Fatal(err)
	}
	r.Want(p.ID, store.Published, 1)
}

func TestOldRetryIsMissed(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(post.Job) error { return post.RetryLater{Reason: "busy", After: time.Minute} }
	p := r.Add(0, false, "fb")
	r.Tick()
	r.Clock = r.Clock.Add(72 * time.Hour)
	r.Tick()
	r.Want(p.ID, store.Missed, 1)
}

func TestSentCopyIsKept(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "x" {
			return post.Rejected{Reason: "no"}
		}
		return nil
	}
	p := &post.Post{Date: r.Clock, Text: "first", Acc: []string{"fb", "x"}, Comment: "link"}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	p.Text, p.Comment = "second", "" // edited for X while Facebook's comment waits
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	got := r.Want(p.ID, store.Failed, 3).Targets["fb"]
	if got.Sent == nil || got.Sent.Text != "first" || got.Sent.Comment != "link" || got.Comment != store.Published || r.Pub.Comments[0].Comment != "link" {
		t.Fatalf("%+v", got)
	}
}

func TestAltText(t *testing.T) {
	r := testkit.New(t)
	for _, f := range []string{"a.png", "b.png"} {
		_, err := r.Store.DB.Exec(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1)`, f, f)
		r.Must(err)
	}
	p := &post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb"}, Media: []int64{1, 2}, Alt: map[int64]string{1: " A red kettle ", 2: "  ", 9: "not on this post"}}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	if got := r.Pub.Sent[0].Alt; len(got) != 1 || got[1] != "A red kettle" {
		t.Fatal(got)
	}
	if got := r.Want(p.ID, store.Published, 1).Alt; len(got) != 1 || got[1] != "A red kettle" {
		t.Fatal(got)
	}
}

func TestPublishesOnceWhenDue(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(time.Minute, false, "fb", "x")
	r.Tick()
	r.Want(p.ID, store.Scheduled, 0)
	r.Clock = r.Clock.Add(time.Minute)
	r.Tick()
	r.Tick()
	if got := r.Want(p.ID, store.Published, 2); got.Targets["fb"].URL != "https://example.com/fb" {
		t.Fatalf("link not saved: %+v", got.Targets)
	}
}

func TestDraftIsNeverSent(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(-time.Minute, true, "fb")
	r.Tick()
	r.Want(p.ID, store.Draft, 0)
}

func TestCrashWhilePublishingNeverSendsTwice(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	// Stopped after the claim was saved: the platform may or may not have the post.
	_, err := r.Store.DB.Exec(`UPDATE targets SET prep = 'ready', prep_revision = 1`)
	r.Must(err)
	if ids, err := r.S.ClaimDue(0); err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	r.Must(r.Store.Close())
	r.Open()
	r.Must(r.S.Recover())
	r.Tick()
	r.Want(p.ID, store.Unknown, 0)
	if err := r.Store.SavePost(p, false); !errors.Is(err, store.ErrCheck) {
		t.Fatalf("an unknown post was rescheduled without a check: %v", err)
	}

	r.Must(r.Store.Resolve(p.ID, "fb", false))
	r.Tick()
	r.Want(p.ID, store.Failed, 0)
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Want(p.ID, store.Published, 1)
}

func TestStopBeforeClaimStillSends(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	r.Must(r.Store.Close())
	r.Open()
	r.Must(r.S.Recover())
	r.Tick()
	r.Want(p.ID, store.Published, 1)
}

func TestUnclearAnswerIsNotRetried(t *testing.T) {
	for name, reply := range map[string]func(post.Job) error{
		"timeout": func(post.Job) error { return errors.New("connection reset") },
		"panic":   func(post.Job) error { panic("boom") },
	} {
		t.Run(name, func(t *testing.T) {
			r := testkit.New(t)
			r.Pub.Reply = reply
			p := r.Add(0, false, "fb")
			r.Tick()
			r.Clock = r.Clock.Add(30 * time.Minute)
			r.Tick()
			r.Want(p.ID, store.Unknown, 1)
			r.Must(r.Store.Resolve(p.ID, "fb", true))
			r.Want(p.ID, store.Published, 1)
		})
	}
}

func TestMissedAfterAnHour(t *testing.T) {
	r := testkit.New(t)
	late := r.Add(-59*time.Minute, false, "fb")
	tooLate := r.Add(-61*time.Minute, false, "fb")
	r.Tick()
	r.Want(late.ID, store.Published, 1)
	r.Want(tooLate.ID, store.Missed, 1)
	tooLate.Date = r.Clock
	r.Must(r.Store.SavePost(tooLate, false))
	r.Tick()
	r.Want(tooLate.ID, store.Published, 2)
}

func TestRetriesThenFails(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(post.Job) error { return post.RetryLater{Reason: "busy", After: 50 * time.Minute} }
	p := r.Add(0, false, "fb")
	r.Tick()
	r.Tick() // too early to try again
	r.Want(p.ID, store.Scheduled, 1)
	for range 4 { // goes past an hour late, but a started post is retried, not missed
		r.Clock = r.Clock.Add(51 * time.Minute)
		r.Tick()
	}
	r.Want(p.ID, store.Failed, schedule.MaxTries)
}

func TestRetryOnlyTheAccountThatFailed(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "x" {
			return post.Rejected{Reason: "too long"}
		}
		return nil
	}
	p := r.Add(0, false, "fb", "x")
	r.Tick()
	if got := r.Want(p.ID, store.Failed, 2); got.Targets["fb"].Status != store.Published || got.Targets["x"].Error != "too long" {
		t.Fatalf("%+v", got.Targets)
	}
	r.Pub.Reply = nil
	p.Per = map[string]string{"x": "short"}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Want(p.ID, store.Published, 3)
	if last := r.Pub.Sent[2]; last.Account != "x" || last.Text != "short" {
		t.Fatalf("resent the wrong thing: %+v", last)
	}
	if err := r.Store.SavePost(p, false); !errors.Is(err, store.ErrNoTarget) {
		t.Fatalf("a fully published post was accepted again: %v", err)
	}
}

func TestTapalChecksForItself(t *testing.T) {
	lost := func(post.Job) error { return errors.New("lost") }
	r := testkit.New(t)
	add := func() *post.Post {
		p := &post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb"}, Comment: "link"}
		r.Pub.Sent, r.Pub.Checked = nil, nil
		r.Must(r.Store.SavePost(p, false))
		return p
	}
	r.Pub.Reply = lost
	r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { return post.Receipt{ID: "found", URL: "u"}, nil }
	p := add()
	r.Tick()
	if got := r.Want(p.ID, store.Unknown, 1); !got.Targets["fb"].Checking || len(r.Pub.Checked) != 0 {
		t.Fatalf("%+v", got)
	}
	at := r.Clock
	r.Clock = r.Clock.Add(schedule.FirstCheck)
	r.Tick()
	if fb := r.Want(p.ID, store.Published, 1).Targets["fb"]; fb.URL != "u" || fb.Comment != store.Published && fb.Comment != store.Scheduled || !fb.Sent.At.Equal(at) || fb.Checking {
		t.Fatalf("%+v", fb)
	}

	// Proof that it is not there: sent again, but only a few times.
	r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { return post.Receipt{}, post.NotThere{} }
	p = add()
	for range 12 {
		r.Tick()
		r.Clock = r.Clock.Add(schedule.FirstCheck)
	}
	r.Want(p.ID, store.Failed, schedule.MaxTries)

	// More than an hour late by then: the user decides.
	p = add()
	r.Tick()
	r.Clock = r.Clock.Add(2 * time.Hour)
	r.Tick()
	r.Tick()
	r.Want(p.ID, store.Missed, 1)

	// No way to tell, or never an answer: it stays with the user and is never sent again.
	for _, reply := range []error{post.ErrCannotCheck, errors.New("offline"), post.RetryLater{Reason: "busy", After: time.Minute}} {
		r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { return post.Receipt{}, reply }
		p = add()
		for range 20 {
			r.Tick()
			r.Clock = r.Clock.Add(3 * time.Minute)
		}
		if got := r.Want(p.ID, store.Unknown, 1); got.Targets["fb"].Checking || len(r.Pub.Checked) > schedule.MaxChecks {
			t.Fatalf("%v: %+v after %d checks", reply, got, len(r.Pub.Checked))
		}
		r.Must(r.Store.Resolve(p.ID, "fb", false))
		if err := r.Store.Resolve(p.ID, "fb", true); !errors.Is(err, store.ErrSettled) {
			t.Fatal(err)
		}
	}
}

func TestCrashThenCheck(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	crash := func() {
		t.Helper()
		_, err := r.Store.DB.Exec(`UPDATE targets SET prep = 'ready', prep_revision = (SELECT revision FROM posts WHERE id = post_id), status = 'scheduled'`)
		r.Must(err)
		if ids, err := r.S.ClaimDue(0); err != nil || len(ids) != 1 {
			t.Fatal(ids, err)
		}
		r.Must(r.Store.Close())
		r.Open()
		r.Must(r.S.Recover())
	}
	crash()
	r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { return post.Receipt{ID: "found", URL: ""}, nil }
	r.Tick()
	r.Want(p.ID, store.Unknown, 0) // just now, so it gets a moment to show up
	r.Clock = r.Clock.Add(schedule.FirstCheck)
	r.Tick()
	r.Want(p.ID, store.Published, 0)
}

func TestLateCheckNeverSettlesANewerAttempt(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(post.Job) error { return errors.New("lost") }
	p := r.Add(0, false, "fb")
	r.Tick()
	r.Clock = r.Clock.Add(schedule.FirstCheck)
	r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { // meanwhile the user answers, and sends it again
		r.Pub.OnCheck = nil
		r.Must(r.Store.Resolve(p.ID, "fb", false))
		p.Date = r.Clock
		r.Must(r.Store.SavePost(p, false))
		r.Must(r.S.Tick())
		for {
			if posts, err := r.Store.Posts(); err != nil || posts[0].Status == store.Unknown {
				break
			}
		}
		return post.Receipt{}, post.NotThere{}
	}
	r.Tick()
	r.Tick()
	r.Want(p.ID, store.Unknown, 2)
}
