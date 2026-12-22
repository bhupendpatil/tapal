package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"slices"

	_ "golang.org/x/image/webp"
)

// LinkedIn has no photo carousel for normal posts. The ones people swipe through are PDFs, so
// Tapal makes that PDF from the photos.

const (
	maxPixels = 36e6 // LinkedIn's own limit for a picture; also keeps a small file from filling the memory
	pageSize  = 1080 // the longer side of a page
)

// isCarousel reports whether these files go to this platform as one PDF. static/app.js decides the same way.
func isCarousel(platform string, o Options, files []mediaFile) bool {
	return (platform == "li" || platform == "lp") && o.Carousel && len(files) > 1 &&
		!slices.ContainsFunc(files, func(f mediaFile) bool { return f.kind != "image" || f.ext == ".gif" })
}

// readPicture reads the size and type of a picture without opening the picture itself.
func readPicture(r io.Reader) (image.Config, string, error) {
	c, format, err := image.DecodeConfig(r)
	switch {
	case err != nil:
		return c, format, errors.New("it could not be read")
	case c.Width < 1 || c.Height < 1:
		return c, format, errors.New("it is empty")
	case float64(c.Width)*float64(c.Height) > maxPixels:
		return c, format, errors.New("it has more than 36 megapixels")
	}
	return c, format, nil
}

func carouselProblem(files []mediaFile) string {
	for i, f := range files {
		r, err := os.Open(f.path)
		if err == nil {
			_, _, err = readPicture(r)
			r.Close()
		}
		if err != nil {
			return fmt.Sprintf("Photo %d does not work in a carousel: %v.", i+1, err)
		}
	}
	return ""
}

// writeCarousel makes a PDF with one picture on each page. Every page has the shape of the first
// picture; one with another shape is centred on white.
//
// shortcut: colour profiles are dropped, so wide-gamut photos look a little paler. Convert them when pictures are resized.
func writeCarousel(out io.Writer, paths []string) error {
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
	if data, err = os.ReadFile(path); err != nil {
		return
	}
	c, format, err := readPicture(bytes.NewReader(data))
	if err != nil {
		return
	}
	width, height = c.Width, c.Height
	pic, _, err := image.Decode(bytes.NewReader(data)) // also finds a file that is cut off
	if err != nil {
		return
	}
	if format == "jpeg" {
		turn = orientation(data)
		switch c.ColorModel {
		case color.GrayModel:
			return data, width, height, "DeviceGray", turn, nil
		case color.YCbCrModel:
			return data, width, height, "DeviceRGB", turn, nil
		}
	}
	flat := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src) // JPEG has no see-through parts
	draw.Draw(flat, flat.Bounds(), pic, pic.Bounds().Min, draw.Over)
	var b bytes.Buffer
	err = jpeg.Encode(&b, flat, &jpeg.Options{Quality: 95})
	return b.Bytes(), width, height, "DeviceRGB", turn, err
}

// orientation reads how a camera says its photo should be turned: 1 for not at all, 3 for upside
// down, 6 for a quarter to the right, 8 for a quarter to the left.
func orientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xFF && b[i+1] != 0xDA; {
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			return 1
		}
		part := b[i+4 : i+2+size]
		i += 2 + size
		if b[i-size-1] != 0xE1 || !bytes.HasPrefix(part, []byte("Exif\x00\x00")) || len(part) < 14 {
			continue
		}
		t := part[6:]
		var order binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			order = binary.LittleEndian
		}
		at := int64(order.Uint32(t[4:]))
		if at+2 > int64(len(t)) {
			return 1
		}
		for n, e := int(order.Uint16(t[at:])), at+2; n > 0 && e+12 <= int64(len(t)); n, e = n-1, e+12 {
			if order.Uint16(t[e:]) == 0x0112 {
				return int(order.Uint16(t[e+8:]))
			}
		}
		return 1
	}
	return 1
}
