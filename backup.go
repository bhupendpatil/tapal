package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"time"
)

const unusedFor = 24 * time.Hour

var mediaName = regexp.MustCompile(`^[a-z0-9]+\.[a-z0-9]+$`)

// Backup writes the database and media into one new zip file. Tapal can keep running.
func Backup(dir, out string) (err error) {
	db := filepath.Join(dir, "tapal.db")
	if _, err := os.Stat(db); err != nil {
		return fmt.Errorf("there is nothing to back up: %w", err)
	}
	live, err := openDB(db) // not OpenStore: a backup must not upgrade the data it is copying
	if err != nil {
		return err
	}
	defer live.Close()

	tmp, err := os.MkdirTemp(dir, "backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, "tapal.db")
	if _, err := live.Exec(`VACUUM INTO ?`, snap); err != nil {
		return err
	}

	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, f.Close()); err != nil {
			os.Remove(out) // never leave half a backup that looks whole
		}
	}()
	z := zip.NewWriter(f)
	files, err := os.ReadDir(filepath.Join(dir, "media"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := addFile(z, "tapal.db", snap, zip.Deflate); err != nil {
		return err
	}
	for _, m := range files {
		if !mediaName.MatchString(m.Name()) {
			continue // not Tapal's, such as .DS_Store
		}
		// A file can be cleaned up while the backup runs. Then no post uses it.
		if err := addFile(z, "media/"+m.Name(), filepath.Join(dir, "media", m.Name()), zip.Store); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Sync()
}

func addFile(z *zip.Writer, name, from string, method uint16) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// Restore fills an empty data folder from a backup. The database is put in place last,
// so an interrupted restore can simply be run again.
//
// Posts still to come are held as drafts: one that was moved earlier after the backup was made
// has already gone out. keepSchedule is for when nothing has been posted since the backup.
func Restore(dir, from string, now time.Time, keepSchedule bool) error {
	db := filepath.Join(dir, "tapal.db")
	for _, end := range []string{"", "-wal", "-shm"} { // a left over log would be mixed into the restored data
		if _, err := os.Stat(db + end); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s already has posts in it: stop Tapal and move that folder away first", dir)
		}
	}
	z, err := zip.OpenReader(from)
	if err != nil {
		return err
	}
	defer z.Close()
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o700); err != nil {
		return err
	}
	part, found := db+".restoring", false
	os.Remove(part + "-wal") // from a restore that was cut off
	os.Remove(part + "-shm")
	for _, f := range z.File {
		to := part
		if f.Name != "tapal.db" {
			folder, name := path.Split(f.Name)
			if folder != "media/" {
				return fmt.Errorf("%s is not a Tapal backup: it contains %q", from, f.Name)
			}
			if !mediaName.MatchString(name) {
				continue // older backups can hold files such as .DS_Store
			}
			to = filepath.Join(dir, "media", name)
		} else {
			found = true
		}
		if err := extract(f, to); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("%s is not a Tapal backup: it has no database", from)
	}

	store, err := OpenStore(part)
	if err != nil {
		return err
	}
	// Posts due since the backup was made may already have gone out, so none are sent without asking.
	_, err = store.db.Exec(`UPDATE targets SET status = ?, error = ? WHERE status IN (?, ?) AND post_id IN (SELECT id FROM posts WHERE draft = 0 AND run_at <= ?)`,
		unknown, "This was due before the backup was restored, so it may already have gone out.", scheduled, publishing, now.UnixMilli())
	if err == nil && !keepSchedule {
		_, err = store.db.Exec(`UPDATE posts SET draft = 1 WHERE id IN (SELECT post_id FROM targets WHERE status = ?)`, scheduled)
	}
	if err == nil {
		_, err = store.db.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE comment_status IN (?, ?)`,
			unknown, "This was waiting when the backup was made, so it may already be there.", scheduled, publishing)
	}
	if err == nil {
		// What was made ready may have been posted since, and a check could answer for a later attempt.
		_, err = store.db.Exec(`UPDATE targets SET prep = '', prep_state = '', check_at = 0`)
	}
	if err == nil {
		_, err = store.db.Exec(`DELETE FROM sessions`)
	}
	if err == nil {
		_, err = store.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	if err = errors.Join(err, store.Close()); err != nil {
		return err
	}
	return os.Rename(part, db)
}

func extract(f *zip.File, to string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r) // also checks the zip's checksum
	if err == nil {
		err = w.Sync()
	}
	return errors.Join(err, w.Close())
}

// CleanMedia deletes uploads that are over a day old and not used by any post.
func CleanMedia(s *Store, mediaDir string, now time.Time) error {
	// Kept until now so that undoing a delete still finds its idea.
	if _, err := s.db.Exec(`DELETE FROM ideas WHERE id NOT IN (SELECT idea_id FROM posts WHERE idea_id IS NOT NULL)`); err != nil {
		return err
	}
	files, err := os.ReadDir(mediaDir)
	if err != nil {
		return err
	}
	for _, f := range files {
		info, err := f.Info()
		if err != nil || now.Sub(info.ModTime()) < unusedFor {
			continue
		}
		if _, err := s.db.Exec(`DELETE FROM media WHERE file = ? AND id NOT IN (SELECT media_id FROM post_media
			UNION SELECT json_extract(sent, '$.options.cover') FROM targets WHERE sent <> '' AND json_extract(sent, '$.options.cover') IS NOT NULL
			UNION SELECT j.value FROM targets, json_each(targets.sent, '$.media') j WHERE targets.sent <> '')`, f.Name()); err != nil {
			return err
		}
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM media WHERE file = ?`, f.Name()).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if err := os.Remove(filepath.Join(mediaDir, f.Name())); err != nil {
				log.Printf("cleaning up: %v", err)
			}
		}
	}
	return nil
}
