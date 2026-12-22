package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInstagramShapes(t *testing.T) {
	for _, c := range []struct {
		data []byte
		kind string
		want string
	}{
		{pngFile(1080, 1350), "", ""}, {pngFile(1080, 1080), "", ""}, {pngFile(1200, 628), "", ""},
		{pngFile(1080, 1440), "", "too tall"}, {pngFile(3000, 1000), "", "too wide"}, {pngFile(1080, 1920), "story", ""},
		{jpegFile(1000, 800, 1), "", ""}, {jpegFile(1600, 900, 6), "", "too tall"}, // sideways
	} {
		ext := ".png"
		if c.data[0] == 0xFF {
			ext = ".jpg"
		}
		f := []mediaFile{{kind: "image", ext: ext, path: writeFiles(t, c.data)[0]}}
		got := problem("ig", &Post{Options: Options{Kind: c.kind}}, "x", f)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("got %q, want %q", got, c.want)
		}
		if got := problem("fb", &Post{}, "x", f); got != "" {
			t.Error("Facebook:", got)
		}
	}
}

func TestTextIsCountedAsThePlatformDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/lengths.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text          string
		X, Th, Li, Ig int
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) < 10 {
		t.Fatal(err)
	}
	for _, c := range cases {
		for p, want := range map[string]int{"x": c.X, "th": c.Th, "li": c.Li, "ig": c.Ig} {
			if got := textSize(p, c.Text); got != want {
				t.Errorf("%s counts %q as %d, want %d", p, c.Text, got, want)
			}
		}
	}
}

// box makes one part of an MP4 file.
func box(name string, body ...string) string {
	b := strings.Join(body, "")
	n := len(b) + 8
	return string([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}) + name + b
}

func be32(n int) string { return string([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}) }

// testVideo has the length and width in its headers, and no pictures. The headers come last, as many programs write them.
func testVideo(ms, width int) string {
	mvhd := box("mvhd", be32(0), be32(0), be32(0), be32(1000), be32(ms))
	return box("ftyp", "isom0000") + box("mdat", "frames") + box("moov", mvhd, box("trak", box("tkhd", strings.Repeat("\x00", 76), be32(width<<16), be32(1080<<16))))
}

func TestVideoInfo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.mp4")
	read := func(data string) (time.Duration, int, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return videoInfo(path)
	}
	if long, width, err := read(testVideo(90500, 1920)); long != 90500*time.Millisecond || width != 1920 || err != nil {
		t.Error(long, width, err)
	}
	v1 := box("moov", box("mvhd", "\x01\x00\x00\x00", strings.Repeat("\x00", 16), be32(1000), be32(0), be32(5000)))
	if long, _, err := read(v1); long != 5*time.Second || err != nil {
		t.Error(long, err)
	}
	whole := testVideo(1000, 100)
	for _, bad := range []string{"", "short", whole[:len(whole)-3], be32(4) + "moov", be32(1) + "mdat", be32(1) + "mdat" + strings.Repeat("\xff", 8), box("moov", box("mvhd", "x")), box("moov", box("tkhd", "x")), strings.Repeat(box("free"), 20000)} {
		read(bad) // must neither hang nor crash
	}

	// The same answers as a real program gives, where one is installed.
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	for _, ext := range []string{"mp4", "mov"} {
		out := filepath.Join(t.TempDir(), "r."+ext)
		if msg, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "color=size=320x240:duration=4:rate=25", out).CombinedOutput(); err != nil {
			t.Skip(string(msg))
		}
		if long, width, err := videoInfo(out); long != 4*time.Second || width != 320 || err != nil {
			t.Error(ext, long, width, err)
		}
	}
}

