package web

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Older browsers get the light colours from a second list, which must stay the same as the first.
func TestOlderBrowsersGetTheLightColours(t *testing.T) {
	b, err := os.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css, old, ok := strings.Cut(string(b), "@supports not (color: light-dark(")
	if !ok {
		t.Fatal("older browsers have no colours")
	}
	first, _, _ := strings.Cut(css, "\n}\n")
	colours := regexp.MustCompile(`(--[\w-]+): light-dark\(([^,]+),`).FindAllStringSubmatch(first, -1)
	if len(colours) < 10 {
		t.Fatal("found only", len(colours), "colours")
	}
	for _, c := range colours {
		if !strings.Contains(old, c[1]+": "+c[2]+";") {
			t.Errorf("%s is not %s for older browsers", c[1], c[2])
		}
	}
}
