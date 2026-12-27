package web

import (
	"bytes"
	"compress/gzip"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

func TestNothingIsSentTwice(t *testing.T) {
	c, w := newClient(t)
	v, err := version()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/login", "/guide", "/style.css", "/js/base.js", "/app/manifest.json"} {
		tag := c.do("GET", path, "").Header().Get("ETag")
		if rec := c.do("GET", path, "", "If-None-Match", "W/"+tag); tag == "" || rec.Code != 304 || rec.Body.Len() != 0 {
			t.Errorf("%s again: %d, tag %q", path, rec.Code, tag)
		}
	}
	if got := c.do("GET", "/style.css?v="+v, "").Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Error("this version is asked for again:", got)
	}
	if got := c.do("GET", "/style.css?v=old", "").Header().Get("Cache-Control"); strings.Contains(got, "immutable") {
		t.Error("an old address keeps the new file:", got)
	}
	old := c.do("GET", "/guide", "").Header().Get("ETag")
	w.Guide = "# Another guide"
	c.h = w.Handler()
	c.want(c.do("GET", "/guide", "", "If-None-Match", old), 200, "Another guide")

	c.login("correct horse")
	first := c.do("GET", "/state", "")
	tag := first.Header().Get("ETag")
	if first.Header().Get("Cache-Control") != "no-store" {
		t.Error("posts stay in the browser after logging out")
	}
	c.want(c.do("GET", "/state", "", "If-None-Match", tag), 304, "")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "new", "")), 200, "")
	c.want(c.do("GET", "/state", "", "If-None-Match", tag), 200, `"new"`)
	c.cookie = nil
	c.want(c.do("GET", "/state", "", "If-None-Match", tag), 401, "")
}

func TestPackedText(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	for _, path := range []string{"/", "/login", "/guide", "/state", "/js/base.js", "/log.csv"} {
		plain, rec := c.do("GET", path, ""), c.do("GET", path, "", "Accept-Encoding", "gzip, br")
		if plain.Code != 200 { // sent on to another page
			continue
		}
		z, err := gzip.NewReader(rec.Body)
		if err != nil || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Content-Length") != "" {
			t.Errorf("%s: %v %v", path, err, rec.Header())
			continue
		}
		if got, err := io.ReadAll(z); err != nil || !bytes.Equal(got, plain.Body.Bytes()) {
			t.Errorf("%s changed on the way: %v", path, err)
		}
	}
	rec := c.do("POST", "/media?name=a.png", string(pictures.PngFile(40, 40)), "Accept-Encoding", "gzip")
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Error("an answer to a change:", rec.Code, rec.Header())
	}
	st := c.do("GET", "/state", "").Body.String()
	_, file, _ := strings.Cut(st, `"url":"`)
	file, _, _ = strings.Cut(file, `"`)
	if got := c.do("GET", file, "", "Accept-Encoding", "gzip"); got.Code != 200 || got.Header().Get("Content-Encoding") != "" {
		t.Error("a picture was packed:", got.Code, got.Header())
	}
	if got := c.do("GET", file, "", "Accept-Encoding", "gzip", "Range", "bytes=0-9"); got.Code != 206 || got.Body.Len() != 10 {
		t.Error("a part of a file:", got.Code, got.Body.Len())
	}
}

func TestSmallPictures(t *testing.T) {
	c, w := newClient(t)
	w.MediaDir = filepath.Join(t.TempDir(), "media")
	if err := os.Mkdir(w.MediaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	c.login("correct horse")
	c.want(c.do("POST", "/media?name=a.jpg", string(pictures.JpegFile(1600, 800, 1))), 200, "")
	c.want(c.do("POST", "/media?name=a.pdf", "%PDF-1.7"), 200, "")
	files, _ := os.ReadDir(w.MediaDir)
	var name string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jpg") {
			name = f.Name()
		} else {
			c.want(c.do("GET", "/small/"+f.Name(), ""), 404, "")
		}
	}
	for range 2 { // made, then kept
		rec := c.do("GET", "/small/"+name, "")
		size, _, err := image.DecodeConfig(rec.Body)
		if err != nil || rec.Code != 200 || size.Width != 640 || size.Height != 320 || rec.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatal(rec.Code, size, err)
		}
	}
	small := store.SmallCopy(w.MediaDir, name)
	if _, err := os.Stat(small); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("GET", "/small/..%2Ftapal.db", ""), 404, "")
	left := filepath.Join(filepath.Dir(small), "new123")
	old := time.Now().Add(-25 * time.Hour)
	if err := os.WriteFile(left, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.CleanMedia(w.Store, w.MediaDir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(small); err != nil {
		t.Error("deleted too early:", err)
	}
	for _, f := range []string{left, filepath.Join(w.MediaDir, name)} {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CleanMedia(w.Store, w.MediaDir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(filepath.Dir(small)); len(files) != 0 {
		t.Error("small copies stay behind:", files)
	}
	c.want(c.do("GET", "/small/"+name, ""), 404, "")
}
