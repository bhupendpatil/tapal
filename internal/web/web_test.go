package web

import (
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

func TestOtherSitesCannotChangeAnything(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", ""), "Sec-Fetch-Site", "cross-site"), 403, "")
	c.want(c.do("GET", "/state", ""), 200, `"posts":[]`)
}

func TestPosts(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "</script><b>hi", "")), 200, `"status":"scheduled"`)
	if page := c.do("GET", "/", "").Body.String(); strings.Contains(page, "</script><b>") || !strings.Contains(page, `\u003c/script\u003e`) {
		t.Fatal("post text was not escaped inside the page")
	}
	c.want(c.do("POST", "/posts", postJSON(-time.Hour, "hi", "")), 400, "already passed")
	c.want(c.do("POST", "/posts", postJSON(-time.Second, "hi", "")), 400, "already passed")
	c.want(c.do("POST", "/posts/1/comment", `{"account":"fb","there":true}`), 409, "add it on the platform yourself")
	c.want(c.do("POST", "/posts", postJSON(-time.Hour, "hi", `,"now":true`)), 200, "")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, " ", "")), 400, "nothing to post")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", `,"media":[99]`)), 400, "missing")
	c.want(c.do("POST", "/posts", "{"), 400, "could not read")
	c.want(c.do("DELETE", "/posts/1", ""), 200, "")
	c.want(c.do("DELETE", "/posts/1", ""), 409, "no longer exists")
	c.want(c.do("POST", "/posts/2/resolve", "{}"), 400, "Say whether")
}

func TestAltTextLimit(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "x", `,"acc":["fb"],"alt":{"1":"`+strings.Repeat("é", 1000)+`"}`)), 200, "")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "x", `,"acc":["fb"],"alt":{"1":"`+strings.Repeat("é", 1001)+`"}`)), 400, "at most 1,000")
}

func TestSettings(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata"}`), 401, "")
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("GET", "/state", ""), 200, `"zone":""`)
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata","usual":{"ig":"19:30","nobody":"10:00"}}`), 200, `"name":"@me","usual":"19:30"`)
	c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"fb":"13:35"}}`), 200, `"usual":"19:30"`)
	c.want(c.do("GET", "/state", ""), 200, `"zone":"Europe/London"`)
	for _, zone := range []string{"", "Local", "Nowhere", "../etc/passwd"} {
		c.want(c.do("POST", "/settings", `{"zone":"`+zone+`"}`), 400, "time zone")
	}
	for _, at := range []string{"25:00", "9:00", "noon", "19:30:00"} {
		c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"ig":"`+at+`"}}`), 400, "19:30")
	}
	if err := store.AddAccounts(w.Store); err != nil { // as at every start
		t.Fatal(err)
	}
	c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"fb":""}}`), 200, `"usual":"19:30"`)
}

func TestLiveModeNeedsAConnection(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	vault, err := store.NewVault(store.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	connect := func(expires time.Time) {
		t.Helper()
		if err := w.Store.SaveLogin("li", post.Login{Token: "TOKEN", Expires: expires, ID: "urn:li:person:me", Name: "Maya"}, vault); err != nil {
			t.Fatal(err)
		}
	}
	w.Live = true
	c.login("correct horse")
	connect(time.Now().Add(time.Hour))
	body := strings.Replace(postJSON(time.Hour, "hi", ""), `"fb"`, `"li"`, 1)
	c.want(c.do("GET", "/state", ""), 200, `"live":true`)
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", "")), 400, "Facebook is not connected")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", `,"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", body), 200, "")
	connect(time.Now().Add(-time.Minute))
	c.want(c.do("POST", "/posts", body), 400, "login has ended")
}
