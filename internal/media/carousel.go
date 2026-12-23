package media

import (
	"bufio"
	"bytes"
	"fmt"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"slices"

	"github.com/bhupendpatil/tapal/internal/post"
)

// LinkedIn has no photo carousel for normal posts. The ones people swipe through are PDFs, so
// Tapal makes that PDF from the photos.

const pageSize = 1080 // the longer side of a page

// IsCarousel reports whether these files go to this platform as one PDF. internal/web/static/js/previews.js decides the same way.
func IsCarousel(platform string, o post.Options, files []post.File) bool {
	return (platform == "li" || platform == "lp") && o.Carousel && len(files) > 1 &&
		!slices.ContainsFunc(files, func(f post.File) bool { return f.Kind != "image" || f.Ext == ".gif" })
}

// WriteCarousel makes a PDF with one picture on each page. Every page has the shape of the first
// picture; one with another shape is centred on white.
//
// shortcut: colour profiles are dropped, so wide-gamut photos look a little paler. Put them in the PDF if anyone notices.
func WriteCarousel(out io.Writer, paths []string) error {
	w := &countingWriter{w: bufio.NewWriter(out)}
	var at []int64
	object := func(format string, args ...any) {
		at = append(at, w.n)
		fmt.Fprintf(w, "%d 0 obj\n"+format+"\nendobj\n", append([]any{len(at)}, args...)...)
	}
	fmt.Fprint(w, "%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	object("<< /Type /Catalog /Pages 2 0 R >>")
	var kids bytes.Buffer
	for i := range paths {
		fmt.Fprintf(&kids, "%d 0 R ", 3+3*i)
	}
	object("<< /Type /Pages /Count %d /Kids [%s] >>", len(paths), kids.String())
	var pageW, pageH float64
	for i, path := range paths {
		data, width, height, space, turn, err := jpegFor(path)
		if err != nil {
			return fmt.Errorf("photo %d: %w", i+1, err)
		}
		dw, dh := float64(width), float64(height)
		if turn == 6 || turn == 8 {
			dw, dh = dh, dw
		}
		if i == 0 {
			scale := pageSize / max(dw, dh)
			pageW, pageH = dw*scale, dh*scale
		}
		scale := min(pageW/dw, pageH/dh)
		dw, dh = dw*scale, dh*scale
		x, y := (pageW-dw)/2, (pageH-dh)/2
		place := [6]float64{dw, 0, 0, dh, x, y}
		switch turn { // phones save photos sideways, with a note on how to turn them
		case 3:
			place = [6]float64{-dw, 0, 0, -dh, x + dw, y + dh}
		case 6:
			place = [6]float64{0, -dh, dw, 0, x, y + dh}
		case 8:
			place = [6]float64{0, dh, -dw, 0, x + dw, y}
		}
		draw := fmt.Sprintf("%.2f %.2f %.2f %.2f %.2f %.2f cm /P Do", place[0], place[1], place[2], place[3], place[4], place[5])
		n := len(at) + 1
		object("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /XObject << /P %d 0 R >> >> >>", pageW, pageH, n+1, n+2)
		object("<< /Length %d >>\nstream\n%s\nendstream", len(draw), draw)
		object("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream",
			width, height, space, len(data), data)
	}
	start := w.n
	fmt.Fprintf(w, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, n := range at {
		fmt.Fprintf(w, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(w, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, start)
	return w.w.Flush() // also returns the first error of any write above
}

type countingWriter struct {
	w *bufio.Writer
	n int64
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	return n, err
}

// jpegFor returns the picture as a JPEG. One that already is a JPEG is used as it is, so it loses nothing.
func jpegFor(path string) (data []byte, width, height int, space string, turn int, err error) {
	c, format, err := readPicture(path)
	if err != nil {
		return nil, 0, 0, "", 0, err
	}
	if format == "jpeg" && (c.ColorModel == color.GrayModel || c.ColorModel == color.YCbCrModel) {
		space = "DeviceRGB"
		if c.ColorModel == color.GrayModel {
			space = "DeviceGray"
		}
		if data, err = os.ReadFile(path); err == nil {
			_, err = jpeg.Decode(bytes.NewReader(data)) // finds a file that is cut off
		}
		return withoutExif(data), c.Width, c.Height, space, orientation(data), err
	}
	data, size, err := ToJPEG(path, MaxPDF)
	return data, size.X, size.Y, "DeviceRGB", 1, err
}

// withoutExif leaves out what a camera notes about a photo, such as where it was taken, because
// people may download the PDF. The picture itself stays the same.
func withoutExif(b []byte) []byte {
	if len(b) < 2 {
		return b
	}
	out, at := bytes.Clone(b[:2]), 2
	jpegParts(b, func(marker byte, part []byte) bool {
		next := at + 4 + len(part)
		if marker != 0xE1 {
			out = append(out, b[at:next]...)
		}
		at = next
		return true
	})
	return append(out, b[at:]...)
}
