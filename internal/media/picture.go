package media

import (
	"bytes"
	"compress/zlib"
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
	"sync"

	"github.com/bhupendpatil/tapal/internal/post"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxPixels = 64e6 // keeps a small file from filling the memory; photos of 50 megapixel phones fit
	maxSide   = 4096 // of a converted picture; no platform shows more
)

// OnePicture keeps several posts at the same minute from opening large pictures all at once.
var OnePicture sync.Mutex

// readPicture reads the size and type of a picture without opening the picture itself.
func readPicture(path string) (image.Config, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return image.Config{}, "", errors.New("it could not be read")
	}
	defer f.Close()
	c, format, err := image.DecodeConfig(f)
	switch {
	case err != nil:
		return c, format, errors.New("it could not be read")
	case c.Width < 1 || c.Height < 1:
		return c, format, errors.New("it is empty")
	}
	most := maxPixels
	switch c.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		most /= 2 // needs twice the memory
	}
	if float64(c.Width)*float64(c.Height) > most {
		return c, format, fmt.Errorf("it has more than %d megapixels", int(most/1e6))
	}
	return c, format, nil
}

// OpenPicture decodes the whole picture, which finds one that is damaged.
func OpenPicture(path string) error {
	if _, _, err := readPicture(path); err != nil {
		return err
	}
	OnePicture.Lock()
	defer OnePicture.Unlock()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, _, err := image.Decode(f); err != nil {
		return errors.New("it is damaged, or of a kind that Tapal cannot read")
	}
	return nil
}

// shape is the width of a picture divided by its height, as people see it.
func shape(path string) (float64, error) {
	c, format, err := readPicture(path)
	if err != nil {
		return 0, err
	}
	ratio := float64(c.Width) / float64(c.Height)
	if format == "jpeg" {
		f, err := os.Open(path)
		if err != nil {
			return 0, err
		}
		defer f.Close()
		head, err := io.ReadAll(io.LimitReader(f, Mb))
		if err != nil {
			return 0, err
		}
		if orientation(head) >= 5 {
			ratio = 1 / ratio
		}
	}
	return ratio, nil
}

// Fits reports whether the platform takes this picture as it is.
func (l Limits) Fits(f post.File) (bool, error) {
	if !slices.Contains(l.image, f.Ext) || f.Ext != ".gif" && f.Size > l.ImageSize {
		return false, nil
	}
	if l.pixels == 0 {
		return true, nil
	}
	c, _, err := readPicture(f.Path)
	return err == nil && c.Width*c.Height < l.pixels, err
}

// ToJPEG converts a picture, and makes it smaller only if it has to.
func ToJPEG(path string, maxBytes int64) ([]byte, image.Point, error) {
	return toJPEG(path, maxBytes, maxSide)
}

// Small makes a copy for a card.
func Small(path string) ([]byte, error) {
	OnePicture.Lock()
	defer OnePicture.Unlock()
	data, _, err := toJPEG(path, 100<<10, 640)
	return data, err
}

func toJPEG(path string, maxBytes int64, side int) ([]byte, image.Point, error) {
	if _, _, err := readPicture(path); err != nil {
		return nil, image.Point{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, image.Point{}, err
	}
	pic, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, image.Point{}, err
	}
	turn, profile := 1, colourProfile(data, format)
	if format == "jpeg" {
		turn = orientation(data)
	}
	for ; ; side = side * 3 / 4 {
		flat := turned(shrink(pic, side), turn)
		for _, quality := range []int{95, 85, 75} {
			var b bytes.Buffer
			if err := jpeg.Encode(&b, flat, &jpeg.Options{Quality: quality}); err != nil {
				return nil, image.Point{}, err
			}
			if int64(b.Len()+len(profile)) <= maxBytes {
				return slices.Concat(b.Bytes()[:2], profile, b.Bytes()[2:]), flat.Bounds().Size(), nil
			}
		}
		if side < 100 {
			return nil, image.Point{}, errors.New("it could not be made small enough")
		}
		pic = flat // already turned
		turn = 1
	}
}

