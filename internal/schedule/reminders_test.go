package schedule_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

// reminded collects what the user is sent.
type reminded struct {
	*testkit.Rig
	got    []string
	broken error
}

func newReminded(t *testing.T) *reminded {
	r := &reminded{Rig: testkit.New(t)}
	r.Must(store.AddAccounts(r.Store))
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil)) // the clock starts at 14:30 there
	r.listen()
	return r
}

func (r *reminded) listen() {
	r.S.Alert = func(_ context.Context, text string) error {
		if strings.HasPrefix(text, "Tapal needs you") {
			return nil // an alert about a problem
		}
		r.got = append(r.got, text)
		return r.broken
	}
}

// want lets time pass, and checks the messages sent since the last call.
func (r *reminded) want(in time.Duration, messages ...string) {
	r.Helper()
	r.Clock = r.Clock.Add(in)
	r.Tick()
	r.Tick()
	if strings.Join(r.got, "|") != strings.Join(messages, "|") {
		r.Fatalf("at %s got %q, want %q", r.Clock.Format("2 Jan 15:04"), r.got, messages)
	}
	r.got = nil
}

func (r *reminded) turn(what string, on bool) {
	r.Helper()
	r.Must(r.Store.SetReminder(what, on, r.Clock))
}

func (r *reminded) idea(notes string, dates ...time.Time) (int64, []*post.Post) {
	r.Helper()
	var posts []*post.Post
	for _, d := range dates {
		posts = append(posts, &post.Post{Date: d, Text: "secret text", Acc: []string{"x"}})
	}
	id, err := r.Store.AddIdea(store.IdeaRow{Name: "secret name", Notes: notes}, posts)
	r.Must(err)
	for _, p := range posts {
		p.Idea = id
		r.Must(r.Store.SavePost(p, false))
	}
	return id, posts
}

func one(where string) string {
	return "Your post is out on " + where + ". It is a good time to answer comments."
}

func many(where string) string {
	return "Your posts are out on " + where + ". It is a good time to answer comments."
}

func TestRemindToAnswerComments(t *testing.T) {
	r := newReminded(t)
	r.Add(0, false, "fb")
	r.want(0)
	r.want(2 * time.Hour) // off until the user turns it on
	r.turn("comments", true)
	r.want(0) // and what was due before that stays untold

	// One post on several platforms is one message, also if one of them took longer.
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "li" {
			return post.RetryLater{Reason: "busy", After: 5 * time.Minute}
		}
		return nil
	}
	r.Add(0, false, "fb", "li", "lp", "x")
	r.want(0)
	r.Pub.Reply = nil
	r.want(5 * time.Minute)
	r.want(54 * time.Minute)
	r.want(time.Minute, many("Facebook, LinkedIn Page, X and LinkedIn"))
	r.want(10 * time.Minute)

	// Also over a restart, and when the clock is set back.
	r.Must(r.Store.Close())
	r.Open()
	r.listen()
	r.want(0)
	r.want(-30 * time.Minute)
	r.want(time.Hour)

	// Later posts have a message of their own. One found to be out later counts from when it was sent.
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "x" {
			return errors.New("lost connection")
		}
		return nil
	}
	p := r.Add(0, false, "fb", "x")
	r.want(0)
	r.Pub.Reply = nil
	r.Pub.OnCheck = func(post.Job) (post.Receipt, error) { return post.Receipt{ID: "1"}, nil }
	r.want(2 * time.Minute)
	r.Want(p.ID, store.Published, -1)
	r.want(58*time.Minute, many("Facebook and X"))

	// Tapal was off for a while: a little late is fine, much later is not.
	r.Add(0, false, "fb")
	r.want(0)
	r.want(4*time.Hour, one("Facebook"))
	r.Add(0, false, "fb")
	r.want(0)
	r.want(4*time.Hour + time.Minute)

	// Turning it off and on again starts anew. What is due from then on is told.
	r.Add(0, false, "fb")
	r.want(0)
	r.turn("comments", false)
	r.want(61 * time.Minute)
	r.turn("comments", true)
	r.want(0)
	r.Add(0, false, "x")
	r.want(0)
	r.turn("comments", false)
	r.Clock = r.Clock.Add(30 * time.Minute)
	r.turn("comments", true)
	r.want(20 * time.Minute)
	r.Clock = r.Clock.Add(11 * time.Minute)
	r.turn("comments", true) // saying it twice changes nothing
	r.want(0, one("X"))
}

