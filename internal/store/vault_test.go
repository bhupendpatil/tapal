package store_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestOwnKey(t *testing.T) {
	r, dir := testkit.DataDir(t)
	path := filepath.Join(dir, "secret.key")
	key, err := r.Store.OwnKey(path)
	r.Must(err)
	if _, err := store.NewVault(key); err != nil {
		t.Fatal(err)
	}
	if again, err := r.Store.OwnKey(path); err != nil || again != key {
		t.Errorf("the second start got another key: %v", err)
	}

	// A backup must not hold the key of the logins that are in it.
	r.Must(store.Backup(dir, filepath.Join(dir, "b.zip")))
	z, err := zip.OpenReader(filepath.Join(dir, "b.zip"))
	r.Must(err)
	defer z.Close()
	for _, f := range z.File {
		if strings.Contains(f.Name, "key") {
			t.Error("the backup has", f.Name)
		}
	}

	// With logins that it would not open, there is no new key.
	_, err = r.Store.DB.Exec(`UPDATE accounts SET token = x'01' WHERE id = 'fb'`)
	r.Must(err)
	if again, err := r.Store.OwnKey(path); err != nil || again != key {
		t.Errorf("a key that is there was not used: %v", err)
	}
	r.Must(os.Remove(path))
	if _, err := r.Store.OwnKey(path); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Error("made a new key beside locked logins:", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("and wrote it")
	}
}
