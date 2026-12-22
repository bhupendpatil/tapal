package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func TestBackupSkipsStrayFiles(t *testing.T) {
	r, _ := dataDir(t)
	r.store.Close()
	dir := filepath.Join(t.TempDir(), "tapal [new]") // brackets mean something else in a search pattern
	r.must(os.CopyFS(dir, os.DirFS(filepath.Dir(r.path))))
	r.must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	for _, n := range []string{".DS_Store", "Thumbs.db", "abc.png"} {
		r.must(os.WriteFile(filepath.Join(dir, "media", n), []byte(n), 0o600))
	}
	out := filepath.Join(t.TempDir(), "b.zip")
	r.must(Backup(dir, out))
	// An older backup, which still has such files in it.
	old := filepath.Join(t.TempDir(), "old.zip")
	in, err := zip.OpenReader(out)
	r.must(err)
	f, err := os.Create(old)
	r.must(err)
	z := zip.NewWriter(f)
	for _, e := range in.File {
		r.must(z.Copy(e))
	}
	_, err = z.Create("media/.DS_Store")
	r.must(err)
	r.must(z.Close())
	r.must(f.Close())
	in.Close()
	for _, from := range []string{out, old} {
		to := filepath.Join(t.TempDir(), "data")
		r.must(Restore(to, from, time.Now(), false))
		if left, _ := os.ReadDir(filepath.Join(to, "media")); len(left) != 1 || left[0].Name() != "abc.png" {
			t.Errorf("%v", left)
		}
	}
	// A log left behind by another database must not be mixed in.
	to := t.TempDir()
	r.must(os.WriteFile(filepath.Join(to, "tapal.db-wal"), []byte("old"), 0o600))
	if Restore(to, out, time.Now(), false) == nil {
		t.Error("restored next to an old log")
	}
}

func TestStaleWindowCannotSave(t *testing.T) {
	r := newRig(t)
	p := r.add(time.Hour, true, "fb", "x")
	posts, err := r.store.Posts()
	r.must(err)
	first, second := *posts[0], *posts[0] // two windows
	first.Text = "final"
	r.must(r.store.SavePost(&first, false))
	second.Text = "old"
	if err := r.store.SavePost(&second, true); err != errEdited {
		t.Fatal(err)
	}
	if got := r.want(p.ID, scheduled, 0); got.Text != "final" {
		t.Fatal(got.Text)
	}
	// Splitting counts as an edit too, or the old window would add X again and it would get two posts.
	posts, err = r.store.Posts()
	r.must(err)
	before := *posts[0]
	_, err = r.store.SplitPost(p.ID, "x")
	r.must(err)
	if err := r.store.SavePost(&before, false); err != errEdited {
		t.Fatal(err)
	}
	r.clock = r.clock.Add(time.Hour)
	r.tick()
	if len(r.pub.sent) != 2 {
		t.Fatal(len(r.pub.sent), "sent, want one on each")
	}
}

func TestPalettePictureInCarousel(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewPaletted(image.Rect(0, 0, 40, 50), color.Palette{color.White, color.Black}))
	if err := writeCarousel(&bytes.Buffer{}, writeFiles(t, b.Bytes(), pngFile(40, 50))); err != nil {
		t.Fatal(err)
	}
}

func TestInstagramShapes(t *testing.T) {
	for _, c := range []struct {
		data []byte
		kind string
		want string
	}{
		{pngFile(1080, 1350), "", ""}, {pngFile(1080, 1080), "", ""}, {pngFile(1200, 628), "", ""},
		{pngFile(1080, 1440), "", "too tall"}, {pngFile(3000, 1000), "", "too wide"}, {pngFile(1080, 1920), "story", ""},
		{jpegFile(1000, 800, 1), "", ""}, {jpegFile(1600, 900, 6), "", "too tall"}, // sideways
	} {
		ext := ".png"
		if c.data[0] == 0xFF {
			ext = ".jpg"
		}
		f := []mediaFile{{kind: "image", ext: ext, path: writeFiles(t, c.data)[0]}}
		got := problem("ig", &Post{Options: Options{Kind: c.kind}}, "x", f)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("got %q, want %q", got, c.want)
		}
		if got := problem("fb", &Post{}, "x", f); got != "" {
			t.Error("Facebook:", got)
		}
	}
}

func TestImportReadsTheRightTime(t *testing.T) {
	for _, c := range []struct{ folder, post, caption, want string }{
		{"2027-01-15-a", "", "When: 7:30 PM\n\n> Hi", "2027-01-15 19:30"},
		{"2027-01-15-a", "", "When: 12:05 a.m.\n\n> Hi", "2027-01-15 00:05"},
		{"2027-01-15-a", "", "When: 19:30\n\n> Hi", "2027-01-15 19:30"},
		{"2027-01-02-a", "", "When: 30 Dec 19:30\n\n> Hi", "2026-12-30 19:30"},
		{"2026-12-30-a", "", "When: 2 Jan, 09:15\n\n> Hi", "2027-01-02 09:15"},
		{"2027-01-15-a", "# A\n\n| 10:30 | X | |\n", "> Pottery night\n> When: Sat 23 Jan, 18:00", "2027-01-15 10:30"},
		{"2027-01-15-a", "# A\n\n| 6:15 pm | X | |\n", "> Hi", "2027-01-15 18:15"},
	} {
		idea, err := ReadIdea(fstest.MapFS{c.folder + "/post.md": {Data: []byte(c.post)}, c.folder + "/x/caption.md": {Data: []byte(c.caption)}}, c.folder, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if got := idea.Posts[0]; !got.HasTime || got.At.Format("2006-01-02 15:04") != c.want {
			t.Errorf("%q: got %v %v, want %s", c.caption, got.At, got.HasTime, c.want)
		}
	}
	idea, _ := ReadIdea(fstest.MapFS{"2027-01-15-a/threads/caption.md": {Data: []byte("> Hot topic: why clay cracks")}}, "2027-01-15-a", time.UTC)
	if got := idea.Posts[0].Topic; got != "" {
		t.Error("topic:", got)
	}
}

func TestManyPasswordsAtOnce(t *testing.T) {
	c, w := newClient(t)
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() { w.tryPassword("wrong") })
	}
	wg.Wait()
	if w.wrong != maxLogins {
		t.Error(w.wrong, "were compared")
	}
	c.login("correct horse")
	if c.cookie != nil {
		t.Error("logged in during the wait")
	}
}
