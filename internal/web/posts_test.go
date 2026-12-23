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

func TestServerChecksEveryPart(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	post := func(acc, more, rest string) string {
		return strings.Replace(postJSON(time.Hour, "first", `,"more":[`+more+`]`+rest), `"acc":["fb"]`, `"acc":["`+acc+`"]`, 1)
	}
	long := `{"text":"` + strings.Repeat("a", 510) + `"}`
	c.want(c.do("POST", "/posts", post("th", `{"text":"fine"},`+long, "")), 400, "Part 3: 10 characters too long for Threads.")
	c.want(c.do("POST", "/posts", post("th", `{"text":" "}`, "")), 400, "Part 2 is empty")
	c.want(c.do("POST", "/posts", post("th", `{"text":"x","media":[99]}`, "")), 400, "missing")
	c.want(c.do("POST", "/posts", post("th", strings.Repeat(`{"text":"x"},`, 24)+`{"text":"x"}`, "")), 400, "at most 25 parts")
	c.want(c.do("POST", "/posts", post("th", `{"text":" "}`, `,"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", post("fb", long, "")), 200, "") // Facebook gets only the first text
	c.want(c.do("POST", "/posts", post("th", `{"text":"second"}`, "")), 200, `"more":[{"text":"second","media":[]}]`)
}
