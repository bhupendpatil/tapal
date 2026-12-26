package schedule_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestByHand(t *testing.T) {
	r := testkit.New(t)
	r.S.Pub = schedule.ByHand{Publisher: r.Pub, Store: r.Store}
	var told []string
	r.S.Alert = func(_ context.Context, text string) error { told = append(told, text); return nil }
	r.Must(r.Store.SetByHand(true))

	p := &post.Post{Text: "Hello", Comment: "More"}
	if got := r.Goes("x", p); got.Status != store.Unknown || !got.Hand || got.Checking || len(r.Pub.Sent) != 0 {
		t.Fatalf("%+v, sent %v", got, r.Pub.Sent)
	}
	ticks(r, 3) // it only waits, however long that takes
	if len(told) != 1 || !strings.Contains(told[0], "X, ") || !strings.Contains(told[0], "by hand") || strings.Contains(told[0], "Hello") {
		t.Fatal(told)
	}
	r.Must(r.Store.Resolve(p.ID, "x", true))
	posts, err := r.Store.Posts()
	r.Must(err)
	if got := posts[0].Targets["x"]; got.Status != store.Published || got.Comment != "" || got.Sent == nil || got.Sent.Text != "Hello" {
		t.Errorf("after posting: %+v", got)
	}

	skipped := &post.Post{Text: "Two"}
	r.Goes("x", skipped)
	r.Must(r.Store.Resolve(skipped.ID, "x", false))
	ticks(r, 2)
	if len(told) != 2 && len(told) != 3 || len(r.Pub.Sent) != 0 {
		t.Error(told, r.Pub.Sent)
	}

	if got := r.Goes("fb", &post.Post{Text: "Other places go out"}); got.Status != store.Published {
		t.Errorf("Facebook: %+v", got)
	}

	// The scheduler of X can take it before its time, and then Tapal leaves it alone.
	ahead := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "Ahead", Comment: "More", Acc: []string{"fb", "x"}}
	r.Must(r.Store.SavePost(ahead, false))
	if err := r.Store.Resolve(ahead.ID, "fb", true); err == nil {
		t.Error("Facebook was marked as out before its time")
	}
	r.Must(r.Store.Resolve(ahead.ID, "x", true))
	before := len(told)
	r.Clock = ahead.Date
	ticks(r, 3)
	posts, err = r.Store.Posts()
	r.Must(err)
	for _, q := range posts {
		if q.ID == ahead.ID && (q.Targets["x"].Status != store.Published || q.Targets["x"].Comment != store.Scheduled || q.Targets["fb"].Status != store.Published) {
			t.Errorf("ahead of time: %+v", q.Targets)
		}
	}
	if len(told) != before {
		t.Error("asked again:", told[before:])
	}
	// The scheduler of X takes no reply, so that comes back once the post is out.
	r.Clock = r.Clock.Add(2 * time.Minute)
	ticks(r, 3)
	if len(told) != before+1 || !strings.Contains(told[before], "first reply by hand") {
		t.Error("the reply:", told[before:])
	}
	r.Must(r.Store.ResolveComment(ahead.ID, "x", true))
	ticks(r, 2)
	if len(told) != before+1 {
		t.Error("the reply was asked for again:", told[before:])
	}
	// With the reply inside the post, nothing is left to do.
	joined := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "Joined ", Comment: "More", Acc: []string{"fb", "x"}}
	r.Must(r.Store.SavePost(joined, false))
	r.Must(r.Store.ResolveWithReply(joined.ID, "x", true))
	before = len(told)
	r.Clock = joined.Date.Add(2 * time.Minute)
	ticks(r, 3)
	posts, err = r.Store.Posts()
	r.Must(err)
	for _, q := range posts {
		if x := q.Targets["x"]; q.ID == joined.ID && (x.Comment != "" || x.Sent == nil || x.Sent.Text != "Joined\n\nMore" || x.Sent.Comment != "") {
			t.Errorf("joined: %+v %+v", x, x.Sent)
		}
	}
	if len(told) != before {
		t.Error("asked for a reply that is out:", told[before:])
	}
	draft := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "Draft", Acc: []string{"x"}}
	r.Must(r.Store.SavePost(draft, true))
	if err := r.Store.Resolve(draft.ID, "x", true); err == nil {
		t.Error("a draft was marked as out")
	}

	// Once X is connected, Tapal posts there itself.
	_, err = r.Store.DB.Exec(`UPDATE accounts SET token = x'01' WHERE id = 'x'`)
	r.Must(err)
	if got := r.Goes("x", &post.Post{Text: "Three"}); got.Status != store.Published {
		t.Errorf("connected: %+v", got)
	}
	_, err = r.Store.DB.Exec(`UPDATE accounts SET token = NULL WHERE id = 'x'`)
	r.Must(err)

	// Turning it off stops what waits.
	later := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "Four", Acc: []string{"x"}}
	r.Must(r.Store.SavePost(later, false))
	r.Must(r.Store.SetByHand(false))
	posts, err = r.Store.Posts()
	r.Must(err)
	for _, q := range posts {
		if q.ID == later.ID && q.Targets["x"].Status != store.Failed {
			t.Errorf("still waiting: %+v", q.Targets["x"])
		}
	}
}

func TestThreadByHand(t *testing.T) {
	r := testkit.New(t)
	r.S.Pub = schedule.ByHand{Publisher: r.Pub, Store: r.Store}
	r.Must(r.Store.SetByHand(true))
	p := &post.Post{Text: "One", Comment: "Last", More: []post.Part{{Text: "Two"}, {Text: "Three"}}}
	if got := r.Goes("x", p); got.Status != store.Unknown || !got.Hand {
		t.Fatalf("%+v", got)
	}
	r.Must(r.Store.ResolveWithReply(p.ID, "x", true)) // a thread keeps its reply apart, whatever the page says
	posts, err := r.Store.Posts()
	r.Must(err)
	got := posts[0].Targets["x"]
	if got.Status != store.Published || got.Sent.Text != "One" || got.Sent.Comment != "Last" || len(got.Sent.More) != 2 || got.Sent.More[1].Text != "Three" {
		t.Errorf("%+v %+v", got, got.Sent)
	}

	// Once X is connected, only its first part could go out, so nothing does.
	r.Must(r.Store.SetByHand(false))
	if got := r.Goes("x", &post.Post{Text: "One", More: []post.Part{{Text: "Two"}}}); got.Status != store.Failed || !strings.Contains(got.Error, "only by hand") || len(r.Pub.Sent) != 0 {
		t.Errorf("%+v, sent %v", got, r.Pub.Sent)
	}
	if got := r.Goes("x", &post.Post{Text: "One"}); got.Status != store.Published {
		t.Errorf("a normal post: %+v", got)
	}
}
