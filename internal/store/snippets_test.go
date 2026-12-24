package store

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSavedTextsInAnOlderDatabaseAndABackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tapal.db")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	const before = 11 // how many migrations there were before saved texts
	if _, err := db.Exec(schema + ";" + strings.Join(migrations[:before], ";") + fmt.Sprintf(`; PRAGMA user_version = %d;
		INSERT INTO posts (text, run_at, draft) VALUES ('kept', 0, 1)`, before)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if posts, err := s.Posts(); err != nil || len(posts) != 1 || posts[0].Text != "kept" {
		t.Fatal(posts, err)
	}
	want := []Snippet{{Name: "Coffee tags", Text: "#coffee\n#tea"}}
	if want[0].ID, err = s.SaveSnippet(want[0]); err != nil {
		t.Fatal(err)
	}
	zip, fresh := filepath.Join(t.TempDir(), "b.zip"), filepath.Join(t.TempDir(), "new")
	if err := Backup(dir, zip); err != nil {
		t.Fatal(err)
	}
	if err := Restore(fresh, zip, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	r, err := Open(filepath.Join(fresh, "tapal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got, err := r.Snippets(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
}
