package web

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

func TestMedia(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	png := string(pictures.PngFile(40, 40))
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
	if files, _ := os.ReadDir(w.MediaDir); len(files) != 3 {
		t.Fatalf("%d files on disk, want 3", len(files))
	}
}
