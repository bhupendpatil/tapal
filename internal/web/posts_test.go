package web

import (
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/store"
)

func TestServerRefusesWhatThePlatformWould(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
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
	if _, err := w.Store.DB.Exec(`UPDATE targets SET status = 'published' WHERE account_id = 'x' AND post_id = 2`); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/posts", post(`,"id":2`)), 200, "")
	c.want(c.do("POST", "/posts", post(`,"id":1`)), 400, "too long for X.")
}
