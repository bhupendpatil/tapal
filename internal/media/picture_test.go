package media

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

func isRed(m image.Image, x, y int) bool {
	r, g, _, _ := m.At(x, y).RGBA()
	return r > 0xB000 && g < 0x6000
}

func TestToJPEG(t *testing.T) {
	// The top left quarter is red. Turned, it has to end up in another corner.
	for turn, corner := range map[int]image.Point{1: {50, 40}, 3: {350, 260}, 6: {260, 50}, 8: {40, 350}} {
		data, size, err := ToJPEG(pictures.WriteFiles(t, pictures.JpegFile(400, 300, turn))[0], Mb)
		if err != nil {
			t.Fatal(err)
		}
		m, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil || m.Bounds().Size() != size || (turn > 4) != (size.Y > size.X) {
			t.Fatal(turn, size, err)
		}
		if !isRed(m, corner.X, corner.Y) || orientation(data) != 1 {
			t.Errorf("turn %d: the corner is not at %v", turn, corner)
		}
	}
	// See-through becomes white, not black.
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 20, 20)))
	data, _, err := ToJPEG(pictures.WriteFiles(t, b.Bytes())[0], Mb)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := jpeg.Decode(bytes.NewReader(data))
	if r, _, _, _ := m.At(5, 5).RGBA(); r < 0xF000 {
		t.Error("see-through is not white")
	}
	// Noise is the hardest to make small.
	noise := image.NewRGBA(image.Rect(0, 0, 900, 700))
	for i := range noise.Pix {
		noise.Pix[i] = byte(rand.Uint32())
	}
	b.Reset()
	png.Encode(&b, noise)
	data, size, err := ToJPEG(pictures.WriteFiles(t, b.Bytes())[0], 100_000)
	if err != nil || len(data) > 100_000 || size.X < 100 || size.X*7/9-size.Y > 2 || size.Y-size.X*7/9 > 2 {
		t.Error(len(data), size, err)
	}
	// Large ones are made smaller.
	if _, size, err := ToJPEG(pictures.WriteFiles(t, pictures.PngFile(5000, 1000))[0], 8*Mb); err != nil || size.X != maxSide {
		t.Error(size, err)
	}
	for name, bad := range map[string][]byte{"cut off": pictures.PngFile(400, 400)[:300], "not a picture": []byte("hello")} {
		if _, _, err := ToJPEG(pictures.WriteFiles(t, bad)[0], Mb); err == nil {
			t.Error(name, "was accepted")
		}
	}
}

func TestColourProfileIsKept(t *testing.T) {
	profile := make([]byte, 70000) // longer than one part of a JPEG can be
	for i := range profile {
		profile[i] = byte(i * 7)
	}
	copy(profile[16:], "RGB ")
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(profile)
	w.Close()
	body := "iCCP" + "P3\x00\x00" + z.String()
	chunk := be32(len(body)-4) + body + be32(int(crc32.ChecksumIEEE([]byte(body))))
	plain := string(pictures.PngFile(40, 40))
	with := []byte(plain[:33] + chunk + plain[33:]) // after the header
	first, _, err := ToJPEG(pictures.WriteFiles(t, with)[0], Mb)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := ToJPEG(pictures.WriteFiles(t, first)[0], Mb) // and from JPEG to JPEG
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{first, again} {
		var got []byte
		jpegParts(data, func(marker byte, part []byte) bool {
			if marker == 0xE2 {
				got = append(got, part[14:]...)
			}
			return true
		})
		if !bytes.Equal(got, profile) {
			t.Errorf("got %d bytes of the profile, want %d", len(got), len(profile))
		}
		if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
			t.Error(err)
		}
	}
	for n := range len(with) {
		if n > 400 {
			break
		}
		colourProfile(with[:n], "png") // cut off anywhere, it must not crash
	}
	huge := bytes.Clone(with)
	binary.BigEndian.PutUint32(huge[33:], 0xFFFFFFFF)
	colourProfile(huge, "png")
}
