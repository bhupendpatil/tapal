// Package pictures makes pictures for tests.
package pictures

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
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

func PngFile(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, testPicture(w, h))
	return b.Bytes()
}

// JpegFile has the note that a phone adds for a photo taken sideways.
func JpegFile(w, h, turn int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, testPicture(w, h), nil)
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(turn)) + "\x00\x00\x00\x00\x00\x00"
	return []byte("\xff\xd8\xff\xe1\x00" + string(rune(len(exif)+2)) + exif + b.String()[2:])
}

func WriteFiles(t *testing.T, all ...[]byte) (paths []string) {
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
