package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// What each platform accepts, from docs/api. static/app.js counts text the same way, and
// testdata/lengths.json holds both to the same answers.
//
// Pictures that are too big or of the wrong type are not refused: they are converted before sending.

type limits struct {
	name      string
	text      int
	files     int // photos, or photos and videos where mix is set
	mix       bool
	gif       bool     // plays GIFs; elsewhere they would lose their motion
	image     []string // file types it takes; others are sent as JPEG
	imageSize int64
	pixels    int      // 0 is no known limit
	video     []string // file types
	videoSize int64
	min, max  time.Duration // of a video; 0 is no known limit
	maxWidth  int
}

const mb = 1 << 20

// LinkedIn does not document a size for pictures: 8 MB is what others report.
var linkedIn = limits{name: "LinkedIn", text: 3000, files: 20, gif: true, image: []string{".jpg", ".png", ".gif"}, imageSize: 8e6, pixels: 36152320, video: []string{".mp4"}, videoSize: 500 * mb, min: 3 * time.Second, max: 30 * time.Minute}

var platforms = map[string]limits{
	"fb": {name: "Facebook", text: 63206, files: 10, image: []string{".jpg", ".png"}, imageSize: 10e6, video: []string{".mp4", ".mov"}}, // 10 photos: not documented, to be tested
	"ig": {name: "Instagram", text: 2200, files: 20, mix: true, image: []string{".jpg"}, imageSize: 8e6, video: []string{".mp4", ".mov"}, videoSize: 300 * mb, min: 3 * time.Second, max: 15 * time.Minute, maxWidth: 1920},
	"th": {name: "Threads", text: 500, files: 20, mix: true, image: []string{".jpg", ".png"}, imageSize: 8e6, video: []string{".mp4", ".mov"}, videoSize: 1 << 30, max: 5 * time.Minute, maxWidth: 1920},
	"li": linkedIn,
	"lp": linkedIn,
	"x":  {name: "X", text: 280, files: 20, gif: true, image: []string{".jpg", ".png", ".webp", ".gif"}, imageSize: 5e6, video: []string{".mp4", ".mov"}, videoSize: 512 * mb, min: time.Second / 2, max: 20 * time.Minute},
}

const (
	maxGIF = 15 * mb // X
	maxPDF = 100 * mb
)

var (
	linkPattern = regexp.MustCompile(`(?i)(?:https?://|\bwww\.)\S*[^\s.,!?;:)'"]|\b(?:[a-z0-9-]+\.)+(?:com|org|net|in|io|co|ai|me|shop|app|dev|info|biz|uk|us|eu)\b(?:/\S*[^\s.,!?;:)'"])?`)
	emoji       = `[\x{1F000}-\x{1FAFF}\x{2300}-\x{23FF}\x{2600}-\x{27BF}\x{2B00}-\x{2BFF}](?:\x{FE0F}|[\x{1F3FB}-\x{1F3FF}])?`
	// One picture on screen, such as a family or a flag, is several characters long.
	emojiPattern = regexp.MustCompile(`[\x{1F1E6}-\x{1F1FF}]{2}|[0-9#*]\x{FE0F}?\x{20E3}|` + emoji + `[\x{E0020}-\x{E007F}]*(?:\x{200D}` + emoji + `)*|[\x{203C}-\x{3299}]\x{FE0F}`)
	hashtag      = regexp.MustCompile(`#[\p{L}\p{M}\p{N}_]+`)
	mention      = regexp.MustCompile(`@[\p{L}\p{N}_.]+`)
	cashtag      = regexp.MustCompile(`\$[A-Za-z]{1,6}\b`)
)

