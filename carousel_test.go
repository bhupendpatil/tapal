package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testPicture(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	for y := range h / 2 { // the top left quarter is red
		for x := range w / 2 {
			m.Set(x, y, color.RGBA{220, 30, 30, 255})
		}
	}
	return m
}

func pngFile(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, testPicture(w, h))
	return b.Bytes()
}

// jpegFile has the note that a phone adds for a photo taken sideways.
func jpegFile(w, h, turn int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, testPicture(w, h), nil)
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(turn)) + "\x00\x00\x00\x00\x00\x00"
	return []byte("\xff\xd8\xff\xe1\x00" + string(rune(len(exif)+2)) + exif + b.String()[2:])
}

func writeFiles(t *testing.T, all ...[]byte) (paths []string) {
	t.Helper()
	dir := t.TempDir()
	for i, b := range all {
		paths = append(paths, filepath.Join(dir, strconv.Itoa(i)))
		if err := os.WriteFile(paths[i], b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestCarouselPDF(t *testing.T) {
	photo := jpegFile(400, 300, 6)
	var b bytes.Buffer
	if err := writeCarousel(&b, writeFiles(t, pngFile(400, 500), photo, pngFile(500, 400))); err != nil {
		t.Fatal(err)
	}
	pdf := b.String()
	if at := strings.Index(string(photo), "\xff\xdb"); !strings.Contains(pdf, string(photo[at:])) {
		t.Error("a JPEG should go in as it is")
	}
	if strings.Contains(pdf, "Exif") {
		t.Error("the PDF tells where the photo was taken")
	}
	if n := strings.Count(pdf, "/MediaBox [0 0 864.00 1080.00]"); n != 3 {
		t.Errorf("%d of 3 pages have the shape of the first photo", n)
	}
	// Turned to the right it is 300 by 400, so it fills the page's 1080 in height.
	if !strings.Contains(pdf, "0.00 -1080.00 810.00 0.00 27.00 1080.00 cm") {
		t.Error("the sideways photo is not turned")
	}
	// Every object has to be where the table at the end says it is.
	start, _ := strconv.Atoi(regexp.MustCompile(`startxref\n(\d+)`).FindStringSubmatch(pdf)[1])
	if !strings.HasPrefix(pdf[start:], "xref\n0 12\n") {
		t.Fatal("the table is not where it should be")
	}
	for i, m := range regexp.MustCompile(`(\d{10}) 00000 n`).FindAllStringSubmatch(pdf[start:], -1) {
		if at, _ := strconv.Atoi(m[1]); !strings.HasPrefix(pdf[at:], fmt.Sprintf("%d 0 obj", i+1)) {
			t.Errorf("object %d is not at %d", i+1, at)
		}
	}
	if err := writeCarousel(&b, writeFiles(t, pngFile(40, 40), pngFile(400, 400)[:200])); err == nil || !strings.Contains(err.Error(), "photo 2") {
		t.Error("a photo that is cut off:", err)
	}
}

func TestOrientation(t *testing.T) {
	for _, turn := range []int{1, 3, 6, 8} {
		if got := orientation(jpegFile(40, 30, turn)); got != turn {
			t.Errorf("got %d, want %d", got, turn)
		}
	}
	whole := jpegFile(40, 30, 6)
	for n := range 60 { // cut off anywhere, it must not crash
		orientation(whole[:n])
	}
}

func TestCarouselOnlyOnLinkedIn(t *testing.T) {
	files := []mediaFile{{kind: "image", ext: ".png"}, {kind: "image", ext: ".jpg"}}
	on := Options{Carousel: true}
	for name, c := range map[string]struct {
		platform string
		o        Options
		files    []mediaFile
		want     bool
	}{
		"profile": {"li", on, files, true}, "page": {"lp", on, files, true}, "instagram": {"ig", on, files, false},
		"off": {"li", Options{}, files, false}, "one photo": {"li", on, files[:1], false},
		"video": {"li", on, append(files[:2:2], mediaFile{kind: "video", ext: ".mp4"}), false},
		"gif":   {"li", on, append(files[:2:2], mediaFile{kind: "image", ext: ".gif"}), false},
	} {
		if got := isCarousel(c.platform, c.o, c.files); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	paths := writeFiles(t, pngFile(40, 40), []byte("not a picture"))
	files[0].path, files[1].path = paths[0], paths[1]
	if why := problem("li", &Post{Options: on}, "x", files); !strings.Contains(why, "title") {
		t.Error(why)
	}
	on.Title = "Soup"
	if why := problem("li", &Post{Options: on}, "x", files); !strings.Contains(why, "Picture 2") {
		t.Error(why)
	}
}

type carouselPub struct {
	fakePub
	seen map[string]string
	path string
}

func (p *carouselPub) Prepare(_ context.Context, j Job) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, f := range j.Files {
		b, _ := os.ReadFile(f)
		p.seen[j.Platform] += string(b)
	}
	if j.Platform == "li" {
		p.path = j.Files[0]
	}
	return nil
}

func TestCarouselReachesThePublisher(t *testing.T) {
	r := newRig(t)
	if err := addMockAccounts(r.store); err != nil {
		t.Fatal(err)
	}
	pub := &carouselPub{seen: map[string]string{}}
	r.s.pub, r.s.mediaDir = pub, t.TempDir()
	var ids []int64
	for i := range 2 {
		name := fmt.Sprintf("%d.png", i)
		if err := os.WriteFile(filepath.Join(r.s.mediaDir, name), pngFile(40, 50), 0o600); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := r.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1) RETURNING id`, name, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := r.store.SavePost(&Post{Date: r.clock.Add(time.Minute), Text: "x", Acc: []string{"li"}, Media: ids, Options: Options{Carousel: true, Title: "Soup"}}, false); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Tick(); err != nil {
		t.Fatal(err)
	}
	r.s.wg.Wait()
	if !strings.HasPrefix(pub.seen["li"], "%PDF-") || strings.Count(pub.seen["li"], "/Type /Page ") != 2 {
		t.Errorf("LinkedIn got %.20q", pub.seen["li"])
	}
	if _, err := os.Stat(pub.path); !os.IsNotExist(err) {
		t.Error("the PDF is still there:", err)
	}
}
