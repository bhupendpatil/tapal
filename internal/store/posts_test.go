package store_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestCannotChangeWhileSending(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(0, false, "fb")
	r.Pub.Reply = func(post.Job) error {
		if err := r.Store.SavePost(p, false); !errors.Is(err, store.ErrBusy) {
			t.Errorf("save: %v", err)
		}
		if err := r.Store.DeletePost(p.ID); !errors.Is(err, store.ErrBusy) {
			t.Errorf("delete: %v", err)
		}
		return nil
	}
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	r.Must(r.Store.DeletePost(p.ID))
}

func TestEditsKeepTargetsAndCountRevisions(t *testing.T) {
	r, dir := testkit.DataDir(t)
	a, b := r.File(dir, "a.png"), r.File(dir, "b.png")
	rows := func(id int64) (out string) {
		t.Helper()
		r.Must(r.Store.DB.QueryRow(`SELECT revision || ':' || (SELECT group_concat(id || account_id || status, ' ' ORDER BY id) FROM targets WHERE post_id = p.id) FROM posts p WHERE id = ?`, id).Scan(&out))
		return out
	}
	p := &post.Post{Date: r.Clock.Add(time.Hour), Text: "x", Acc: []string{"fb", "x"}, Media: []int64{a, b}, Alt: map[int64]string{a: " A "}}
	r.Must(r.Store.SavePost(p, false))
	if got := rows(p.ID); got != "1:1fbscheduled 2xscheduled" {
		t.Fatal(got)
	}
	_, err := r.Store.DB.Exec(`UPDATE targets SET status = 'failed', error = 'no', tries = 3 WHERE account_id = 'x'`)
	r.Must(err)
	p.Media, p.Per = []int64{b, a}, map[string]string{"x": "own"}
	r.Must(r.Store.SavePost(p, false))
	got := r.Want(p.ID, store.Scheduled, 0)
	if rows(p.ID) != "2:1fbscheduled 2xscheduled" || got.Targets["x"].Error != "" || got.Per["x"] != "own" || !reflect.DeepEqual(got.Media, []int64{b, a}) || !reflect.DeepEqual(got.Alt, map[int64]string{a: "A"}) {
		t.Fatalf("%s %+v", rows(p.ID), got)
	}
	p.Acc = []string{"x"}
	r.Must(r.Store.SavePost(p, true))
	if got := rows(p.ID); got != "3:2xscheduled" {
		t.Fatal(got)
	}

	// A save that fails changes nothing, and a file in use cannot be deleted.
	p.Text, p.Media = "lost", []int64{12345}
	if r.Store.SavePost(p, true) == nil {
		t.Fatal("saved a file that does not exist")
	}
	if got := r.Want(p.ID, store.Draft, 0); got.Text != "x" || len(got.Media) != 2 || rows(p.ID) != "3:2xscheduled" {
		t.Fatalf("%+v", got)
	}
	if _, err := r.Store.DB.Exec(`DELETE FROM media WHERE id = ?`, a); err == nil {
		t.Fatal("deleted a file that a post uses")
	}
	r.Must(r.Store.DeletePost(p.ID))
	var left string
	r.Must(r.Store.DB.QueryRow(`SELECT (SELECT count(*) FROM post_media) || ' ' || (SELECT count(*) FROM targets)`).Scan(&left))
	if left != fmt.Sprint(0, 0) {
		t.Fatal(left)
	}
}

