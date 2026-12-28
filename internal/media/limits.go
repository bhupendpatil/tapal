// Package media knows what each platform accepts, and makes files fit.
package media

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/post"
)

// What each platform accepts, from docs/api. internal/web/static/js/limits.js counts text the same way, and
// testdata/lengths.json holds both to the same answers.
//
// Pictures that are too big or of the wrong type are not refused: they are converted before sending.

type Limits struct {
	Name      string
	text      int
	files     int // photos, or photos and videos where mix is set
	mix       bool
	gif       bool     // plays GIFs; elsewhere they would lose their motion
	image     []string // file types it takes; others are sent as JPEG
	ImageSize int64
	pixels    int      // 0 is no known limit
	video     []string // file types
	videoSize int64
	min, max  time.Duration // of a video; 0 is no known limit
	maxWidth  int
}

const Mb = 1 << 20

// LinkedIn does not document a size for pictures: 8 MB is what others report.
var linkedIn = Limits{Name: "LinkedIn", text: 3000, files: 20, gif: true, image: []string{".jpg", ".png", ".gif"}, ImageSize: 8e6, pixels: 36152320, video: []string{".mp4"}, videoSize: 500 * Mb, min: 3 * time.Second, max: 30 * time.Minute}

var Platforms = map[string]Limits{
	"fb": {Name: "Facebook", text: 63206, files: 10, image: []string{".jpg", ".png"}, ImageSize: 10e6, video: []string{".mp4", ".mov"}}, // 10 photos: not documented, to be tested
	"ig": {Name: "Instagram", text: 2200, files: 20, mix: true, image: []string{".jpg"}, ImageSize: 8e6, video: []string{".mp4", ".mov"}, videoSize: 300 * Mb, min: 3 * time.Second, max: 15 * time.Minute, maxWidth: 1920},
	"th": {Name: "Threads", text: 500, files: 20, mix: true, image: []string{".jpg", ".png"}, ImageSize: 8e6, video: []string{".mp4", ".mov"}, videoSize: 1 << 30, max: 5 * time.Minute, maxWidth: 1920},
	"yt": {Name: "YouTube", text: 5000, files: 1, image: []string{".jpg", ".png"}, ImageSize: 50e6, video: []string{".mp4", ".mov", ".webm"}, max: 12 * time.Hour}, // pictures are for the cover
	"li": linkedIn,
	"lp": linkedIn,
	"x":  {Name: "X", text: 280, files: 20, gif: true, image: []string{".jpg", ".png", ".webp", ".gif"}, ImageSize: 5e6, video: []string{".mp4", ".mov"}, videoSize: 512 * Mb, min: time.Second / 2, max: 20 * time.Minute},
}

// MaxText is how many characters a post can have.
func MaxText(platform string) int { return Platforms[platform].text }

const (
	maxGIF = 15 * Mb // X
	MaxPDF = 100 * Mb
)

// All that a browser takes for a space. Go's own \s knows only the plain ones.
const space = `\s\v\p{Z}\x{FEFF}`

