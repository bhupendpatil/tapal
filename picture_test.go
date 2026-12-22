package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isRed(m image.Image, x, y int) bool {
	r, g, _, _ := m.At(x, y).RGBA()
	return r > 0xB000 && g < 0x6000
}

func TestToJPEG(t *testing.T) {
	// The top left quarter is red. Turned, it has to end up in another corner.
	for turn, corner := range map[int]image.Point{1: {50, 40}, 3: {350, 260}, 6: {260, 50}, 8: {40, 350}} {
		data, size, err := toJPEG(writeFiles(t, jpegFile(400, 300, turn))[0], mb)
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
	data, _, err := toJPEG(writeFiles(t, b.Bytes())[0], mb)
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
	data, size, err := toJPEG(writeFiles(t, b.Bytes())[0], 100_000)
	if err != nil || len(data) > 100_000 || size.X < 100 || size.X*7/9-size.Y > 2 || size.Y-size.X*7/9 > 2 {
		t.Error(len(data), size, err)
	}
	// Large ones are made smaller.
	if _, size, err := toJPEG(writeFiles(t, pngFile(5000, 1000))[0], 8*mb); err != nil || size.X != maxSide {
		t.Error(size, err)
	}
	for name, bad := range map[string][]byte{"cut off": pngFile(400, 400)[:300], "not a picture": []byte("hello")} {
		if _, _, err := toJPEG(writeFiles(t, bad)[0], mb); err == nil {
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
	plain := string(pngFile(40, 40))
	with := []byte(plain[:33] + chunk + plain[33:]) // after the header
	first, _, err := toJPEG(writeFiles(t, with)[0], mb)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := toJPEG(writeFiles(t, first)[0], mb) // and from JPEG to JPEG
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

// A picture that fits is sent as it is, and only the others are converted.
func TestPicturesReachThePublisher(t *testing.T) {
	r := newRig(t)
	r.must(addMockAccounts(r.store))
	pub := &carouselPub{seen: map[string]string{}}
	r.s.pub, r.s.mediaDir = pub, t.TempDir()
	add := func(name string, data []byte, size int64) int64 {
		var id int64
		r.must(os.WriteFile(filepath.Join(r.s.mediaDir, name), data, 0o600))
		r.must(r.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', ?) RETURNING id`, name, name, size).Scan(&id))
		return id
	}
	pngData, jpgData := pngFile(40, 50), jpegFile(40, 50, 6)
	small := []int64{add("a.png", pngData, 100), add("b.jpg", jpgData, 100)}
	big := []int64{add("c.jpg", jpgData, 9e6)} // says it is 9 MB
	for _, media := range [][]int64{small, big} {
		clear(pub.seen)
		r.must(r.store.SavePost(&Post{Date: r.clock.Add(time.Minute), Text: "x", Acc: []string{"fb", "ig", "th", "x", "li"}, Media: media}, false))
		r.tick()
		for acc, got := range pub.seen {
			keepPNG, keepJPG := acc != "ig", acc == "fb" // 9 MB only fits Facebook
			if len(media) == 2 {
				keepJPG = true
				if strings.Contains(got, string(pngData)) != keepPNG {
					t.Errorf("%s: PNG kept is not %v", acc, keepPNG)
				}
			}
			if strings.Contains(got, string(jpgData)) != keepJPG {
				t.Errorf("%s, %d files: JPEG kept is not %v", acc, len(media), keepJPG)
			}
		}
		if len(pub.seen) != 5 {
			t.Error(fmt.Sprint(len(pub.seen)), "of 5 were prepared")
		}
	}
}
