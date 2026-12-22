package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoreForgetsWhatWasPrepared(t *testing.T) {
	r, dir := dataDir(t)
	r.pub.prepare = func(_ context.Context, j Job) error { return j.Keep("used since") }
	p := r.add(30*time.Minute, false, "fb")
	r.tick()
	out := filepath.Join(t.TempDir(), "b.zip")
	r.must(Backup(dir, out))
	r.must(r.store.Close())
	fresh := filepath.Join(t.TempDir(), "new")
	r.must(Restore(fresh, out, r.clock, true))
	r.path = filepath.Join(fresh, "tapal.db")
	r.open()
	r.clock = r.clock.Add(30 * time.Minute)
	r.tick()
	r.want(p.ID, published, 1)
	if len(r.pub.prepared) != 2 || r.pub.prepared[1].Prepared != "" {
		t.Fatalf("%+v", r.pub.prepared)
	}
}

func TestBackupAndRestore(t *testing.T) {
	r, dir := dataDir(t)
	later := &Post{Date: r.clock.Add(48 * time.Hour), Text: "later", Acc: []string{"fb"}, Per: map[string]string{"fb": "own"}, Media: []int64{r.file(dir, "cat.png")}}
	r.must(r.store.SavePost(later, false))
	soon := r.add(time.Hour, false, "fb")
	out := filepath.Join(t.TempDir(), "b.zip")
	r.must(Backup(dir, out)) // while the store is open, as when Tapal is running
	if err := Backup(dir, out); err == nil {
		t.Fatal("an existing backup was overwritten")
	}
	if err := Restore(dir, out, r.clock, false); err == nil {
		t.Fatal("restored over existing posts")
	}

	// The soon post goes out after the backup. Restoring must not send it a second time.
	r.clock = r.clock.Add(time.Hour)
	r.tick()
	r.want(soon.ID, published, 1)
	r.must(r.store.Close())
	fresh := filepath.Join(t.TempDir(), "new")
	r.clock = r.clock.Add(10 * time.Minute)
	kept := filepath.Join(t.TempDir(), "kept")
	r.must(Restore(kept, out, r.clock, true))
	r.must(Restore(fresh, out, r.clock, false))
	r.path = filepath.Join(kept, "tapal.db")
	r.open()
	r.want(later.ID, scheduled, 1)
	r.must(r.store.Close())
	r.path = filepath.Join(fresh, "tapal.db")
	r.open()
	r.must(r.s.Recover())
	r.tick()
	r.want(soon.ID, unknown, 1)
	if got := r.want(later.ID, draft, 1); got.Per["fb"] != "own" || len(got.Media) != 1 {
		t.Fatalf("%+v", got)
	}
	if b, err := os.ReadFile(filepath.Join(fresh, "media", "cat.png")); err != nil || string(b) != "data of cat.png" {
		t.Fatal(string(b), err)
	}
}

func TestBackupDoesNotUpgradeLiveData(t *testing.T) {
	r, dir := dataDir(t)
	_, err := r.store.db.Exec(`PRAGMA user_version = 0`)
	r.must(err)
	r.must(Backup(dir, filepath.Join(t.TempDir(), "b.zip")))
	var v int
	r.must(r.store.db.QueryRow(`PRAGMA user_version`).Scan(&v))
	if v != 0 {
		t.Fatal("the backup upgraded the data to version", v)
	}
}

func TestMockDataIsNeverUsedForReal(t *testing.T) {
	r := newRig(t)
	r.must(r.store.UseMode("mock"))
	r.must(r.store.UseMode("mock"))
	if r.store.UseMode("live") == nil {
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
		if err := Restore(dir, out, time.Now(), false); err == nil {
			t.Errorf("accepted %q", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "tapal.db")); err == nil {
			t.Errorf("%q left a database behind", name)
		}
	}
}

func TestBackupSkipsStrayFiles(t *testing.T) {
	r, _ := dataDir(t)
	r.store.Close()
	dir := filepath.Join(t.TempDir(), "tapal [new]") // brackets mean something else in a search pattern
	r.must(os.CopyFS(dir, os.DirFS(filepath.Dir(r.path))))
	r.must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	for _, n := range []string{".DS_Store", "Thumbs.db", "abc.png"} {
		r.must(os.WriteFile(filepath.Join(dir, "media", n), []byte(n), 0o600))
	}
	out := filepath.Join(t.TempDir(), "b.zip")
	r.must(Backup(dir, out))
	// An older backup, which still has such files in it.
	old := filepath.Join(t.TempDir(), "old.zip")
	in, err := zip.OpenReader(out)
	r.must(err)
	f, err := os.Create(old)
	r.must(err)
	z := zip.NewWriter(f)
	for _, e := range in.File {
		r.must(z.Copy(e))
	}
	_, err = z.Create("media/.DS_Store")
	r.must(err)
	r.must(z.Close())
	r.must(f.Close())
	in.Close()
	for _, from := range []string{out, old} {
		to := filepath.Join(t.TempDir(), "data")
		r.must(Restore(to, from, time.Now(), false))
		if left, _ := os.ReadDir(filepath.Join(to, "media")); len(left) != 1 || left[0].Name() != "abc.png" {
			t.Errorf("%v", left)
		}
	}
	// A log left behind by another database must not be mixed in.
	to := t.TempDir()
	r.must(os.WriteFile(filepath.Join(to, "tapal.db-wal"), []byte("old"), 0o600))
	if Restore(to, out, time.Now(), false) == nil {
		t.Error("restored next to an old log")
	}
}
