package store

import (
	"log"
	"os"
	"path/filepath"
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

const unusedFor = 24 * time.Hour

// CleanMedia deletes uploads that are over a day old and not used by any post.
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
		if err != nil || now.Sub(info.ModTime()) < unusedFor {
			continue
		}
		if _, err := s.DB.Exec(`DELETE FROM media WHERE file = ? AND id NOT IN (SELECT media_id FROM post_media
			UNION SELECT json_extract(sent, '$.options.cover') FROM targets WHERE sent <> '' AND json_extract(sent, '$.options.cover') IS NOT NULL
			UNION SELECT j.value FROM targets, json_each(targets.sent, '$.media') j WHERE targets.sent <> ''
			UNION SELECT j.value FROM targets, json_tree(targets.sent, '$.more') j WHERE targets.sent <> '' AND j.type = 'integer')`, f.Name()); err != nil {
			return err
		}
		var n int
		if err := s.DB.QueryRow(`SELECT count(*) FROM media WHERE file = ?`, f.Name()).Scan(&n); err != nil {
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