// textSize counts text the way the platform does.
func textSize(platform, text string) int {
	switch platform {
	case "x":
		n := 0
		text = linkPattern.ReplaceAllStringFunc(text, func(string) string { n += 23; return "" })
		text = emojiPattern.ReplaceAllStringFunc(text, func(string) string { n += 2; return "" })
		for _, r := range text {
			n += 2
			if r <= 0x10FF || r >= 0x2000 && r <= 0x200D || r >= 0x2010 && r <= 0x201F || r >= 0x2032 && r <= 0x2037 {
				n--
			}
		}
		return n
	case "th":
		n := 0
		text = emojiPattern.ReplaceAllStringFunc(text, func(e string) string { n += len(e); return "" })
		return n + utf8.RuneCountInString(text)
	case "li", "lp":
		return len(utf16.Encode([]rune(text)))
	}
	return utf8.RuneCountInString(text)
}

type mediaFile struct {
	id        int64
	kind, ext string
	size      int64
	path      string
}

// problem says why the platform would refuse this post, or nothing.
func problem(platform string, p *Post, text string, files []mediaFile) string {
	l, ok := platforms[platform]
	if !ok {
		return ""
	}
	kind := ""
	if platform == "fb" || platform == "ig" {
		kind = p.Options.Kind
	}
	if kind == "story" {
		text = "" // a Story has no text
	}
	if over := textSize(platform, text) - l.text; over > 0 {
		return fmt.Sprintf("%d characters too long for %s.", over, l.name)
	}
	if platform == "x" || platform == "th" {
		if over := textSize(platform, p.Comment) - l.text; over > 0 {
			return fmt.Sprintf("The first reply is %d characters too long for %s.", over, l.name)
		}
	}
	switch {
	case platform == "ig" && len(hashtag.FindAllString(text, -1)) > 30:
		return "Instagram takes at most 30 hashtags."
	case platform == "ig" && len(mention.FindAllString(text, -1)) > 20:
		return "Instagram takes at most 20 @ mentions."
	case platform == "th" && distinct(linkPattern.FindAllString(text, -1)) > 5:
		return "Threads takes at most 5 links."
	case platform == "th" && strings.ContainsAny(p.Options.Topic, ".&"):
		return "A Threads topic cannot contain a full stop or &."
	case platform == "x" && distinct(cashtag.FindAllString(text, -1)) > 1:
		return "X takes at most one cashtag, such as $ABC."
	}

	count := map[string]int{}
	for _, f := range files {
		count[f.kind]++
		if f.ext == ".gif" {
			count["gif"]++
		}
	}
	switch {
	case kind == "reel" && (len(files) != 1 || count["video"] != 1):
		return "A Reel needs one video, and nothing else."
	case kind == "story" && (len(files) != 1 || count["pdf"] == 1):
		return "A Story needs one photo or one video."
	case count["pdf"] > 0 && l.name != "LinkedIn":
		return "PDFs only work on LinkedIn."
	case count["pdf"] > 0 && strings.TrimSpace(p.Options.Title) == "":
		return "LinkedIn needs a title for the PDF."
	case isCarousel(platform, p.Options, files) && strings.TrimSpace(p.Options.Title) == "":
		return "LinkedIn needs a title for the carousel."
	case count["pdf"] > 0 && len(files) > 1:
		return "LinkedIn takes a PDF on its own."
	case platform == "ig" && len(files) == 0:
		return "Instagram needs a photo or video."
	case count["gif"] > 0 && !l.gif:
		return "A GIF does not move on " + l.name + ". Use a video or a picture."
	case count["gif"] > 0 && platform == "x" && len(files) > 1:
		return "X takes a GIF on its own."
	case count["video"] > 0 && !l.mix && len(files) > 1:
		return l.name + " takes one video on its own."
	case len(files) > l.files:
		return fmt.Sprintf("%s takes at most %d files in one post.", l.name, l.files)
	}

	switch { // Reels and Stories have limits of their own
	case kind == "story":
		l.min, l.max = 3*time.Second, time.Minute
		if platform == "ig" {
			l.videoSize = 100 * mb
		}
	case kind == "reel" && platform == "fb":
		l.min, l.max = 3*time.Second, 90*time.Second
	}
	carousel := isCarousel(platform, p.Options, files)
	for i, f := range files {
		switch f.kind {
		case "pdf":
			if f.size > maxPDF {
				return "LinkedIn takes PDFs of at most 100 MB."
			}
		case "image":
			if f.ext == ".gif" && platform == "x" && f.size > maxGIF {
				return "X takes GIFs of at most 15 MB."
			}
			ok, err := l.fits(f)
			if err == nil && (!ok || carousel) {
				_, _, err = readPicture(f.path) // it has to be converted
			}
			if err != nil {
				return fmt.Sprintf("Picture %d cannot be used: %v.", i+1, err)
			}
			if platform != "ig" || kind == "story" {
				continue
			}
			// Instagram takes 4:5 to 1.91:1. A little more is allowed here, because 1200 x 628 is 1.911.
			switch ratio, err := shape(f.path); {
			case err != nil:
				return fmt.Sprintf("Picture %d cannot be used: %v.", i+1, err)
			case ratio < 0.8*0.99:
				return fmt.Sprintf("Picture %d is too tall for Instagram. Crop it to 4:5, such as 1080 x 1350, or post it as a Story.", i+1)
			case ratio > 1.91*1.01:
				return fmt.Sprintf("Picture %d is too wide for Instagram. Crop it to 1.91:1, such as 1080 x 566.", i+1)
			}
		case "video":
			if why := videoProblem(l, f); why != "" {
				return why
			}
		}
	}
	return ""
}

