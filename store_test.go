package main

import (
	"fmt"
	"path/filepath"
	"reflect"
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
