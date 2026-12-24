package store_test

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestRestoreForgetsWhatWasPrepared(t *testing.T) {
	r, dir := testkit.DataDir(t)
	r.Pub.OnPrepare = func(_ context.Context, j post.Job) error { return j.Keep("used since") }
	p := r.Add(30*time.Minute, false, "fb")
	r.Tick()
	out := filepath.Join(t.TempDir(), "b.zip")
	r.Must(store.Backup(dir, out))
	r.Must(r.Store.Close())
	fresh := filepath.Join(t.TempDir(), "new")
	r.Must(store.Restore(fresh, out, r.Clock, true))
	r.Path = filepath.Join(fresh, "tapal.db")
	r.Open()
	r.Clock = r.Clock.Add(30 * time.Minute)
	r.Tick()
	r.Want(p.ID, store.Published, 1)
	if len(r.Pub.Prepared) != 2 || r.Pub.Prepared[1].Prepared != "" {
		t.Fatalf("%+v", r.Pub.Prepared)
	}
}

func TestBackupAndRestore(t *testing.T) {
	r, dir := testkit.DataDir(t)
	later := &post.Post{Date: r.Clock.Add(48 * time.Hour), Text: "later", Acc: []string{"fb"}, Per: map[string]string{"fb": "own"}, Media: []int64{r.File(dir, "cat.png")}}
	r.Must(r.Store.SavePost(later, false))
	soon := r.Add(time.Hour, false, "fb")
	out := filepath.Join(t.TempDir(), "b.zip")
	r.Must(store.Backup(dir, out)) // while the store is open, as when Tapal is running
	if err := store.Backup(dir, out); err == nil || !strings.Contains(err.Error(), "choose another name") {
		t.Fatal("an existing backup was overwritten")
	}
	if err := store.Restore(dir, out, r.Clock, false); err == nil {
		t.Fatal("restored over existing posts")
	}

	// The soon post goes out after the backup. Restoring must not send it a second time.
	r.Clock = r.Clock.Add(time.Hour)
	r.Tick()
	r.Want(soon.ID, store.Published, 1)
	r.Must(r.Store.Close())
	fresh := filepath.Join(t.TempDir(), "new")
	r.Clock = r.Clock.Add(10 * time.Minute)
	kept := filepath.Join(t.TempDir(), "kept")
	r.Must(store.Restore(kept, out, r.Clock, true))
	r.Must(store.Restore(fresh, out, r.Clock, false))
	r.Path = filepath.Join(kept, "tapal.db")
	r.Open()
	r.Want(later.ID, store.Scheduled, 1)
	r.Must(r.Store.Close())
	r.Path = filepath.Join(fresh, "tapal.db")
	r.Open()
	r.Must(r.S.Recover())
	r.Tick()
	r.Want(soon.ID, store.Unknown, 1)
	if got := r.Want(later.ID, store.Draft, 1); got.Per["fb"] != "own" || len(got.Media) != 1 {
		t.Fatalf("%+v", got)
	}
	if b, err := os.ReadFile(filepath.Join(fresh, "media", "cat.png")); err != nil || string(b) != "data of cat.png" {
		t.Fatal(string(b), err)
	}
}

func TestBackupDoesNotUpgradeLiveData(t *testing.T) {
	r, dir := testkit.DataDir(t)
	_, err := r.Store.DB.Exec(`PRAGMA user_version = 0`)
	r.Must(err)
	r.Must(store.Backup(dir, filepath.Join(t.TempDir(), "b.zip")))
	var v int
	r.Must(r.Store.DB.QueryRow(`PRAGMA user_version`).Scan(&v))
	if v != 0 {
		t.Fatal("the backup upgraded the data to version", v)
	}
}

func TestMockDataIsNeverUsedForReal(t *testing.T) {
	r := testkit.New(t)
	r.Must(r.Store.UseMode("mock"))
	r.Must(r.Store.UseMode("mock"))
	if r.Store.UseMode("live") == nil {
		t.Fatal("pretend posts could be sent for real")
	}
}

func TestRestoreRefusesOtherZips(t *testing.T) {
	for _, name := range []string{"../evil.txt", "media/../../evil.png", "media/.DS_Store", "media/", "notes.txt"} {
		out := filepath.Join(t.TempDir(), "x.zip")
		f, _ := os.Create(out)
		z := zip.NewWriter(f)
		z.Create(name)
		z.Close()
		f.Close()
		dir := filepath.Join(t.TempDir(), "data")
		if err := store.Restore(dir, out, time.Now(), false); err == nil {
			t.Errorf("accepted %q", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "tapal.db")); err == nil {
			t.Errorf("%q left a database behind", name)
		}
	}
}

func TestBackupSkipsStrayFiles(t *testing.T) {
	r, _ := testkit.DataDir(t)
	r.Store.Close()
	dir := filepath.Join(t.TempDir(), "tapal [new]") // brackets mean something else in a search pattern
	r.Must(os.CopyFS(dir, os.DirFS(filepath.Dir(r.Path))))
	r.Must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	for _, n := range []string{".DS_Store", "Thumbs.db", "abc.png"} {
		r.Must(os.WriteFile(filepath.Join(dir, "media", n), []byte(n), 0o600))
	}
	out := filepath.Join(t.TempDir(), "b.zip")
	r.Must(store.Backup(dir, out))
	// An older backup, which still has such files in it.
	old := filepath.Join(t.TempDir(), "old.zip")
	in, err := zip.OpenReader(out)
	r.Must(err)
	f, err := os.Create(old)
	r.Must(err)
	z := zip.NewWriter(f)
	for _, e := range in.File {
		r.Must(z.Copy(e))
	}
	_, err = z.Create("media/.DS_Store")
	r.Must(err)
	r.Must(z.Close())
	r.Must(f.Close())
	in.Close()
	for _, from := range []string{out, old} {
		to := filepath.Join(t.TempDir(), "data")
		r.Must(store.Restore(to, from, time.Now(), false))
		if left, _ := os.ReadDir(filepath.Join(to, "media")); len(left) != 1 || left[0].Name() != "abc.png" {
			t.Errorf("%v", left)
		}
	}
	// A log left behind by another database must not be mixed in.
	to := t.TempDir()
	r.Must(os.WriteFile(filepath.Join(to, "tapal.db-wal"), []byte("old"), 0o600))
	if store.Restore(to, out, time.Now(), false) == nil {
		t.Error("restored next to an old log")
	}
}
