package web

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/media"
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
	path := filepath.Join(w.MediaDir, file)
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
		if why := media.OpenPicture(path); why != nil {
			err = userError{fmt.Sprintf("%s cannot be used: %v.", name, why)}
		}
	}
	var id int64
	if err == nil {
		err = w.Store.DB.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, ?, ?) RETURNING id`, file, name, kind, size).Scan(&id)
	}
	if err != nil {
		os.Remove(path)
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return userError{name + " is too big. The limit is 1 GB."}
		}
		return err
	}
	return writeJSON(rw, Media{ID: id, Name: name, Kind: kind, URL: "/media/" + file})
}

func (w *Web) serveMedia(rw http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	var n int
	if err := w.Store.DB.QueryRow(`SELECT count(*) FROM media WHERE file = ? AND gone = 0`, file).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		http.NotFound(rw, r)
		return nil
	}
	rw.Header().Set("Content-Type", mediaTypes[filepath.Ext(file)])
	rw.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	rw.Header().Set("Content-Security-Policy", "frame-ancestors 'self'") // lets the preview show PDFs
	http.ServeFile(rw, r, filepath.Join(w.MediaDir, file))
	return nil
}
