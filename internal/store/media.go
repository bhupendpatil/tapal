package store

import (
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Files looks up media by id, in the same order.
func (s *Store) Files(dir string, ids []int64) (files []post.File, err error) {
	for _, id := range ids {
		f := post.File{ID: id}
		var file string
		if err := s.DB.QueryRow(`SELECT kind, file, size FROM media WHERE id = ?`, id).Scan(&f.Kind, &file, &f.Size); err != nil {
			return nil, err
		}
		f.Ext, f.Path = filepath.Ext(file), filepath.Join(dir, file)
		files = append(files, f)
	}
	return files, nil
}

// keepFor is how long an upload waits for a post, and how long a file stays after its last post went out.
const keepFor = 24 * time.Hour

// busy finds the posts that still need their files: not out everywhere, or only just.
const busy = `SELECT p.id FROM posts p WHERE p.draft = 1 OR NOT EXISTS (SELECT 1 FROM targets t WHERE t.post_id = p.id)
	OR EXISTS (SELECT 1 FROM targets t WHERE t.post_id = p.id AND (t.status <> 'published' OR max(t.attempt_at, p.run_at) > ?))`

// SmallCopy is where the small copy of a picture is kept. Backups leave these out, as Tapal makes them again.
func SmallCopy(mediaDir, file string) string {
	return filepath.Join(filepath.Dir(mediaDir), "small", file+".jpg")
}

// CleanMedia deletes uploads that no post uses, and files whose posts all went out, a day later.
// Of those the row stays, so the calendar still knows what was there.
func CleanMedia(s *Store, mediaDir string, now time.Time) error {
	// Kept until now so that undoing a delete still finds its idea.
	if _, err := s.DB.Exec(`DELETE FROM ideas WHERE id NOT IN (SELECT idea_id FROM posts WHERE idea_id IS NOT NULL)`); err != nil {
		return err
	}
	files, err := os.ReadDir(mediaDir)
	if err != nil {
		return err
	}
	for _, f := range files {
		info, err := f.Info()
		if err != nil || now.Sub(info.ModTime()) < keepFor {
			continue
		}
		var n int
		err = s.tx(func(tx *sql.Tx) error {
			// What went out can differ from what the post has now, so both count.
			if _, err := tx.Exec(`DELETE FROM media WHERE file = ? AND id NOT IN (SELECT media_id FROM post_media
				UNION SELECT json_extract(sent, '$.options.cover') FROM targets WHERE sent <> '' AND json_extract(sent, '$.options.cover') IS NOT NULL
				UNION SELECT j.value FROM targets, json_each(targets.sent, '$.media') j WHERE targets.sent <> ''
				UNION SELECT j.value FROM targets, json_tree(targets.sent, '$.more') j WHERE targets.sent <> '' AND j.type = 'integer')`, f.Name()); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE media SET gone = 1 WHERE file = ? AND id NOT IN (SELECT media_id FROM post_media WHERE post_id IN (`+busy+`))`,
				f.Name(), now.Add(-keepFor).UnixMilli()); err != nil {
				return err
			}
			return tx.QueryRow(`SELECT count(*) FROM media WHERE file = ? AND gone = 0`, f.Name()).Scan(&n)
		})
		if err != nil {
			return err
		}
		if n == 0 {
			if err := os.Remove(filepath.Join(mediaDir, f.Name())); err != nil {
				log.Printf("cleaning up: %v", err)
			}
		}
	}
	return cleanSmall(mediaDir, now)
}

// cleanSmall deletes small copies of pictures that are gone, and half-made ones.
func cleanSmall(mediaDir string, now time.Time) error {
	dir := filepath.Dir(SmallCopy(mediaDir, ""))
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range files {
		name, whole := strings.CutSuffix(f.Name(), ".jpg")
		if _, err := os.Stat(filepath.Join(mediaDir, name)); whole && err == nil {
			continue
		}
		if info, err := f.Info(); err != nil || !whole && now.Sub(info.ModTime()) < time.Hour {
			continue // being made right now
		}
		if err := os.Remove(filepath.Join(dir, f.Name())); err != nil {
			log.Printf("cleaning up: %v", err)
		}
	}
	return nil
}
