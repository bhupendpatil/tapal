package schedule_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func chainRig(t *testing.T, texts ...string) (*testkit.Rig, *post.Post) {
	r, dir := testkit.DataDir(t)
	r.S.MediaDir = filepath.Join(dir, "media")
	r.Must(store.AddAccounts(r.Store))
	p := &post.Post{Date: r.Clock, Text: texts[0], Comment: "Link", Acc: []string{"th"}}
	for _, text := range texts[1:] {
		p.More = append(p.More, post.Part{Text: text})
	}
	return r, p
}

func texts(jobs []post.Job) (out []string) {
	for _, j := range jobs {
		out = append(out, j.Text)
	}
	return out
}

func ticks(r *testkit.Rig, n int) {
	for range n {
		r.Tick()
	}
}

func TestChainGoesOutInOrder(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	a, b := r.File(filepath.Dir(r.S.MediaDir), "a.jpg"), r.File(filepath.Dir(r.S.MediaDir), "b.jpg")
	_, err := r.Store.DB.Exec(`UPDATE media SET kind = 'video'`) // so nothing is converted
	r.Must(err)
	p.Acc, p.Media, p.Alt = []string{"fb", "th"}, []int64{a}, map[int64]string{a: "A", b: "B"}
	p.More[1].Media = []int64{b}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 6)
	var sent []post.Job
	for _, j := range r.Pub.Sent {
		if j.Account == "th" {
			sent = append(sent, j)
		}
	}
	if len(r.Pub.Sent) != 4 || !slices.Equal(texts(sent), []string{"one", "two", "three"}) {
		t.Fatal(texts(r.Pub.Sent))
	}
	if sent[0].RemoteID != "" || sent[1].RemoteID != "id-th" || !slices.Equal(sent[2].Media, []int64{b}) || len(sent[1].Media) != 0 {
		t.Fatalf("%+v", sent)
	}
	if len(r.Pub.Comments) != 2 {
		t.Fatal(len(r.Pub.Comments), "comments") // one on each platform, only at the end
	}
	got := r.Want(p.ID, store.Published, 4).Targets
	if s := got["th"].Sent; len(s.More) != 2 || s.Text != "one" || s.More[1].Text != "three" || s.Comment != "Link" || s.Alt[b] != "B" || got["fb"].Sent.More != nil {
		t.Fatalf("%+v", s)
	}
	// What went out stays, also once the post says something else.
	r.Must(r.Store.DeletePost(r.Add(time.Hour, true, "fb").ID))
	_, err = r.Store.DB.Exec(`DELETE FROM post_media`)
	r.Must(err)
	old := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{"a.jpg", "b.jpg"} {
		r.Must(os.Chtimes(filepath.Join(r.S.MediaDir, name), old, old))
	}
	r.Must(store.CleanMedia(r.Store, r.S.MediaDir, time.Now()))
	if files, err := r.Store.Files(r.S.MediaDir, []int64{a, b}); err != nil || len(files) != 2 {
		t.Fatal("a file of a sent part is gone:", err)
	}
}

func TestChainStopsHalfway(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	r.Pub.Reply = func(j post.Job) error {
		if j.Text == "two" {
			return post.Rejected{Reason: "no"}
		}
		return nil
	}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 4)
	got := r.Want(p.ID, store.Failed, 2)
	if th := got.Targets["th"]; len(th.Sent.Parts()) != 1 || th.Error != "no" || th.URL == "" || th.Comment != "" {
		t.Fatalf("%+v", th)
	}
	// The part that is out can not be changed, dropped or sent again, however someone tries.
	change := func(f func(*post.Post)) *post.Post {
		q := *got
		q.Date, q.More = r.Clock, slices.Clone(got.More)
		f(&q)
		return &q
	}
	for name, f := range map[string]func(*post.Post){
		"text":     func(q *post.Post) { q.Text = "ONE" },
		"own text": func(q *post.Post) { q.Per = map[string]string{"th": "ONE"} },
		"file":     func(q *post.Post) { q.Media = []int64{1} },
		"removed":  func(q *post.Post) { q.Acc = []string{"fb"} },
		"no rest":  func(q *post.Post) { q.More = nil },
	} {
		if err := r.Store.SavePost(change(f), false); !errors.Is(err, store.ErrPartOut) {
			t.Error(name, err)
		}
	}
	if err := r.Store.SavePost(change(func(*post.Post) {}), true); !errors.Is(err, store.ErrPosted) {
		t.Error("became a draft:", err)
	}
	r.Must(r.Store.SavePost(change(func(q *post.Post) { q.More[0].Text = "better" }), false))
	ticks(r, 5)
	r.Want(p.ID, store.Published, 4)
	if got := texts(r.Pub.Sent); !slices.Equal(got, []string{"one", "two", "better", "three"}) || len(r.Pub.Comments) != 1 {
		t.Fatal(got, len(r.Pub.Comments))
	}
}

func TestChainWindowOpenedTooEarly(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	r.Must(r.Store.SavePost(p, false))
	old := r.Want(p.ID, store.Scheduled, 0)
	ticks(r, 2)
	r.Want(p.ID, store.Scheduled, 2)
	old.Date, old.More[0].Text = r.Clock, "changed too late"
	if err := r.Store.SavePost(old, false); !errors.Is(err, store.ErrPartOut) {
		t.Fatal(err)
	}
	old.More = old.More[1:] // removing part 2 must not make part 3 disappear
	if err := r.Store.SavePost(old, false); !errors.Is(err, store.ErrPartOut) {
		t.Fatal(err)
	}
}

