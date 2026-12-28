package media

import (
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
)

func TestExtras(t *testing.T) {
	type o = post.Options
	names := func(n int) []string { return strings.Split(strings.Repeat("fern ", n)[:5*n-1], " ") }
	poll := func(question string, days int, choices ...string) o {
		return o{Poll: &post.Poll{Question: question, Days: days, Choices: choices}}
	}
	pic := []post.File{{Kind: "image", Ext: ".jpg", Path: "gone"}}
	for _, c := range []struct {
		on, text string
		o        o
		files    []post.File
		want     string
	}{
		{"fb", "x", o{Link: "https://example.com/a?b=c"}, nil, ""},
		{"fb", "x", o{Link: "example.com"}, nil, "whole web address"},
		{"fb", "x", o{Link: "javascript:alert(1)"}, nil, "whole web address"},
		{"fb", "x", o{Link: "https://fern@example.com"}, nil, "whole web address"},
		{"fb", "x", o{Link: "https://example.com"}, pic, "either files or a link"},
		{"th", "x", o{Link: "nonsense"}, nil, ""}, // not used there
		{"li", "x", o{Link: "https://example.com"}, nil, "needs a title for the link"},
		{"lp", "x", o{Link: "https://example.com", Title: "Our shop"}, nil, ""},
		{"li", "x", o{Link: "https://example.com", Title: "T", Poll: &post.Poll{}}, nil, "either a poll or a link"},
		{"th", "Tea?", poll("", 0, "Yes", "No"), nil, ""},
		{"th", " ", poll("", 0, "Yes", "No"), nil, "Write the question"},
		{"th", "Tea?", poll("", 0, "Yes"), nil, "2 to 4 choices"},
		{"th", "Tea?", poll("", 0, "Yes", " yes "), nil, "are the same"},
		{"th", "Tea?", poll("", 0, "Yes", ""), nil, "is empty"},
		{"th", "Tea?", poll("", 0, "Yes", strings.Repeat("é", 26)), nil, "at most 25"},
		{"th", "Tea?", poll("", 0, "Yes", "No"), pic, "only without files"},
		{"li", "x", poll("Tea?", 3, "Yes", strings.Repeat("é", 30)), nil, ""},
		{"li", "x", poll("", 3, "Yes", "No"), nil, "needs a question"},
		{"li", "x", poll(strings.Repeat("a", 141), 3, "Yes", "No"), nil, "at most 140"},
		{"li", "x", poll("Tea?", 2, "Yes", "No"), nil, "how long"},
		{"fb", "x", poll("Tea?", 1, "Yes", "No"), nil, "only on Threads and LinkedIn"},
		{"ig", "x", o{Collaborators: names(4)}, pic, "at most 3"},
		{"ig", "x", o{Collaborators: names(1), Kind: "story"}, pic, "cannot have collaborators"},
		{"ig", "x", o{People: names(21)}, pic, "at most 20"},
		{"ig", "x", o{People: []string{"@fern"}}, pic, "not an Instagram name"},
		{"fb", "x", o{People: []string{"@fern"}}, nil, ""},
	} {
		got := extras(c.on, c.o, c.text, c.files)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s %+v: got %q, want %q", c.on, c.o, got, c.want)
		}
	}
}

func TestExtrasCountLikeThePlatform(t *testing.T) {
	poll := post.Options{Poll: &post.Poll{Question: "?", Choices: []string{"हाँ, ज़रूर आऊँगा", "No"}, Days: 1}}
	if extras("th", poll, "Coming?", nil) == "" || extras("li", poll, "", nil) != "" {
		t.Error("Threads counts bytes, LinkedIn characters")
	}
	link := post.Options{Link: "https://example.com", Title: strings.Repeat("a", 400)}
	if extras("li", link, "", nil) == "" || extras("fb", link, "", nil) != "" {
		t.Error("only LinkedIn has a limit for the title of a link")
	}
}
