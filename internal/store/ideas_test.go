package store

import (
	"strings"
	"testing"
)

func TestIdeaName(t *testing.T) {
	for in, want := range map[string]string{
		"": "Untitled idea", " \n x": "x", "One two\nthree": "One two",
		strings.Repeat("word ", 20): strings.TrimSpace(strings.Repeat("word ", 12)) + "…",
		strings.Repeat("é", 70):     strings.Repeat("é", 60) + "…",
	} {
		if got := ideaName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