// shrink puts a picture on white, because JPEG has no see-through parts, with its longer side at
// most side. Halving step by step keeps small letters smooth.
func shrink(pic image.Image, side int) *image.RGBA {
	for {
		size := pic.Bounds().Size()
		long := max(size.X, size.Y)
		want := long
		if long > side {
			want = max(side, (long+1)/2)
		}
		flat := image.NewRGBA(image.Rect(0, 0, max(1, size.X*want/long), max(1, size.Y*want/long)))
		draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
		if want == long {
			draw.Draw(flat, flat.Bounds(), pic, pic.Bounds().Min, draw.Over)
		} else {
			xdraw.ApproxBiLinear.Scale(flat, flat.Bounds(), pic, pic.Bounds(), draw.Over, nil)
		}
		if want <= side {
			return flat
		}
		pic = flat
	}
}

// turned applies what orientation found.
func turned(m *image.RGBA, turn int) *image.RGBA {
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	var to func(x, y int) (int, int)
	out := image.Rect(0, 0, h, w)
	switch turn {
	case 3:
		out = image.Rect(0, 0, w, h)
		to = func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }
	case 6:
		to = func(x, y int) (int, int) { return h - 1 - y, x }
	case 8:
		to = func(x, y int) (int, int) { return y, w - 1 - x }
	default:
		return m
	}
	r := image.NewRGBA(out)
	for y := range h {
		for x := range w {
			tx, ty := to(x, y)
			r.SetRGBA(tx, ty, m.RGBAAt(x, y))
		}
	}
	return r
}

// jpegParts calls f for each part before the picture itself, until f returns false.
func jpegParts(b []byte, f func(marker byte, part []byte) bool) {
	for i := 2; i+4 <= len(b) && b[i] == 0xFF && b[i+1] != 0xDA; {
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) || !f(b[i+1], b[i+4:i+2+size]) {
			return
		}
		i += 2 + size
	}
}

// orientation reads how a camera says its photo should be turned: 1 for not at all, 3 for upside
// down, 6 for a quarter to the right, 8 for a quarter to the left.
func orientation(b []byte) int {
	turn := 1
	jpegParts(b, func(marker byte, part []byte) bool {
		if marker != 0xE1 || !bytes.HasPrefix(part, []byte("Exif\x00\x00")) || len(part) < 14 {
			return true
		}
		t := part[6:]
		var order binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			order = binary.LittleEndian
		}
		at := int64(order.Uint32(t[4:]))
		if at+2 > int64(len(t)) {
			return false
		}
		for n, e := int(order.Uint16(t[at:])), at+2; n > 0 && e+12 <= int64(len(t)); n, e = n-1, e+12 {
			if order.Uint16(t[e:]) == 0x0112 {
				turn = int(order.Uint16(t[e+8:]))
			}
		}
		return false
	})
	return turn
}

// colourProfile returns what a picture says about its colours, as parts of a JPEG. Without it,
// pictures from recent phones and Macs turn pale.
//
// shortcut: not read from WebP, which hardly ever has one. Read its ICCP part if that changes.
func colourProfile(b []byte, format string) []byte {
	var profile []byte
	switch format {
	case "jpeg":
		jpegParts(b, func(marker byte, part []byte) bool {
			if marker == 0xE2 && bytes.HasPrefix(part, []byte("ICC_PROFILE\x00")) && len(part) > 14 {
				profile = append(profile, part[14:]...)
			}
			return true
		})
	case "png":
		for i := 8; i+12 <= len(b); {
			size, name := int(binary.BigEndian.Uint32(b[i:])), string(b[i+4:i+8])
			if size > len(b)-i-12 || name == "IDAT" {
				break
			}
			if _, packed, ok := bytes.Cut(b[i+8:i+8+size], []byte{0}); name == "iCCP" && ok && len(packed) > 1 {
				if r, err := zlib.NewReader(bytes.NewReader(packed[1:])); err == nil {
					profile, _ = io.ReadAll(io.LimitReader(r, Mb))
				}
				break
			}
			i += 12 + size
		}
	}
	if len(profile) < 128 || len(profile) >= Mb || string(profile[16:20]) != "RGB " {
		return nil // missing, broken, or for another kind of picture than the one that is written
	}
	var out []byte
	parts := slices.Collect(slices.Chunk(profile, 65000))
	for i, p := range parts {
		out = append(out, 0xFF, 0xE2)
		out = binary.BigEndian.AppendUint16(out, uint16(len(p)+16))
		out = append(out, "ICC_PROFILE\x00"...)
		out = append(out, byte(i+1), byte(len(parts)))
		out = append(out, p...)
	}
	return out
}
