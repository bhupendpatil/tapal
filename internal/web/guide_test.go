package web

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestGuide(t *testing.T) {
	c, w := newClient(t)
	text, err := os.ReadFile("../../GUIDE.md")
	if err != nil {
		t.Fatal(err)
	}
	w.Guide = string(text)
	c.h = w.Handler()
	rec := c.do("GET", "/guide", "") // open without a login, because it helps with a forgotten password
	c.want(rec, 200, `<h1 id="using-tapal">`)
	page := rec.Body.String()
	for _, m := range regexp.MustCompile(`href="#([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(page, `id="`+m[1]+`"`) {
			t.Errorf("a link goes to #%s, which is not there", m[1])
		}
	}
	if n := strings.Count(page, `href="http`); n == 0 || n != strings.Count(page, `<a target="_blank" rel="noopener" href="http`) {
		t.Error("a link to another site does not open outside Tapal")
	}
	words := regexp.MustCompile(`(?s)<pre.*?</pre>`).ReplaceAllString(page, "")
	for _, left := range []string{"**", "`", "](", "{{", "\n|", "<p>-"} {
		if strings.Contains(words, left) {
			t.Errorf("%q was not turned into HTML", left)
		}
	}
	for _, tag := range []string{"ul", "ol", "table", "pre", "p"} {
		if a, b := len(regexp.MustCompile(`<`+tag+`[ >]`).FindAllString(page, -1)), strings.Count(page, "</"+tag+">"); a != b || a == 0 {
			t.Errorf("%d <%s> but %d closed", a, tag, b)
		}
	}
	if got, want := guideHTML("a <script> **b**"), "<p>a &lt;script&gt; <strong>b</strong></p>\n"; got != want {
		t.Errorf("got %q", got)
	}
}
