package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/store"
)

// What keeps Tapal light on a phone with a slow connection: packed text, small pictures, and nothing sent twice.

// version changes with every change to the pages.
var version = sync.OnceValues(func() (string, error) {
	sum := sha256.New()
	err := fs.WalkDir(embedded, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := embedded.ReadFile(path)
		sum.Write(data)
		return err
	})
	return fmt.Sprintf("%x", sum.Sum(nil)[:6]), err
})

// known gives files of Tapal itself a tag, so a browser that has them gets a short "not changed" instead.
// With the version in the address, it need not even ask.
func known(tag string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("ETag", `"`+tag+`"`)
		if r.URL.RawQuery == "v="+tag {
			rw.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		next.ServeHTTP(rw, r)
	})
}

// serveState answers an open page, which asks every few seconds. Mostly nothing has changed.
func (w *Web) serveState(rw http.ResponseWriter, r *http.Request) error {
	st, err := w.state()
	if err != nil {
		return err
	}
	data, err := json.Marshal(map[string]any{"id": 0, "state": st})
	if err != nil {
		return err
	}
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
	rw.Header().Set("ETag", tag)
	if strings.Contains(r.Header.Get("If-None-Match"), tag) { // a server in between may have put W/ before it
		rw.WriteHeader(http.StatusNotModified)
		return nil
	}
	rw.Header().Set("Content-Type", "application/json")
	_, err = rw.Write(data)
	return ignoreClosed(err)
}

// serveSmall sends a small copy of a picture, for cards. It is made the first time someone looks.
func (w *Web) serveSmall(rw http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	var n int
	if err := w.Store.DB.QueryRow(`SELECT count(*) FROM media WHERE file = ? AND gone = 0 AND kind = 'image'`, file).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		http.NotFound(rw, r)
		return nil
	}
	small := store.SmallCopy(w.MediaDir, file)
	data, err := os.ReadFile(small)
	if errors.Is(err, fs.ErrNotExist) {
		if data, err = media.Small(filepath.Join(w.MediaDir, file)); err == nil {
			if err := writeWhole(small, data); err != nil {
				log.Printf("web: keeping a small picture: %v", err) // it is made again next time
			}
		}
	}
	if err != nil {
		return w.serveMedia(rw, r) // the picture itself still shows
	}
	rw.Header().Set("Content-Type", "image/jpeg")
	rw.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, err = rw.Write(data)
	return ignoreClosed(err)
}

// writeWhole never leaves half a file behind.
func writeWhole(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "new")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

var packers = sync.Pool{New: func() any { z, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed); return z }}

// packed sends text gzipped. Pictures and videos are small already.
func packed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
			next.ServeHTTP(rw, r)
			return
		}
		p := &packer{ResponseWriter: rw}
		defer func() {
			if p.z != nil {
				p.z.Close()
				p.z.Reset(nil)
				packers.Put(p.z)
			}
		}()
		next.ServeHTTP(p, r)
	})
}

type packer struct {
	http.ResponseWriter
	z    *gzip.Writer
	sent bool
}

func (p *packer) Unwrap() http.ResponseWriter { return p.ResponseWriter }

func (p *packer) WriteHeader(code int) {
	if !p.sent {
		p.sent = true
		h := p.Header()
		kind, _, _ := strings.Cut(h.Get("Content-Type"), ";")
		if code == http.StatusOK && (strings.HasPrefix(kind, "text/") || kind == "application/json" || kind == "image/svg+xml") {
			h.Del("Content-Length")
			h.Del("Accept-Ranges")
			h.Set("Content-Encoding", "gzip")
			h.Add("Vary", "Accept-Encoding")
			p.z = packers.Get().(*gzip.Writer)
			p.z.Reset(p.ResponseWriter)
		}
	}
	p.ResponseWriter.WriteHeader(code)
}

func (p *packer) Write(b []byte) (int, error) {
	if !p.sent {
		if p.Header().Get("Content-Type") == "" {
			p.Header().Set("Content-Type", http.DetectContentType(b))
		}
		p.WriteHeader(http.StatusOK)
	}
	if p.z != nil {
		return p.z.Write(b)
	}
	return p.ResponseWriter.Write(b)
}

// homePage gives scripts and styles an address of their own in every version of Tapal, so a browser never uses the ones it kept from an old version.
var homePage = sync.OnceValues(func() ([]byte, error) {
	page, err := embedded.ReadFile("static/index.html")
	if err != nil {
		return nil, err
	}
	v, err := version()
	page = bytes.ReplaceAll(page, []byte(`.js"`), []byte(`.js?v=`+v+`"`))
	return bytes.ReplaceAll(page, []byte(`.css"`), []byte(`.css?v=`+v+`"`)), err
})
