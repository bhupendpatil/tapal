package store

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
)

func TestOldDatabaseIsUpgraded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `; INSERT INTO posts (text, media, run_at, draft) VALUES ('kept', '[]', 0, 1)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // the second time there is nothing left to do
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if posts, err := s.Posts(); err != nil || len(posts) != 1 || posts[0].Text != "kept" {
			t.Fatal(posts, err)
		}
		s.Close()
	}
	db, _ = sql.Open("sqlite", path)
	db.Exec(`PRAGMA user_version = 999`)
	db.Close()
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("opened data from a newer Tapal")
	}
}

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
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		posts, err := s.Posts()
		if err != nil || len(posts) != 2 {
			t.Fatal(posts, err)
		}
		p := posts[0]
		if !reflect.DeepEqual(p.Media, []int64{2, 1}) || !reflect.DeepEqual(p.Alt, map[int64]string{1: `A "red" kettle`}) || !reflect.DeepEqual(p.Options, post.Options{Kind: "reel", Cover: 3}) {
			t.Errorf("%+v", p)
		}
		if fb := p.Targets["fb"]; fb.Status != Published || fb.URL != "u" || fb.Sent == nil || fb.Sent.Text != "went out" || p.Targets["x"].Status != Failed {
			t.Errorf("%+v", p.Targets)
		}
		if len(posts[1].Media) != 0 || posts[1].Status != Draft {
			t.Errorf("%+v", posts[1])
		}
		var broken int
		if err := s.DB.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil || broken != 0 {
			t.Error(broken, err)
		}
		s.Close()
	}
}