func TestChainLeftAsItIs(t *testing.T) {
	r, p := chainRig(t, "one", "two")
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error {
		if j.Part == 1 {
			return post.Rejected{Reason: "no"}
		}
		return nil
	}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 3)
	r.Must(r.Store.Resolve(p.ID, "th", true))
	got := r.Want(p.ID, store.Published, 1).Targets["th"]
	if got.Error != "Only the first 1 of 2 parts went out." || got.Comment != "" || got.Sent.Comment != "" {
		t.Fatalf("%+v", got)
	}
	ticks(r, 3)
	r.Want(p.ID, store.Published, 1)
	if len(r.Pub.Comments) != 0 {
		t.Fatal("a comment on a chain that was left")
	}
	if err := r.Store.Resolve(p.ID, "th", true); !errors.Is(err, store.ErrSettled) {
		t.Fatal(err)
	}
}

func TestChainWithoutAnAnswer(t *testing.T) {
	// The answer about part `lost` never comes, and the user looks.
	for _, c := range []struct {
		lost         string
		there        bool
		status, says string
		out          int
	}{
		{"one", true, store.Failed, "no link", 1},
		{"two", true, store.Published, "", 2},
		{"two", false, store.Failed, "You checked", 1},
	} {
		r, p := chainRig(t, "one", "two")
		r.Pub.Reply = func(j post.Job) error {
			if j.Text == c.lost {
				return errors.New("lost")
			}
			return nil
		}
		r.Must(r.Store.SavePost(p, false))
		ticks(r, 3)
		r.Want(p.ID, store.Unknown, -1)
		r.Must(r.Store.Resolve(p.ID, "th", c.there))
		got := r.Target("th", p.ID)
		if got.Status != c.status || !strings.Contains(got.Error, c.says) || len(got.Sent.Parts()) != c.out {
			t.Errorf("%+v: %+v", c, got)
		}
		n := len(r.Pub.Sent)
		ticks(r, 3)
		if len(r.Pub.Sent) != n {
			t.Error("something was sent without asking")
		}
		p.Date, p.Revision = r.Clock, 0
		switch err := r.Store.SavePost(p, false); {
		case c.lost == "one" && !errors.Is(err, store.ErrNoLink):
			t.Error("goes on without a link:", err)
		case c.lost == "two" && err != nil && !c.there:
			t.Error(err)
		}
	}
}

func TestChainAfterARestart(t *testing.T) {
	r, p := chainRig(t, "one", "two")
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Want(p.ID, store.Scheduled, 1)
	// Stopped between two parts, for two hours: the rest is not sent late without asking.
	r.Must(r.Store.Close())
	r.Open()
	r.Must(r.S.Recover())
	r.Clock = r.Clock.Add(2 * time.Hour)
	ticks(r, 3)
	if got := r.Want(p.ID, store.Missed, 1).Targets["th"]; len(got.Sent.Parts()) != 1 {
		t.Fatalf("%+v", got)
	}
	p.Date, p.Revision = r.Clock, 0
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 3)
	r.Want(p.ID, store.Published, 2)
	if got := texts(r.Pub.Sent); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatal(got)
	}
}

func TestChainHalfwayCannotBeSplitOff(t *testing.T) {
	r, p := chainRig(t, "one", "two")
	p.Acc = []string{"fb", "th"}
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "fb" || j.Part == 1 {
			return post.Rejected{Reason: "no"}
		}
		return nil
	}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 3)
	if _, err := r.Store.SplitPost(p.ID, "th", r.Clock); !errors.Is(err, store.ErrPartOut) {
		t.Fatal("a copy would send the first part again:", err)
	}
	if _, err := r.Store.SplitPost(p.ID, "fb", r.Clock); err != nil {
		t.Fatal(err)
	}
}

func TestChainNeedsTheLinkOfTheLastPart(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	r.Pub.Reply = func(j post.Job) error {
		if j.Text == "two" {
			return errors.New("lost")
		}
		return nil
	}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 3)
	r.Must(r.Store.Resolve(p.ID, "th", true))
	p.Date, p.Revision = r.Clock, 0
	if err := r.Store.SavePost(p, false); !errors.Is(err, store.ErrNoLink) {
		t.Fatal("part three would go under part one:", err)
	}
	// Even if it got this far, it must not start a new chain.
	_, err := r.Store.DB.Exec(`UPDATE targets SET status = 'scheduled'`)
	r.Must(err)
	ticks(r, 2)
	r.Want(p.ID, store.Failed, 2)
}

func TestChainThatTakesHours(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	r.Pub.Reply = func(post.Job) error { r.Clock = r.Clock.Add(50 * time.Minute); return nil }
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 4)
	r.Want(p.ID, store.Published, 3)
}

// The rest of a chain must not go under a post of another account.
func TestChainAfterDisconnect(t *testing.T) {
	r, p := chainRig(t, "one", "two", "three")
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	out := len(r.Pub.Sent)
	if out == 0 || out == 3 {
		t.Fatal(out, "parts are out")
	}
	r.Must(r.Store.ForgetLogin("th"))
	again, err := r.Store.Posts()
	r.Must(err)
	again[0].Date = r.Clock.Add(time.Minute)
	if err := r.Store.SavePost(again[0], false); !errors.Is(err, store.ErrNoLink) {
		t.Error(err)
	}
	r.Clock = r.Clock.Add(2 * time.Minute)
	ticks(r, 3)
	if len(r.Pub.Sent) != out {
		t.Error(texts(r.Pub.Sent))
	}
}