func videoProblem(l limits, f mediaFile) string {
	if !slices.Contains(l.video, f.ext) {
		return fmt.Sprintf("%s does not take %s videos. Use an MP4.", l.name, strings.ToUpper(f.ext[1:]))
	}
	if l.videoSize > 0 && f.size > l.videoSize {
		return fmt.Sprintf("This video is %d MB. %s takes at most %d MB.", (f.size+mb-1)/mb, l.name, l.videoSize/mb)
	}
	long, width, err := videoInfo(f.path)
	switch {
	case err != nil || long == 0: // the platform decides
	case long < l.min:
		return fmt.Sprintf("This video is too short. %s needs at least %g seconds.", l.name, l.min.Seconds())
	case l.max > 0 && long > l.max:
		return fmt.Sprintf("This video is %s long. %s takes at most %s here.", clock(long), l.name, clock(l.max))
	case l.maxWidth > 0 && width > l.maxWidth:
		return fmt.Sprintf("This video is %d pixels wide. %s takes at most %d.", width, l.name, l.maxWidth)
	}
	return ""
}

func clock(d time.Duration) string {
	s := int((d + time.Second - 1) / time.Second) // rounded up, so 90.2 seconds never reads as 1:30
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func distinct(all []string) int {
	slices.Sort(all)
	return len(slices.Compact(all))
}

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

// files looks up media by id, in the same order.
func (s *Store) files(dir string, ids []int64) (files []mediaFile, err error) {
	for _, id := range ids {
		f := mediaFile{id: id}
		var file string
		if err := s.db.QueryRow(`SELECT kind, file, size FROM media WHERE id = ?`, id).Scan(&f.kind, &file, &f.size); err != nil {
			return nil, err
		}
		f.ext, f.path = filepath.Ext(file), filepath.Join(dir, file)
		files = append(files, f)
	}
	return files, nil
}

// checkLimits asks every platform that has not had this post yet.
func (w *Web) checkLimits(p *Post) error {
	files, err := w.store.files(w.mediaDir, p.Media)
	if err != nil {
		return err
	}
	for _, acc := range p.Acc {
		var platform string
		if err := w.store.db.QueryRow(`SELECT coalesce((SELECT platform FROM accounts WHERE id = ?
			AND id NOT IN (SELECT account_id FROM targets WHERE post_id = ? AND status = ?)), '')`, acc, p.ID, published).Scan(&platform); err != nil {
			return err
		}
		text, own := p.Per[acc]
		if !own {
			text = p.Text
		}
		if why := problem(platform, p, text, files); why != "" {
			return userError{why}
		}
	}
	return nil
}
