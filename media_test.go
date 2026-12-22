package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMedia(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	png := string(pngFile(40, 40))
	rec := c.do("POST", "/media?name=..%2F..%2Fcat.png", png)
	c.want(rec, 200, `"name":"cat.png","kind":"image"`)
	var m Media
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	got := c.do("GET", m.URL, "")
	if got.Body.String() != png || got.Header().Get("Content-Type") != "image/png" {
		t.Fatal("the file came back changed")
	}
	c.want(c.do("POST", "/media?name=a.mov", "\x00\x00\x00\x14ftypqt  \x00\x00"), 200, `"video"`)
	c.want(c.do("POST", "/media?name=a.pdf", "%PDF-1.7"), 200, `"pdf"`)
	c.want(c.do("POST", "/media?name=fake.png", "<html><script>"), 400, "cannot be used")
	c.want(c.do("POST", "/media?name=a.svg", "<svg xmlns='http://www.w3.org/2000/svg'>"), 400, "cannot be used")
	c.want(c.do("POST", "/media?name=half.png", png[:len(png)/2]), 400, "half.png cannot be used")
	c.want(c.do("POST", "/media?name=empty.png", ""), 400, "empty")
	c.want(c.do("GET", "/media/nope.png", ""), 404, "")
	if files, _ := os.ReadDir(w.mediaDir); len(files) != 3 {
		t.Fatalf("%d files on disk, want 3", len(files))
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
