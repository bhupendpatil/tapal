//go:build !race

// The race detector makes everything many times slower, so speed is only measured without it.
package web

import (
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

func TestPageIsFastWithManyPosts(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	for i := range 1000 {
		if err := w.Store.SavePost(&post.Post{Date: time.Now().Add(time.Duration(i) * time.Hour), Text: strings.Repeat("words ", 30), Acc: []string{"fb", "x"}}, false); err != nil {
			t.Fatal(err)
		}
	}
	best := time.Hour // the best of a few, so a busy computer does not fail the test
	for range 5 {
		start := time.Now()
		c.want(c.do("GET", "/", ""), 200, "words")
		best = min(best, time.Since(start))
	}
	if best > 100*time.Millisecond {
		t.Fatalf("the page took %v, want under 100ms", best)
	}
}