func TestLimits(t *testing.T) {
	dir := t.TempDir()
	video := func(ms, width int, ext string, size int64) mediaFile {
		f, err := os.CreateTemp(dir, "*"+ext)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(testVideo(ms, width))
		f.Close()
		return mediaFile{kind: "video", ext: ext, size: size, path: f.Name()}
	}
	pic, gif, pdf := mediaFile{kind: "image", ext: ".png", path: writeFiles(t, pngFile(40, 40))[0]}, mediaFile{kind: "image", ext: ".gif"}, mediaFile{kind: "pdf", ext: ".pdf"}
	many := func(f mediaFile, n int) (out []mediaFile) {
		for range n {
			out = append(out, f)
		}
		return out
	}
	ok := video(30_000, 1080, ".mp4", mb)
	type o = Options
	for _, c := range []struct {
		on, text string
		o        Options
		files    []mediaFile
		want     string
	}{
		{"x", strings.Repeat("a", 280), o{}, nil, ""},
		{"x", strings.Repeat("a", 281), o{}, nil, "1 characters too long for X."},
		{"x", strings.Repeat("a", 256) + " https://example.com/" + strings.Repeat("b", 300), o{}, nil, ""},
		{"x", strings.Repeat("👋", 141), o{}, nil, "2 characters too long"},
		{"x", "$AAPL $TSLA", o{}, nil, "one cashtag"},
		{"x", "costs $5 or $10", o{}, nil, ""},
		{"th", strings.Repeat("a", 497) + "👋", o{}, nil, "1 characters too long for Threads."},
		{"li", strings.Repeat("👋", 1501), o{}, nil, "2 characters too long for LinkedIn."},
		{"ig", strings.Repeat("#a ", 31), o{}, many(pic, 1), "30 hashtags"},
		{"th", "a.com b.com c.com d.com e.com a.com", o{}, nil, ""},
		{"th", "a.com b.com c.com d.com e.com f.com", o{}, nil, "5 links"},
		{"th", "x", o{Topic: "A & B"}, nil, "topic"},
		{"fb", "x", o{Topic: "A & B"}, nil, ""},
		{"ig", "x", o{}, nil, "needs a photo or video"},
		{"ig", "x", o{}, []mediaFile{pic, ok}, ""},
		{"ig", "x", o{}, many(pic, 21), "at most 20"},
		{"ig", "x", o{}, []mediaFile{pic, {kind: "image", ext: ".png", path: "gone"}}, "Picture 2 cannot be used"},
		{"fb", "x", o{}, many(pic, 11), "at most 10"},
		{"li", "x", o{}, []mediaFile{pic, ok}, "one video on its own"},
		{"x", "x", o{}, []mediaFile{gif, pic}, "GIF on its own"},
		{"x", "x", o{}, many(gif, 1), ""},
		{"x", "x", o{}, []mediaFile{{kind: "image", ext: ".gif", size: 16 * mb}}, "15 MB"},
		{"th", "x", o{}, many(gif, 1), "does not move on Threads"},
		{"x", "x", o{}, many(pdf, 1), "only work on LinkedIn"},
		{"lp", "x", o{}, many(pdf, 1), "needs a title"},
		{"lp", "x", o{Title: "T"}, many(pdf, 1), ""},
		{"lp", "x", o{Title: "T"}, []mediaFile{pdf, pic}, "on its own"},
		{"li", "x", o{Title: "T"}, []mediaFile{{kind: "pdf", ext: ".pdf", size: 101 * mb}}, "100 MB"},
		{"fb", "", o{Kind: "reel"}, many(video(90_000, 1080, ".mp4", mb), 1), ""},
		{"fb", "", o{Kind: "reel"}, many(video(90_200, 1080, ".mp4", mb), 1), "1:31 long. Facebook takes at most 1:30"},
		{"fb", "", o{}, many(video(90_200, 1080, ".mp4", mb), 1), ""},
		{"ig", "", o{Kind: "reel"}, many(video(90_200, 1080, ".mp4", mb), 1), ""},
		{"ig", "", o{Kind: "story"}, many(video(61_000, 1080, ".mp4", mb), 1), "at most 1:00"},
		{"ig", strings.Repeat("a", 3000), o{Kind: "story"}, many(pic, 1), ""},
		{"ig", "", o{Kind: "story"}, many(pic, 2), "one photo or one video"},
		{"ig", "", o{Kind: "reel"}, many(pic, 1), "A Reel needs one video"},
		{"x", "x", o{Kind: "reel"}, many(pic, 1), ""},
		{"ig", "", o{}, many(video(30_000, 3840, ".mp4", mb), 1), "3840 pixels wide"},
		{"th", "", o{}, many(video(301_000, 1080, ".mp4", mb), 1), "at most 5:00"},
		{"ig", "", o{}, many(video(30_000, 1080, ".mp4", 301*mb), 1), "This video is 301 MB. Instagram takes at most 300 MB."},
		{"li", "", o{}, many(video(2_000, 1080, ".mp4", mb), 1), "at least 3 seconds"},
		{"li", "", o{}, many(video(30_000, 1080, ".mov", mb), 1), "does not take MOV"},
		{"x", "", o{}, many(mediaFile{kind: "video", ext: ".webm"}, 1), "does not take WEBM"},
		{"x", "", o{}, many(mediaFile{kind: "video", ext: ".mp4", path: "gone"}, 1), ""},
	} {
		got := problem(c.on, &Post{Options: c.o}, c.text, c.files)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s %.20q %+v: got %q, want %q", c.on, c.text, c.o, got, c.want)
		}
	}
	if got := problem("th", &Post{Comment: strings.Repeat("a", 501)}, "x", nil); !strings.Contains(got, "first reply is 1 characters") {
		t.Error(got)
	}
}

func TestServerRefusesWhatThePlatformWould(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	post := func(rest string) string {
		return strings.Replace(postJSON(time.Hour, strings.Repeat("a", 300), rest), `"acc":["fb"]`, `"acc":["fb","x"]`, 1)
	}
	c.want(c.do("POST", "/posts", post("")), 400, "20 characters too long for X.")
	c.want(c.do("POST", "/posts", post(`,"now":true`)), 400, "20 characters too long for X.")
	c.want(c.do("POST", "/posts", post(`,"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", post(`,"per":{"x":"short"}`)), 200, "")

	// What X already has cannot be too long for it any more.
	if _, err := w.store.db.Exec(`UPDATE targets SET status = 'published' WHERE account_id = 'x' AND post_id = 2`); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/posts", post(`,"id":2`)), 200, "")
	c.want(c.do("POST", "/posts", post(`,"id":1`)), 400, "too long for X.")
}