var (
	linkPattern = regexp.MustCompile(`(?i)(?:https?://|\bwww\.)[^` + space + `]*[^` + space + `.,!?;:)'"]|\b(?:[a-z0-9-]+\.)+(?:com|org|net|in|io|co|ai|me|shop|app|dev|info|biz|uk|us|eu|xyz|online|store|site|tech|blog|link|tv|gg|ly|be|de|fr|es|nl|ca|au)\b(?:/[^` + space + `]*[^` + space + `.,!?;:)'"])?`)
	emoji       = `[\x{1F000}-\x{1FAFF}\x{2300}-\x{23FF}\x{2600}-\x{27BF}\x{2B00}-\x{2BFF}](?:\x{FE0F}|[\x{1F3FB}-\x{1F3FF}])?`
	// One picture on screen, such as a family or a flag, is several characters long.
	emojiPattern = regexp.MustCompile(`[\x{1F1E6}-\x{1F1FF}]{2}|[0-9#*]\x{FE0F}?\x{20E3}|` + emoji + `[\x{E0020}-\x{E007F}]*(?:\x{200D}` + emoji + `)*|[\x{A9}\x{AE}\x{203C}-\x{3299}]\x{FE0F}`)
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

// Problem says why the platform would refuse this post, or nothing.
func Problem(platform string, p *post.Post, text string, files []post.File) string {
	l, ok := Platforms[platform]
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
		return fmt.Sprintf("%d characters too long for %s.", over, l.Name)
	}
	if platform == "x" || platform == "th" {
		if over := textSize(platform, p.Comment) - l.text; over > 0 {
			return fmt.Sprintf("The first reply is %d characters too long for %s.", over, l.Name)
		}
	}
	switch title := strings.TrimSpace(p.Options.Title); {
	case platform != "yt":
	case len(files) != 1 || files[0].Kind != "video":
		return "YouTube needs one video, and nothing else."
	case title == "":
		return "YouTube needs a title."
	case utf8.RuneCountInString(title) > 100:
		return "A YouTube title can have at most 100 characters."
	case strings.ContainsAny(title+text, "<>"):
		return "YouTube does not take < or > in the title or the text."
	}
	switch {
	case platform == "ig" && len(hashtag.FindAllString(text, -1)) > 30:
		return "Instagram takes at most 30 hashtags."
	case platform == "ig" && len(mention.FindAllString(text, -1)) > 20:
		return "Instagram takes at most 20 @ mentions."
	case platform == "th" && distinct(linkPattern.FindAllString(text, -1)) > 5:
		return "Threads takes at most 5 links."
	case platform == "th" && distinct(linkPattern.FindAllString(p.Comment, -1)) > 5:
		return "Threads takes at most 5 links in the first reply."
	case platform == "th" && strings.ContainsAny(p.Options.Topic, ".&"):
		return "A Threads topic cannot contain a full stop or &."
	case platform == "th" && p.Options.Replies == "verified":
		return "Threads cannot limit replies to verified accounts. Choose someone else who can reply, or give Threads its own version."
	case platform == "x" && p.Options.Replies == "followers":
		return "X cannot limit replies to your followers. Choose someone else who can reply, or give X its own version."
	case (platform == "th" || platform == "x") && !slices.Contains([]string{"", "following", "mentioned", "followers", "verified"}, p.Options.Replies):
		return "Choose again who can reply on " + l.Name + "."
	}

	if why := extras(platform, p.Options, text, files); why != "" {
		return why
	}

	count := map[string]int{}
	for _, f := range files {
		count[f.Kind]++
		if f.Ext == ".mov" {
			count[".mov"]++
		}
		if f.Ext == ".gif" {
			count["gif"]++
		}
	}
	switch {
	case kind == "reel" && (len(files) != 1 || count["video"] != 1):
		return "A Reel needs one video, and nothing else."
	case kind == "story" && (len(files) != 1 || count["pdf"] == 1):
		return "A Story needs one photo or one video."
	case count["pdf"] > 0 && l.Name != "LinkedIn":
		return "PDFs only work on LinkedIn."
	case count["pdf"] > 0 && strings.TrimSpace(p.Options.Title) == "":
		return "LinkedIn needs a title for the PDF."
	case IsCarousel(platform, p.Options, files) && strings.TrimSpace(p.Options.Title) == "":
		return "LinkedIn needs a title for the carousel."
	case count["pdf"] > 0 && len(files) > 1:
		return "LinkedIn takes a PDF on its own."
	case platform == "ig" && kind == "story" && (p.Options.AI || p.Options.Paid):
		// Meta does not say that a Story can have them, and a label that goes missing is worse than no post.
		return "Tapal cannot put an AI or paid partnership label on an Instagram Story. Turn it off, or add the Story in the Instagram app."
	case platform == "ig" && len(files) == 0:
		return "Instagram needs a photo or video."
	case count["gif"] > 0 && !l.gif:
		return "A GIF does not move on " + l.Name + ". Use a video or a picture."
	case count["gif"] > 0 && platform == "x" && len(files) > 1:
		return "X takes a GIF on its own."
	case count["video"] > 0 && !l.mix && len(files) > 1:
		return l.Name + " takes one video on its own."
	case platform == "fb" && kind == "" && count[".mov"] > 0:
		return "Facebook takes a MOV video only as a Reel or Story. Save it as MP4."
	case len(files) > l.files:
		return fmt.Sprintf("%s takes at most %d files in one post.", l.Name, l.files)
	}

	switch { // Reels and Stories have limits of their own
	case kind == "story":
		l.min, l.max = 3*time.Second, time.Minute
		if platform == "ig" {
			l.videoSize = 100 * Mb
		}
	case kind == "reel" && platform == "fb":
		l.min, l.max = 3*time.Second, 90*time.Second
	}
	carousel := IsCarousel(platform, p.Options, files)
	for i, f := range files {
		switch f.Kind {
		case "pdf":
			if f.Size > MaxPDF {
				return "LinkedIn takes PDFs of at most 100 MB."
			}
		case "image":
			if f.Ext == ".gif" && platform == "x" && f.Size > maxGIF {
				return "X takes GIFs of at most 15 MB."
			}
			ok, err := l.Fits(f)
			if err == nil && (!ok || carousel) {
				_, _, err = readPicture(f.Path) // it has to be converted
			}
			if err != nil {
				return fmt.Sprintf("Picture %d cannot be used: %v.", i+1, err)
			}
			if platform != "ig" || kind == "story" {
				continue
			}
			// Instagram takes 4:5 to 1.91:1. A little more is allowed here, because 1200 x 628 is 1.911.
			switch ratio, err := shape(f.Path); {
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

func videoProblem(l Limits, f post.File) string {
	if !slices.Contains(l.video, f.Ext) {
		return fmt.Sprintf("%s does not take %s videos. Use an MP4.", l.Name, strings.ToUpper(f.Ext[1:]))
	}
	if l.videoSize > 0 && f.Size > l.videoSize {
		return fmt.Sprintf("This video is %d MB. %s takes at most %d MB.", (f.Size+Mb-1)/Mb, l.Name, l.videoSize/Mb)
	}
	long, width, err := videoInfo(f.Path)
	switch {
	case err != nil || long == 0: // the platform decides
	case long < l.min:
		return fmt.Sprintf("This video is too short. %s needs at least %g seconds.", l.Name, l.min.Seconds())
	case l.max > 0 && long > l.max:
		return fmt.Sprintf("This video is %s long. %s takes at most %s here.", clock(long), l.Name, clock(l.max))
	case l.maxWidth > 0 && width > l.maxWidth:
		return fmt.Sprintf("This video is %d pixels wide. %s takes at most %d.", width, l.Name, l.maxWidth)
	}
	return ""
}

func clock(d time.Duration) string {
	s := int((d + time.Second - 1) / time.Second) // rounded up, so 90.2 seconds never reads as 1:30
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Cashtags counts names of stocks. X limits them only for apps, not for people who post by hand.
func Cashtags(text string) int { return distinct(cashtag.FindAllString(text, -1)) }

func distinct(all []string) int {
	slices.Sort(all)
	return len(slices.Compact(all))
}
