package media

import (
	"encoding/binary"
	"io"
	"os"
	"time"
)

// videoInfo reads the length and width from an MP4 or MOV file without opening the video itself.
// Whatever it cannot find is 0.
func videoInfo(path string) (long time.Duration, width int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	boxes := 0
	var walk func(at, end int64) error
	walk = func(at, end int64) error {
		for at+8 <= end {
			if boxes++; boxes > 10000 {
				return io.ErrUnexpectedEOF // broken on purpose or by accident
			}
			var head [16]byte
			if _, err := f.ReadAt(head[:8], at); err != nil {
				return err
			}
			size, body := int64(binary.BigEndian.Uint32(head[:])), at+8
			switch size {
			case 0:
				size = end - at
			case 1:
				if _, err := f.ReadAt(head[8:], at+8); err != nil {
					return err
				}
				size, body = int64(binary.BigEndian.Uint64(head[8:])), at+16
			}
			if size < body-at || size > end-at {
				return io.ErrUnexpectedEOF
			}
			next := at + size
			switch string(head[4:8]) {
			case "moov", "trak":
				if err := walk(body, next); err != nil {
					return err
				}
			case "mvhd":
				var b [32]byte
				if _, err := f.ReadAt(b[:min(32, next-body)], body); err != nil {
					return err
				}
				scale, units := uint64(binary.BigEndian.Uint32(b[12:])), uint64(binary.BigEndian.Uint32(b[16:]))
				if b[0] == 1 {
					scale, units = uint64(binary.BigEndian.Uint32(b[20:])), binary.BigEndian.Uint64(b[24:])
				}
				if scale > 0 && units/scale < 1<<30 {
					long = time.Duration(float64(units) / float64(scale) * float64(time.Second))
				}
			case "tkhd":
				var b [8]byte // width and height end this box
				if next-body < 8 {
					return io.ErrUnexpectedEOF
				}
				if _, err := f.ReadAt(b[:], next-8); err != nil {
					return err
				}
				width = max(width, int(binary.BigEndian.Uint32(b[:])>>16))
			}
			at = next
		}
		return nil
	}
	return long, width, walk(0, info.Size())
}
