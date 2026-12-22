package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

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

func TestEditsKeepTargetsAndCountRevisions(t *testing.T) {
	r, dir := dataDir(t)
	a, b := r.file(dir, "a.png"), r.file(dir, "b.png")
	rows := func(id int64) (out string) {
		t.Helper()
		r.must(r.store.db.QueryRow(`SELECT revision || ':' || (SELECT group_concat(id || account_id || status, ' ' ORDER BY id) FROM targets WHERE post_id = p.id) FROM posts p WHERE id = ?`, id).Scan(&out))
		return out
	}
	p := &Post{Date: r.clock.Add(time.Hour), Text: "x", Acc: []string{"fb", "x"}, Media: []int64{a, b}, Alt: map[int64]string{a: " A "}}
	r.must(r.store.SavePost(p, false))
	if got := rows(p.ID); got != "1:1fbscheduled 2xscheduled" {
		t.Fatal(got)
	}
	_, err := r.store.db.Exec(`UPDATE targets SET status = 'failed', error = 'no', tries = 3 WHERE account_id = 'x'`)
	r.must(err)
	p.Media, p.Per = []int64{b, a}, map[string]string{"x": "own"}
	r.must(r.store.SavePost(p, false))
	got := r.want(p.ID, scheduled, 0)
	if rows(p.ID) != "2:1fbscheduled 2xscheduled" || got.Targets["x"].Error != "" || got.Per["x"] != "own" || !reflect.DeepEqual(got.Media, []int64{b, a}) || !reflect.DeepEqual(got.Alt, map[int64]string{a: "A"}) {
		t.Fatalf("%s %+v", rows(p.ID), got)
	}
	p.Acc = []string{"x"}
	r.must(r.store.SavePost(p, true))
	if got := rows(p.ID); got != "3:2xscheduled" {
		t.Fatal(got)
	}

	// A save that fails changes nothing, and a file in use cannot be deleted.
	p.Text, p.Media = "lost", []int64{12345}
	if r.store.SavePost(p, true) == nil {
		t.Fatal("saved a file that does not exist")
	}
	if got := r.want(p.ID, draft, 0); got.Text != "x" || len(got.Media) != 2 || rows(p.ID) != "3:2xscheduled" {
		t.Fatalf("%+v", got)
	}
	if _, err := r.store.db.Exec(`DELETE FROM media WHERE id = ?`, a); err == nil {
		t.Fatal("deleted a file that a post uses")
	}
	r.must(r.store.DeletePost(p.ID))
	var left string
	r.must(r.store.db.QueryRow(`SELECT (SELECT count(*) FROM post_media) || ' ' || (SELECT count(*) FROM targets)`).Scan(&left))
	if left != fmt.Sprint(0, 0) {
		t.Fatal(left)
	}
}

func TestSplitPost(t *testing.T) {
	r, dir := dataDir(t)
	a := r.file(dir, "a.png")
	p := &Post{Date: r.clock.Add(2 * time.Hour), Text: "All\nmore", Acc: []string{"fb", "x"}, Per: map[string]string{"x": "Own"}, Media: []int64{a}, Alt: map[int64]string{a: "A"}, Comment: "c", Options: Options{Kind: "reel", Cover: a}}
	r.must(r.store.SavePost(p, false))
	id, err := r.store.SplitPost(p.ID, "x")
	r.must(err)
	old, made := r.want(p.ID, scheduled, 0), r.want(id, scheduled, 0)
	if !reflect.DeepEqual(old.Acc, []string{"fb"}) || old.Text != "All\nmore" || old.Idea == 0 {
		t.Errorf("%+v", old)
	}
	if !reflect.DeepEqual(made.Acc, []string{"x"}) || made.Text != "Own" || len(made.Per) != 0 || made.Idea != old.Idea || !made.Date.Equal(old.Date) || !reflect.DeepEqual(made.Media, old.Media) || !reflect.DeepEqual(made.Alt, old.Alt) || made.Options != old.Options || made.Comment != "c" {
		t.Errorf("%+v", made)
	}
	if ideas, err := r.store.Ideas(); err != nil || len(ideas) != 1 || ideas[0].Name != "All" {
		t.Errorf("%+v %v", ideas, err)
	}
	if _, err := r.store.SplitPost(p.ID, "fb"); !errors.Is(err, errOnly) {
		t.Error(err)
	}
	if _, err := r.store.SplitPost(p.ID, "x"); !errors.Is(err, errNotFound) {
		t.Error(err)
	}
	r.clock = r.clock.Add(2 * time.Hour)
	r.tick()
	r.want(p.ID, published, 2)
	r.want(id, published, 2)

	// Facebook is out and X failed. Splitting X off sends nothing and leaves Facebook alone.
	r.pub.reply = func(j Job) error {
		if j.Account == "x" {
			return Rejected{"no"}
		}
		return nil
	}
	p = r.add(0, false, "fb", "x")
	r.tick()
	if _, err := r.store.SplitPost(p.ID, "fb"); !errors.Is(err, errPosted) {
		t.Error(err)
	}
	id, err = r.store.SplitPost(p.ID, "x")
	r.must(err)
	r.tick()
	r.want(p.ID, published, 4)
	r.want(id, draft, 4)

	d := r.add(time.Hour, true, "fb", "x")
	id, err = r.store.SplitPost(d.ID, "x")
	r.must(err)
	r.want(id, draft, 4)
	r.want(d.ID, draft, 4)
}

func TestSplitWhileUploading(t *testing.T) {
	r := newRig(t)
	p := r.add(30*time.Minute, false, "fb", "x")
	r.pub.prepare = func(_ context.Context, j Job) error {
		if j.Account == "x" && j.post == p.ID {
			_, err := r.store.SplitPost(p.ID, "x")
			r.must(err)
			if err := j.Keep("old"); !errors.Is(err, errChanged) {
				t.Error("the upload for the original was kept:", err)
			}
		}
		return nil
	}
	r.tick()
	r.clock = r.clock.Add(30 * time.Minute)
	r.tick()
	r.want(p.ID, published, 2) // once each
}

func TestStaleWindowCannotSave(t *testing.T) {
	r := newRig(t)
	p := r.add(time.Hour, true, "fb", "x")
	posts, err := r.store.Posts()
	r.must(err)
	first, second := *posts[0], *posts[0] // two windows
	first.Text = "final"
	r.must(r.store.SavePost(&first, false))
	second.Text = "old"
	if err := r.store.SavePost(&second, true); err != errEdited {
		t.Fatal(err)
	}
	if got := r.want(p.ID, scheduled, 0); got.Text != "final" {
		t.Fatal(got.Text)
	}
	// Splitting counts as an edit too, or the old window would add X again and it would get two posts.
	posts, err = r.store.Posts()
	r.must(err)
	before := *posts[0]
	_, err = r.store.SplitPost(p.ID, "x")
	r.must(err)
	if err := r.store.SavePost(&before, false); err != errEdited {
		t.Fatal(err)
	}
	r.clock = r.clock.Add(time.Hour)
	r.tick()
	if len(r.pub.sent) != 2 {
		t.Fatal(len(r.pub.sent), "sent, want one on each")
	}
}