func TestRemindWhereThereAreComments(t *testing.T) {
	r := newReminded(t)
	r.turn("comments", true)

	// A Story has none, but the same post on another platform is no Story.
	p := &post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb", "ig", "x"}, Options: post.Options{Kind: "story"}}
	r.Must(r.Store.SavePost(p, false))
	r.want(0)
	r.want(time.Hour, one("X"))

	// Nor does a YouTube video that is made for kids or only for the user.
	for _, o := range []post.Options{{Kids: true}, {Visible: "private"}} {
		o.Title = "x"
		r.Must(r.Store.SavePost(&post.Post{Date: r.Clock, Text: "x", Acc: []string{"yt"}, Options: o}, false))
		r.want(0)
		r.want(time.Hour)
	}
	r.Must(r.Store.SavePost(&post.Post{Date: r.Clock, Text: "x", Acc: []string{"yt"}, Options: post.Options{Title: "x", Visible: "unlisted"}}, false))
	r.want(0)
	r.want(time.Hour, one("YouTube"))

	// What went out counts, not what the post was turned into afterwards.
	p = &post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb"}}
	r.Must(r.Store.SavePost(p, false))
	r.want(0)
	_, err := r.Store.DB.Exec(`UPDATE posts SET options = '{"kind":"story"}' WHERE id = ?`, p.ID)
	r.Must(err)
	r.want(time.Hour, one("Facebook"))

	// A chain counts from its last part.
	stop := true
	r.Pub.Reply = func(j post.Job) error {
		if stop && j.Part == 1 {
			return post.RetryLater{Reason: "busy", After: 50 * time.Minute}
		}
		return nil
	}
	r.Must(r.Store.SavePost(&post.Post{Date: r.Clock, Text: "1", More: []post.Part{{Text: "2"}}, Acc: []string{"th"}}, false))
	r.want(0)
	r.want(0)
	stop = false
	r.want(50 * time.Minute)
	r.want(59 * time.Minute)
	r.want(time.Minute, one("Threads"))

	// One that the user found out about, with no word on when it was sent.
	r.Add(0, false, "fb")
	_, err = r.Store.DB.Exec(`UPDATE targets SET status = 'published', attempt_at = 0, sent = '' WHERE status = 'scheduled'`)
	r.Must(err)
	r.want(0)
	r.want(time.Hour)

	// A post that did not go out has no comments either.
	r.Pub.Reply = func(post.Job) error { return post.Rejected{Reason: "no"} }
	r.Add(0, false, "fb")
	r.want(0)
	r.want(time.Hour)
}

func TestRemindersThatDoNotArrive(t *testing.T) {
	r := newReminded(t)
	r.turn("comments", true)
	r.Add(0, false, "fb")
	r.want(0)
	r.broken = post.RetryLater{Reason: "offline"}
	r.want(time.Hour, one("Facebook"))
	r.want(5 * time.Minute)
	r.broken = nil
	r.want(5*time.Minute, one("Facebook"))
	r.want(10 * time.Minute)

	// It may have arrived, so it is not sent again.
	r.Add(0, false, "fb")
	r.want(0)
	r.broken = errors.New("timeout")
	r.want(time.Hour, one("Facebook"))
	r.broken = nil
	r.want(time.Hour)

	// A notes reminder that did not arrive is sent again too.
	r.turn("notes", true)
	day := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	r.idea("n", day)
	r.broken = post.RetryLater{Reason: "offline"}
	say := "A note is waiting in Tapal. Read it before your post at 17:30."
	r.Clock = time.Date(2026, 12, 23, 3, 30, 0, 0, time.UTC)
	r.want(0, say)
	r.broken = nil
	r.want(10*time.Minute, say)
	r.want(10 * time.Minute)
}

func TestRemindersNeverHoldBackAlerts(t *testing.T) {
	r := newReminded(t)
	r.turn("comments", true)
	r.Add(0, false, "fb")
	r.want(0)
	stuck, asked, problems := make(chan struct{}), make(chan struct{}, 1), make(chan string, 1)
	r.S.Alert = func(_ context.Context, text string) error {
		if strings.HasPrefix(text, "Tapal needs you") {
			problems <- text
			return nil
		}
		asked <- struct{}{}
		<-stuck
		return post.RetryLater{Reason: "offline"}
	}
	r.Clock = r.Clock.Add(time.Hour)
	r.Must(r.S.Tick())
	<-asked
	fail := func() {
		t.Helper()
		_, err := r.Store.DB.Exec(`INSERT INTO posts (text, run_at, draft) VALUES ('x', ?, 0); INSERT INTO targets (post_id, account_id, status) VALUES (last_insert_rowid(), 'x', 'failed')`, r.Clock.UnixMilli())
		r.Must(err)
		r.Must(r.S.Tick())
		select {
		case <-problems:
		case <-time.After(5 * time.Second):
			t.Fatal("no alert")
		}
	}
	fail() // while a reminder is on its way
	close(stuck)
	r.S.Wait()
	fail() // and just after one that did not arrive
	r.S.Wait()
}