func TestSplitPost(t *testing.T) {
	r, dir := testkit.DataDir(t)
	a := r.File(dir, "a.png")
	p := &post.Post{Date: r.Clock.Add(2 * time.Hour), Text: "All\nmore", Acc: []string{"fb", "x"}, Per: map[string]string{"x": "Own"}, Media: []int64{a}, Alt: map[int64]string{a: "A"}, Comment: "c", Options: post.Options{Kind: "reel", Cover: a}}
	r.Must(r.Store.SavePost(p, false))
	id, err := r.Store.SplitPost(p.ID, "x", r.Clock)
	r.Must(err)
	old, made := r.Want(p.ID, store.Scheduled, 0), r.Want(id, store.Scheduled, 0)
	if !reflect.DeepEqual(old.Acc, []string{"fb"}) || old.Text != "All\nmore" || old.Idea == 0 {
		t.Errorf("%+v", old)
	}
	if !reflect.DeepEqual(made.Acc, []string{"x"}) || made.Text != "Own" || len(made.Per) != 0 || made.Idea != old.Idea || !made.Date.Equal(old.Date) || !reflect.DeepEqual(made.Media, old.Media) || !reflect.DeepEqual(made.Alt, old.Alt) || !reflect.DeepEqual(made.Options, old.Options) || made.Comment != "c" {
		t.Errorf("%+v", made)
	}
	if ideas, err := r.Store.Ideas(); err != nil || len(ideas) != 1 || ideas[0].Name != "All" {
		t.Errorf("%+v %v", ideas, err)
	}
	if _, err := r.Store.SplitPost(p.ID, "fb", r.Clock); !errors.Is(err, store.ErrOnly) {
		t.Error(err)
	}
	if _, err := r.Store.SplitPost(p.ID, "x", r.Clock); !errors.Is(err, store.ErrNotFound) {
		t.Error(err)
	}
	r.Clock = r.Clock.Add(2 * time.Hour)
	r.Tick()
	r.Want(p.ID, store.Published, 2)
	r.Want(id, store.Published, 2)

	// Facebook is out and X failed. Splitting X off sends nothing and leaves Facebook alone.
	r.Pub.Reply = func(j post.Job) error {
		if j.Account == "x" {
			return post.Rejected{Reason: "no"}
		}
		return nil
	}
	p = r.Add(0, false, "fb", "x")
	r.Tick()
	if _, err := r.Store.SplitPost(p.ID, "fb", r.Clock); !errors.Is(err, store.ErrPosted) {
		t.Error(err)
	}
	id, err = r.Store.SplitPost(p.ID, "x", r.Clock)
	r.Must(err)
	r.Tick()
	r.Want(p.ID, store.Published, 4)
	r.Want(id, store.Draft, 4)

	d := r.Add(time.Hour, true, "fb", "x")
	id, err = r.Store.SplitPost(d.ID, "x", r.Clock)
	r.Must(err)
	r.Want(id, store.Draft, 4)
	r.Want(d.ID, store.Draft, 4)
}

func TestSplitWhileUploading(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(30*time.Minute, false, "fb", "x")
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error {
		if j.Account == "x" && j.Post == p.ID {
			_, err := r.Store.SplitPost(p.ID, "x", r.Clock)
			r.Must(err)
			if err := j.Keep("old"); !errors.Is(err, post.ErrChanged) {
				t.Error("the upload for the original was kept:", err)
			}
		}
		return nil
	}
	r.Tick()
	r.Clock = r.Clock.Add(30 * time.Minute)
	r.Tick()
	r.Want(p.ID, store.Published, 2) // once each
}

func TestStaleWindowCannotSave(t *testing.T) {
	r := testkit.New(t)
	p := r.Add(time.Hour, true, "fb", "x")
	posts, err := r.Store.Posts()
	r.Must(err)
	first, second := *posts[0], *posts[0] // two windows
	first.Text = "final"
	r.Must(r.Store.SavePost(&first, false))
	second.Text = "old"
	if err := r.Store.SavePost(&second, true); err != store.ErrEdited {
		t.Fatal(err)
	}
	if got := r.Want(p.ID, store.Scheduled, 0); got.Text != "final" {
		t.Fatal(got.Text)
	}
	// Splitting counts as an edit too, or the old window would add X again and it would get two posts.
	posts, err = r.Store.Posts()
	r.Must(err)
	before := *posts[0]
	_, err = r.Store.SplitPost(p.ID, "x", r.Clock)
	r.Must(err)
	if err := r.Store.SavePost(&before, false); err != store.ErrEdited {
		t.Fatal(err)
	}
	r.Clock = r.Clock.Add(time.Hour)
	r.Tick()
	if len(r.Pub.Sent) != 2 {
		t.Fatal(len(r.Pub.Sent), "sent, want one on each")
	}
}
