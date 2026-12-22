package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

var mediaTypes = map[string]string{
	".jpg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".pdf": "application/pdf",
}

// sniff goes by the file's content, never its name.
func sniff(head []byte) (ext, kind string) {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		switch brand := string(head[8:12]); {
		case brand == "qt  ":
			return ".mov", "video"
		case strings.HasPrefix(brand, "iso"), strings.HasPrefix(brand, "mp4"), strings.HasPrefix(brand, "avc"), strings.HasPrefix(brand, "M4V"), brand == "MSNV", brand == "dash":
			return ".mp4", "video"
		}
		return "", "" // HEIC, AVIF and others
	}
	found := http.DetectContentType(head)
	for ext, t := range mediaTypes {
		if t == found {
			kind, _, _ := strings.Cut(t, "/")
			if ext == ".pdf" {
				kind = "pdf"
			}
			return ext, kind
		}
	}
	return "", ""
}

func (w *Web) upload(rw http.ResponseWriter, r *http.Request) error {
	name := filepath.Base(r.URL.Query().Get("name"))
	if !utf8.ValidString(name) || len(name) > 255 {
		name = "file"
	}
	body := http.MaxBytesReader(rw, r.Body, maxUpload)
	head := make([]byte, 512)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return userError{"That file is empty or could not be read."}
	}
	ext, kind := sniff(head[:n])
	if kind == "" {
		return userError{name + " cannot be used. Tapal takes JPEG, PNG, GIF, WebP, MP4, MOV, WebM and PDF files."}
	}

	file := strings.ToLower(rand.Text()) + ext
	path := filepath.Join(w.mediaDir, file)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	size, err := io.Copy(f, io.MultiReader(bytes.NewReader(head[:n]), body))
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil && kind == "image" {
		if why := openPicture(path); why != nil {
			err = userError{fmt.Sprintf("%s cannot be used: %v.", name, why)}
		}
	}
	var id int64
	if err == nil {
		err = w.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, ?, ?) RETURNING id`, file, name, kind, size).Scan(&id)
	}
	if err != nil {
		os.Remove(path)
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return userError{name + " is too big. The limit is 1 GB."}
		}
		return err
	}
	return writeJSON(rw, Media{id, name, kind, "/media/" + file})
}

func (w *Web) serveMedia(rw http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	var n int
	if err := w.store.db.QueryRow(`SELECT count(*) FROM media WHERE file = ?`, file).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		http.NotFound(rw, r)
		return nil
	}
	rw.Header().Set("Content-Type", mediaTypes[filepath.Ext(file)])
	rw.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	rw.Header().Set("Content-Security-Policy", "frame-ancestors 'self'") // lets the preview show PDFs
	http.ServeFile(rw, r, filepath.Join(w.mediaDir, file))
	return nil
}

type mediaFile struct {
	id        int64
	kind, ext string
	size      int64
	path      string
}

// files looks up media by id, in the same order.
func (s *Store) files(dir string, ids []int64) (files []mediaFile, err error) {
	for _, id := range ids {
		f := mediaFile{id: id}
		var file string
		if err := s.db.QueryRow(`SELECT kind, file, size FROM media WHERE id = ?`, id).Scan(&f.kind, &file, &f.size); err != nil {
			return nil, err
		}
		f.ext, f.path = filepath.Ext(file), filepath.Join(dir, file)
		files = append(files, f)
	}
	return files, nil
}

const unusedFor = 24 * time.Hour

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
