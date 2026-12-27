package schedule_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

// One place has the post already. The other one can still be stopped, and what is out stays out.
func TestStopTheRest(t *testing.T) {
	r := testkit.New(t)
	r.S.Pub = schedule.ByHand{Publisher: r.Pub, Store: r.Store}
	r.Must(r.Store.SetByHand(true))
	p := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "Hello", Acc: []string{"fb", "x"}}
	r.Must(r.Store.SavePost(p, false))
	r.Must(r.Store.Resolve(p.ID, "x", true))
	p.Revision, p.Acc = 0, []string{"x"}
	if err := r.Store.SavePost(p, true); !errors.Is(err, store.ErrPosted) {
		t.Error("what is out became a draft:", err)
	}
	p.Acc = nil
	if err := r.Store.SavePost(p, true); !errors.Is(err, store.ErrPosted) {
		t.Error("what is out became a draft without places:", err)
	}
	p.Acc = []string{"fb"}
	r.Must(r.Store.SavePost(p, true))
	r.Clock = p.Date.AddDate(0, 0, 1)
	ticks(r, 3)
	posts, err := r.Store.Posts()
	r.Must(err)
	if got := posts[0]; got.Status != store.Draft || got.Targets["x"].Status != store.Published || got.Targets["fb"].Status != store.Scheduled || len(r.Pub.Sent) != 0 {
		t.Errorf("%s %+v, sent %v", got.Status, got.Targets, r.Pub.Sent)
	}
}

// Skipping X is a choice and not a failure: no alert, and no lasting reminder.
func TestSkipByHand(t *testing.T) {
	r := testkit.New(t)
	r.S.Pub = schedule.ByHand{Publisher: r.Pub, Store: r.Store}
	var told []string
	r.S.Alert = func(_ context.Context, text string) error { told = append(told, text); return nil }
	r.Must(r.Store.SetByHand(true))
	alone := &post.Post{Text: "Alone"}
	r.Goes("x", alone)
	r.Must(r.Store.Resolve(alone.ID, "x", false))
	both := &post.Post{Date: r.Clock, Text: "Both", Acc: []string{"fb", "x"}}
	r.Must(r.Store.SavePost(both, false))
	ticks(r, 3)
	r.Must(r.Store.Resolve(both.ID, "x", false))
	before := len(told)
	ticks(r, 3)
	posts, err := r.Store.Posts()
	r.Must(err)
	for _, p := range posts {
		_, x := p.Targets["x"]
		if p.ID == alone.ID && p.Status != store.Draft || p.ID == both.ID && (p.Status != store.Published || x) {
			t.Errorf("%q is %s: %+v", p.Text, p.Status, p.Targets)
		}
	}
	if len(told) != before {
		t.Error("told about a skip:", told[before:])
	}
}

// A copy for a place without threads must not keep parts that nobody sees there.
func TestSplitDropsHiddenParts(t *testing.T) {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	for acc, want := range map[string]int{"th": 1, "fb": 0, "x": 0} {
		p := &post.Post{Date: r.Clock.AddDate(0, 0, 1), Text: "One", More: []post.Part{{Text: "Two", Media: []int64{}}}, Acc: []string{"th", "x", "fb"}}
		r.Must(r.Store.SavePost(p, false))
		id, err := r.Store.SplitPost(p.ID, acc, r.Clock)
		r.Must(err)
		posts, err := r.Store.Posts()
		r.Must(err)
		for _, q := range posts {
			if q.ID == id && len(q.More) != want {
				t.Errorf("%s keeps %d more parts", acc, len(q.More))
			}
		}
	}
}
