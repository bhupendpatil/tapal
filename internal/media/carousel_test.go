package media

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

func TestCarouselPDF(t *testing.T) {
	photo := pictures.JpegFile(400, 300, 6)
	var b bytes.Buffer
	if err := WriteCarousel(&b, pictures.WriteFiles(t, pictures.PngFile(400, 500), photo, pictures.PngFile(500, 400))); err != nil {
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
	if err := WriteCarousel(&b, pictures.WriteFiles(t, pictures.PngFile(40, 40), pictures.PngFile(400, 400)[:200])); err == nil || !strings.Contains(err.Error(), "photo 2") {
		t.Error("a photo that is cut off:", err)
	}
}

func TestOrientation(t *testing.T) {
	for _, turn := range []int{1, 3, 6, 8} {
		if got := orientation(pictures.JpegFile(40, 30, turn)); got != turn {
			t.Errorf("got %d, want %d", got, turn)
		}
	}
	whole := pictures.JpegFile(40, 30, 6)
	for n := range 60 { // cut off anywhere, it must not crash
		orientation(whole[:n])
	}
}

func TestCarouselOnlyOnLinkedIn(t *testing.T) {
	files := []post.File{{Kind: "image", Ext: ".png"}, {Kind: "image", Ext: ".jpg"}}
	on := post.Options{Carousel: true}
	for name, c := range map[string]struct {
		platform string
		o        post.Options
		files    []post.File
		want     bool
	}{
		"profile": {"li", on, files, true}, "page": {"lp", on, files, true}, "instagram": {"ig", on, files, false},
		"off": {"li", post.Options{}, files, false}, "one photo": {"li", on, files[:1], false},
		"video": {"li", on, append(files[:2:2], post.File{Kind: "video", Ext: ".mp4"}), false},
		"gif":   {"li", on, append(files[:2:2], post.File{Kind: "image", Ext: ".gif"}), false},
	} {
		if got := IsCarousel(c.platform, c.o, c.files); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	paths := pictures.WriteFiles(t, pictures.PngFile(40, 40), []byte("not a picture"))
	files[0].Path, files[1].Path = paths[0], paths[1]
	if why := Problem("li", &post.Post{Options: on}, "x", files); !strings.Contains(why, "title") {
		t.Error(why)
	}
	on.Title = "Soup"
	if why := Problem("li", &post.Post{Options: on}, "x", files); !strings.Contains(why, "Picture 2") {
		t.Error(why)
	}
}

func TestPalettePictureInCarousel(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewPaletted(image.Rect(0, 0, 40, 50), color.Palette{color.White, color.Black}))
	if err := WriteCarousel(&bytes.Buffer{}, pictures.WriteFiles(t, b.Bytes(), pictures.PngFile(40, 50))); err != nil {
		t.Fatal(err)
	}
}
