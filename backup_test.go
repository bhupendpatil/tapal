package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// inDir moves the rig's store into a data folder like the real one.
func dataDir(t *testing.T) (*rig, string) {
	r := newRig(t)
	dir := filepath.Dir(r.path)
	r.must(r.store.Close())
	r.must(os.Rename(r.path, filepath.Join(dir, "tapal.db")))
	r.path = filepath.Join(dir, "tapal.db")
	r.open()
	r.must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	return r, dir
}

func (r *rig) file(dir, name string) int64 {
	r.Helper()
	r.must(os.WriteFile(filepath.Join(dir, "media", name), []byte("data of "+name), 0o600))
	var id int64
	r.must(r.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1) RETURNING id`, name, name).Scan(&id))
	return id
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

func TestCleanMedia(t *testing.T) {
	r, dir := dataDir(t)
	media := filepath.Join(dir, "media")
	used, cover := r.file(dir, "used.png"), r.file(dir, "cover.png")
	r.file(dir, "unused.png")
	r.file(dir, "new.png")
	r.must(os.WriteFile(filepath.Join(media, "halfupload.png"), nil, 0o600))
	r.must(r.store.SavePost(&Post{Date: r.clock, Text: "x", Acc: []string{"fb"}, Media: []int64{used}, Options: Options{Cover: cover}}, true))
	old := time.Now().Add(-25 * time.Hour)
	for _, n := range []string{"used.png", "cover.png", "unused.png", "halfupload.png"} {
		r.must(os.Chtimes(filepath.Join(media, n), old, old))
	}
	r.must(CleanMedia(r.store, media, time.Now()))
	left, _ := os.ReadDir(media)
	if len(left) != 3 || left[0].Name() != "cover.png" || left[1].Name() != "new.png" || left[2].Name() != "used.png" {
		t.Fatal(left)
	}
}
