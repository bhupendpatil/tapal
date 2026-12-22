package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFilesMoveToTheirOwnTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	old := schema
	for _, m := range migrations[:4] {
		old += ";" + m
	}
	if _, err := db.Exec(old + `; PRAGMA user_version = 4;
		INSERT INTO accounts (id, platform, name) VALUES ('fb', 'fb', 'fb'), ('x', 'x', 'x');
		INSERT INTO media (id, file, name, kind, size) VALUES (1, 'a', 'a', 'image', 1), (2, 'b', 'b', 'image', 1), (3, 'c', 'c', 'image', 1);
		INSERT INTO posts (id, text, media, alt, options, run_at, draft) VALUES
			(7, 'kept', '[2,1,99]', '{"1":"A \"red\" kettle"}', '{"kind":"reel","cover":3}', 5000, 0), (8, 'words only', '[]', '{}', '{}', 6000, 1);
		INSERT INTO targets (id, post_id, account_id, status, url, remote_id, sent) VALUES (5, 7, 'fb', 'published', 'u', 'r', '{"text":"went out","media":[2]}'), (6, 7, 'x', 'failed', '', '', '')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // opening it again changes nothing
		s, err := OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		posts, err := s.Posts()
		if err != nil || len(posts) != 2 {
			t.Fatal(posts, err)
		}
		p := posts[0]
		if !reflect.DeepEqual(p.Media, []int64{2, 1}) || !reflect.DeepEqual(p.Alt, map[int64]string{1: `A "red" kettle`}) || p.Options != (Options{Kind: "reel", Cover: 3}) {
			t.Errorf("%+v", p)
		}
		if fb := p.Targets["fb"]; fb.Status != published || fb.URL != "u" || fb.Sent == nil || fb.Sent.Text != "went out" || p.Targets["x"].Status != failed {
			t.Errorf("%+v", p.Targets)
		}
		if len(posts[1].Media) != 0 || posts[1].Status != draft {
			t.Errorf("%+v", posts[1])
		}
		var broken int
		if err := s.db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil || broken != 0 {
			t.Error(broken, err)
		}
		s.Close()
	}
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

func TestMoveIdea(t *testing.T) {
	r := newRig(t)
	one, two := r.add(time.Hour, false, "fb"), r.add(26*time.Hour, true, "x")
	other := r.add(time.Hour, false, "fb")
	_, err := r.store.db.Exec(`INSERT INTO ideas VALUES (1, 'i', '', ''); UPDATE posts SET idea_id = 1 WHERE id IN (?, ?)`, one.ID, two.ID)
	r.must(err)
	day := 24 * time.Hour
	r.must(r.store.MoveIdea(1, map[int64]time.Time{one.ID: one.Date.Add(day), two.ID: two.Date.Add(day)}, r.clock))
	if a, b := r.want(one.ID, scheduled, 0), r.want(two.ID, draft, 0); !a.Date.Equal(one.Date.Add(day)) || !b.Date.Equal(two.Date.Add(day)) {
		t.Fatal(a.Date, b.Date)
	}
	for name, c := range map[string]struct {
		to   map[int64]time.Time
		want error
	}{
		"past":       {map[int64]time.Time{two.ID: r.clock.Add(day), one.ID: r.clock.Add(-time.Minute)}, errPast},
		"other idea": {map[int64]time.Time{one.ID: r.clock.Add(day), other.ID: r.clock.Add(day)}, errStale},
		"gone":       {map[int64]time.Time{one.ID: r.clock.Add(day), 99: r.clock.Add(day)}, errStale},
		"none":       {nil, errStale},
	} {
		if err := r.store.MoveIdea(1, c.to, r.clock); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
		if got := r.want(one.ID, scheduled, 0); !got.Date.Equal(one.Date.Add(day)) {
			t.Error(name, "moved half of the idea")
		}
	}
	r.clock = r.clock.Add(27 * time.Hour)
	r.tick()
	r.want(one.ID, missed, 0)
	r.must(r.store.MoveIdea(1, map[int64]time.Time{one.ID: r.clock}, r.clock))
	r.tick()
	r.want(one.ID, published, 1)
	if err := r.store.MoveIdea(1, map[int64]time.Time{one.ID: r.clock.Add(day)}, r.clock); !errors.Is(err, errStale) {
		t.Error("moved a post that is out:", err)
	}
}

func TestIdeaName(t *testing.T) {
	for in, want := range map[string]string{
		"": "Untitled idea", " \n x": "x", "One two\nthree": "One two",
		strings.Repeat("word ", 20): strings.TrimSpace(strings.Repeat("word ", 12)) + "…",
		strings.Repeat("é", 70):     strings.Repeat("é", 60) + "…",
	} {
		if got := ideaName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
