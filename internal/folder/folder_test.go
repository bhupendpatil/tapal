package folder

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestImportReadsTheRightTime(t *testing.T) {
	for _, c := range []struct{ folder, post, caption, want string }{
		{"2027-01-15-a", "", "When: 7:30 PM\n\n> Hi", "2027-01-15 19:30"},
		{"2027-01-15-a", "", "When: 12:05 a.m.\n\n> Hi", "2027-01-15 00:05"},
		{"2027-01-15-a", "", "When: 19:30\n\n> Hi", "2027-01-15 19:30"},
		{"2027-01-02-a", "", "When: 30 Dec 19:30\n\n> Hi", "2026-12-30 19:30"},
		{"2026-12-30-a", "", "When: 2 Jan, 09:15\n\n> Hi", "2027-01-02 09:15"},
		{"2027-01-15-a", "# A\n\n| 10:30 | X | |\n", "> Pottery night\n> When: Sat 23 Jan, 18:00", "2027-01-15 10:30"},
		{"2027-01-15-a", "# A\n\n| 6:15 pm | X | |\n", "> Hi", "2027-01-15 18:15"},
	} {
		idea, err := ReadIdea(fstest.MapFS{c.folder + "/post.md": {Data: []byte(c.post)}, c.folder + "/x/caption.md": {Data: []byte(c.caption)}}, c.folder, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if got := idea.Posts[0]; !got.HasTime || got.At.Format("2006-01-02 15:04") != c.want {
			t.Errorf("%q: got %v %v, want %s", c.caption, got.At, got.HasTime, c.want)
		}
	}
	idea, _ := ReadIdea(fstest.MapFS{"2027-01-15-a/threads/caption.md": {Data: []byte("> Hot topic: why clay cracks")}}, "2027-01-15-a", time.UTC)
	if got := idea.Posts[0].Topic; got != "" {
		t.Error("topic:", got)
	}
}

func readTestIdea(t *testing.T, name string, files map[string]string) (*Idea, map[string]IdeaPost) {
	t.Helper()
	fsys := fstest.MapFS{}
	for f, data := range files {
		fsys[name+"/"+f] = &fstest.MapFile{Data: []byte(data)}
	}
	idea, err := ReadIdea(fsys, name, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	posts := map[string]IdeaPost{}
	for _, p := range idea.Posts {
		posts[p.Platform] = p
	}
	return idea, posts
}

func TestReadIdea(t *testing.T) {
	d := "2026-12-30-soup/"
	idea, p := readTestIdea(t, "2026-12-30-soup", map[string]string{
		"post.md": `# Soup week

| Time | Platform | Upload |
|---|---|---|
| **10:30** | **LinkedIn, my profile** | the PDF. Title: "Five soups". Then the comment. |
| 14:00 | LinkedIn company page | same |
| 19:30 | Instagram | slides |
| 20:00 | X (optional) | two pictures |
| 21:00 | Newsletter | by hand |

## Before posting

- Check the price.

## After posting

Rest.`,
		"src/slides.py": "x",
		"linkedin/caption.md": `# LinkedIn

Upload the PDF. The page uses the block at the end.

> I made soup.
>
> DM me SOUP.

**First comment:** https://example.com/me

## Company page (same PDF)

**When: Sat 2 Jan, 09:15.**

> We made soup. DM us.

**First comment:** https://example.com/us
`,
		"linkedin/menu.pdf": "%PDF",
		"instagram/caption.md": `# Instagram

> Soup.

## Alt text

- **Slide 1:** A bowl
  of soup.
- **Slide 2:** A spoon.

## Short alt text

- **Slide 1:** Bowl.`,
		"instagram/slide-1.png": "", "instagram/slide-2.png": "", "instagram/slide-10.png": "", "instagram/story.png": "",
		"x/caption.md": "# X\n\n> Soup!\n\n> Tonight.\n\n**Reply (post within a minute):**\n\n> The recipe:\n> https://example.com\n\n**Alt text (one per image)**\n\n- 02.png: A spoon.\n- cover.png: A bowl.",
		"x/02.png":     "", "x/cover.png": "",
		"threads/caption.md": "Plain words.\n\nTwo lines.\n\nReply: More here",
	})
	if idea.Name != "Soup week" || idea.Notes != "- Check the price." {
		t.Errorf("%q %q", idea.Name, idea.Notes)
	}
	if want := []string{"src", "21:00 Newsletter", "instagram/story.png"}; !reflect.DeepEqual(idea.Left, want) {
		t.Errorf("left out %q", idea.Left)
	}
	at := func(m time.Month, day, h, min int) time.Time {
		y := 2026
		if m == time.January {
			y = 2027
		}
		return time.Date(y, m, day, h, min, 0, 0, time.UTC)
	}
	want := map[string]IdeaPost{
		"li": {Platform: "li", Kind: "post", At: at(12, 30, 10, 30), HasTime: true, Text: "I made soup.\n\nDM me SOUP.", Comment: "https://example.com/me", Files: []string{d + "linkedin/menu.pdf"}, Title: "Five soups"},
		"lp": {Platform: "lp", Kind: "post", At: at(1, 2, 9, 15), HasTime: true, Text: "We made soup. DM us.", Comment: "https://example.com/us", Files: []string{d + "linkedin/menu.pdf"}, Title: "Five soups"},
		"ig": {Platform: "ig", Kind: "post", At: at(12, 30, 19, 30), HasTime: true, Text: "Soup.", Files: []string{d + "instagram/slide-1.png", d + "instagram/slide-2.png", d + "instagram/slide-10.png"},
			Alt: map[string]string{d + "instagram/slide-1.png": "A bowl of soup.", d + "instagram/slide-2.png": "A spoon."}},
		"x": {Platform: "x", Kind: "post", At: at(12, 30, 20, 0), HasTime: true, Text: "Soup!\n\nTonight.", Comment: "The recipe:\nhttps://example.com", Files: []string{d + "x/cover.png", d + "x/02.png"},
			Alt: map[string]string{d + "x/cover.png": "A bowl.", d + "x/02.png": "A spoon."}},
		"th": {Platform: "th", Kind: "post", At: at(12, 30, 0, 0), Text: "Plain words.\n\nTwo lines.", Comment: "More here"},
	}
	for k, w := range want {
		if got := p[k]; !reflect.DeepEqual(got, w) {
			t.Errorf("%s\n got %+v\nwant %+v", k, got, w)
		}
	}
	if len(p) != len(want) {
		t.Errorf("%d posts", len(p))
	}
}

func TestReadIdeaReelsStoriesAndPageOnly(t *testing.T) {
	d := "2026-12-02-r/"
	_, p := readTestIdea(t, "2026-12-02-r", map[string]string{
		"instagram/caption.md": "> Reel.\n\n**Alt text:** A pot boils.", "instagram/reel.mp4": "", "instagram/reel-cover.png": "",
		"threads/caption.md": "# Threads\n\nTopic tag: **Food**. More.\n\n> Reel.", "threads/reel.mp4": "",
		"facebook/story-01.png": "",
		"linkedin/caption.md":   "# LinkedIn\n\nOnly on the page today.\n\n## Company page\n\n> We.\n\n## Alt text (both)\n\nA cook.", "linkedin/image.png": "",
	})
	if ig := p["ig"]; ig.Kind != "reel" || ig.Cover != d+"instagram/reel-cover.png" || len(ig.Files) != 1 || ig.HasTime {
		t.Errorf("%+v", ig)
	}
	if th := p["th"]; th.Kind != "post" || th.Topic != "Food" || th.Alt[d+"threads/reel.mp4"] != "A pot boils." {
		t.Errorf("%+v", th)
	}
	if fb := p["fb"]; fb.Kind != "story" || len(fb.Files) != 1 {
		t.Errorf("%+v", fb)
	}
	if _, ok := p["li"]; ok || p["lp"].Text != "We." || p["lp"].Alt[d+"linkedin/image.png"] != "A cook." {
		t.Errorf("%+v", p)
	}
}

func TestReadIdeaNeedsADate(t *testing.T) {
	_, err := ReadIdea(fstest.MapFS{"soup/x/caption.md": {}}, "soup", time.UTC)
	if err == nil || !strings.Contains(err.Error(), "date") {
		t.Fatal(err)
	}
}

func TestReadIdeaForYouTube(t *testing.T) {
	_, got := readTestIdea(t, "2027-01-15-spring-menu", map[string]string{"youtube/caption.md": "Title: \"Our spring menu\"\n\n> Come and see", "youtube/film.mp4": "", "youtube/cover.jpg": ""})
	if p := got["yt"]; p.Title != "Our spring menu" || p.Text != "Come and see" || len(p.Files) != 1 || p.Cover == "" || p.Kind != "post" {
		t.Errorf("%+v", p)
	}
	_, got = readTestIdea(t, "2027-01-15-spring-menu", map[string]string{"youtube/caption.md": "> Come and see", "youtube/film.mp4": ""})
	if p := got["yt"]; p.Title != "spring menu" {
		t.Errorf("without a title of its own: %q", p.Title)
	}
}

func TestTitleWithoutQuotes(t *testing.T) {
	for in, want := range map[string]string{"Title: Our menu": "Our menu", "**Title:** Our menu": "Our menu", "- Title: “Our menu”": "Our menu", "The Title: of it all": "spring", "> Title: in the post": "spring"} {
		_, got := readTestIdea(t, "2027-01-15-spring", map[string]string{"youtube/caption.md": in + "\n\n> Come", "youtube/film.mp4": ""})
		if got["yt"].Title != want {
			t.Errorf("%q: got %q, want %q", in, got["yt"].Title, want)
		}
	}
}