func TestRemindOfNotes(t *testing.T) {
	r := newReminded(t)
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	r.Must(err)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, kolkata) }
	note := func(before string) string {
		return "A note is waiting in Tapal. Read it before your post at " + before + "."
	}
	go24 := func(day, hour, minute int, messages ...string) {
		t.Helper()
		r.Clock = at(day, hour, minute)
		r.want(0, messages...)
	}
	r.idea("secret note", at(23, 18, 0))
	go24(23, 9, 0) // off
	r.turn("notes", true)
	go24(23, 9, 5, note("18:00"))
	go24(23, 9, 10)

	// All ideas of a day come at once. Drafts, ideas without notes and other days do not count.
	r.turn("notes", false)
	r.turn("notes", true)
	r.idea("n", at(24, 18, 0), at(24, 12, 30), at(25, 0, 30))
	r.idea("n", at(24, 13, 0))
	r.idea(" \n", at(24, 11, 0))
	_, draft := r.idea("n", at(24, 11, 0))
	r.Must(r.Store.SavePost(draft[0], true))
	go24(24, 8, 59)
	go24(24, 9, 0, "Notes of 2 ideas are waiting in Tapal. Read them before your first post at 12:30.")
	go24(24, 15, 0)

	// Just after midnight is told the evening before, and an early post an hour before.
	go24(24, 23, 29)
	go24(24, 23, 30, note("00:30"))
	go24(25, 9, 0)
	_, early := r.idea("n", at(26, 6, 0), at(26, 20, 0))
	go24(26, 4, 59)
	go24(26, 5, 0, note("06:00"))
	go24(26, 9, 0)

	// Moved within the day it was told for: not again. Moved to another day: again.
	early[1].Date, early[1].Revision = at(26, 22, 0), 0
	r.Must(r.Store.SavePost(early[1], false))
	go24(26, 9, 30)
	early[1].Date = at(27, 20, 0)
	r.Must(r.Store.SavePost(early[1], false))
	go24(26, 9, 40)
	go24(27, 9, 0, note("20:00"))
	r.Must(r.Store.SaveSettings("America/New_York", nil)) // still the day before there
	go24(27, 9, 30)
	go24(27, 19, 45)
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil))

	// Tapal was off in the morning: a little late is fine, much later is not, and never once the post is out.
	r.idea("n", at(28, 20, 0))
	go24(28, 12, 0, note("20:00"))
	r.idea("n", at(29, 20, 0))
	go24(29, 12, 1)
	r.idea("n", at(30, 9, 15))
	go24(30, 9, 20)

	// Scheduled in the afternoon for the evening: the user was just there.
	go24(30, 14, 0)
	r.idea("n", at(30, 20, 0))
	go24(30, 14, 1)

	// Turned on after the time for today has passed.
	r.turn("notes", false)
	r.idea("n", at(31, 20, 0))
	go24(31, 9, 30)
	r.turn("notes", true)
	go24(31, 9, 31)
}

func TestNotesWhenTheClocksChange(t *testing.T) {
	r := newReminded(t)
	r.Must(r.Store.SaveSettings("Europe/London", nil))
	r.turn("notes", true)
	r.idea("n", time.Date(2027, 3, 28, 17, 0, 0, 0, time.UTC))
	r.Clock = time.Date(2027, 3, 28, 7, 59, 0, 0, time.UTC)
	r.want(0)
	r.want(time.Minute, "A note is waiting in Tapal. Read it before your post at 18:00.")
	r.want(time.Hour)
}

func TestRestoreRepeatsNoReminder(t *testing.T) {
	r := newReminded(t)
	dir := filepath.Dir(r.Path)
	r.Must(r.Store.Close())
	r.Path = filepath.Join(dir, "tapal.db")
	r.Open()
	r.Must(store.AddAccounts(r.Store))
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil))
	r.listen()
	r.turn("comments", true)
	r.turn("notes", true)
	r.idea("n", time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))
	r.Clock = time.Date(2026, 12, 23, 2, 40, 0, 0, time.UTC)
	r.Add(0, false, "fb")
	r.want(0)
	out := filepath.Join(t.TempDir(), "b.zip")
	r.Must(store.Backup(dir, out))
	r.want(time.Hour, one("Facebook")+"\nA note is waiting in Tapal. Read it before your post at 17:30.")
	r.Must(r.Store.Close())
	fresh := filepath.Join(t.TempDir(), "new")
	r.Clock = r.Clock.Add(time.Minute)
	r.Must(store.Restore(fresh, out, r.Clock, true))
	r.Path = filepath.Join(fresh, "tapal.db")
	r.Open()
	r.listen()
	r.want(0)
	r.want(time.Hour)
	r.Add(0, false, "x")
	r.want(0)
	r.want(time.Hour, one("X")) // still on
}
