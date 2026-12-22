package main

import (
	"errors"
	"testing"
	"time"
)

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

func TestTapalChecksForItself(t *testing.T) {
	lost := func(Job) error { return errors.New("lost") }
	r := newRig(t)
	add := func() *Post {
		p := &Post{Date: r.clock, Text: "x", Acc: []string{"fb"}, Comment: "link"}
		r.pub.sent, r.pub.checked = nil, nil
		r.must(r.store.SavePost(p, false))
		return p
	}
	r.pub.reply = lost
	r.pub.check = func(Job) (Receipt, error) { return Receipt{"found", "u"}, nil }
	p := add()
	r.tick()
	if got := r.want(p.ID, unknown, 1); !got.Targets["fb"].Checking || len(r.pub.checked) != 0 {
		t.Fatalf("%+v", got)
	}
	at := r.clock
	r.clock = r.clock.Add(firstCheck)
	r.tick()
	if fb := r.want(p.ID, published, 1).Targets["fb"]; fb.URL != "u" || fb.Comment != published && fb.Comment != scheduled || !fb.Sent.At.Equal(at) || fb.Checking {
		t.Fatalf("%+v", fb)
	}

	// Proof that it is not there: sent again, but only a few times.
	r.pub.check = func(Job) (Receipt, error) { return Receipt{}, NotThere{} }
	p = add()
	for range 12 {
		r.tick()
		r.clock = r.clock.Add(firstCheck)
	}
	r.want(p.ID, failed, maxTries)

	// More than an hour late by then: the user decides.
	p = add()
	r.tick()
	r.clock = r.clock.Add(2 * time.Hour)
	r.tick()
	r.tick()
	r.want(p.ID, missed, 1)

	// No way to tell, or never an answer: it stays with the user and is never sent again.
	for _, reply := range []error{errCannotCheck, errors.New("offline"), RetryLater{"busy", time.Minute}} {
		r.pub.check = func(Job) (Receipt, error) { return Receipt{}, reply }
		p = add()
		for range 20 {
			r.tick()
			r.clock = r.clock.Add(3 * time.Minute)
		}
		if got := r.want(p.ID, unknown, 1); got.Targets["fb"].Checking || len(r.pub.checked) > maxChecks {
			t.Fatalf("%v: %+v after %d checks", reply, got, len(r.pub.checked))
		}
		r.must(r.store.Resolve(p.ID, "fb", false))
		if err := r.store.Resolve(p.ID, "fb", true); !errors.Is(err, errSettled) {
			t.Fatal(err)
		}
	}
}

func TestCrashThenCheck(t *testing.T) {
	r := newRig(t)
	p := r.add(0, false, "fb")
	crash := func() {
		t.Helper()
		_, err := r.store.db.Exec(`UPDATE targets SET prep = 'ready', prep_revision = (SELECT revision FROM posts WHERE id = post_id), status = 'scheduled'`)
		r.must(err)
		if ids, err := r.s.claimDue(0); err != nil || len(ids) != 1 {
			t.Fatal(ids, err)
		}
		r.must(r.store.Close())
		r.open()
		r.must(r.s.Recover())
	}
	crash()
	r.pub.check = func(Job) (Receipt, error) { return Receipt{"found", ""}, nil }
	r.tick()
	r.want(p.ID, unknown, 0) // just now, so it gets a moment to show up
	r.clock = r.clock.Add(firstCheck)
	r.tick()
	r.want(p.ID, published, 0)
}

func TestLateCheckNeverSettlesANewerAttempt(t *testing.T) {
	r := newRig(t)
	r.pub.reply = func(Job) error { return errors.New("lost") }
	p := r.add(0, false, "fb")
	r.tick()
	r.clock = r.clock.Add(firstCheck)
	r.pub.check = func(Job) (Receipt, error) { // meanwhile the user answers, and sends it again
		r.pub.check = nil
		r.must(r.store.Resolve(p.ID, "fb", false))
		p.Date = r.clock
		r.must(r.store.SavePost(p, false))
		r.must(r.s.Tick())
		for {
			if posts, err := r.store.Posts(); err != nil || posts[0].Status == unknown {
				break
			}
		}
		return Receipt{}, NotThere{}
	}
	r.tick()
	r.tick()
	r.want(p.ID, unknown, 2)
}
