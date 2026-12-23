package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// fakeX is an app that needs no platform.
type fakeX struct {
	back   string // where the last Finish said that the user came back to
	id     string
	err    error
	asked  int
	checks int
}

func (f *fakeX) LoginURL(back, state string) string {
	return "https://x.example/authorize?" + url.Values{"redirect_uri": {back}, "state": {state}}.Encode()
}

func (f *fakeX) Finish(_ context.Context, back, code string) ([]post.Login, error) {
	f.asked++
	f.back = back
	if f.err != nil {
		return nil, f.err
	}
	if code != "good" {
		return nil, errors.New("bad code")
	}
	return []post.Login{{Token: "hush-hush", ID: f.id, Name: "@fern", Expires: time.Now().Add(180 * 24 * time.Hour)}}, nil
}

func (f *fakeX) Check(context.Context, post.Login) error { f.checks++; return nil }

func newXClient(t *testing.T) (*client, *Web, *fakeX, func(host string) *httptest.ResponseRecorder) {
	t.Helper()
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	app := &fakeX{id: "17"}
	w.X, w.Base = app, "http://localhost:8080"
	return c, w, app, func(host string) *httptest.ResponseRecorder {
		return c.do("POST", "http://"+host+"/connect/x", "")
	}
}

func TestConnectXAddress(t *testing.T) {
	c, w, app, start := newXClient(t)
	c.login("correct horse")
	const here = "http://127.0.0.1:8080"
	for _, x := range []struct{ base, host, back, refused string }{
		{base: "https://tapal.example.net", host: "tapal.example.net", back: "https://tapal.example.net"},
		{base: "https://tapal.example.net", host: "192.168.1.20:8080", refused: "Open Tapal at https://tapal.example.net to connect X"},
		{base: "http://localhost:8080", host: "127.0.0.1:8080", back: here},
		{base: "http://127.0.0.1:8080", host: "127.0.0.1:8080", back: here},
		{base: "http://[::1]:8080", host: "127.0.0.1:8080", back: here},
		{base: "http://localhost", host: "127.0.0.1", back: "http://127.0.0.1"},
		{base: "http://localhost:8080", host: "localhost:8080", refused: "Open Tapal at " + here + " to connect X"}, // logged in on another address
		{base: "http://localhost:8080", host: "[::1]:8080", refused: "Open Tapal at " + here},
		{base: "http://localhost:8080", host: "127.0.0.1:9090", refused: "Open Tapal at " + here},
		{base: "http://localhost:8080", host: "192.168.1.20:8080", refused: "needs an https:// address"},
		{base: "http://192.168.1.20:8080", host: "192.168.1.20:8080", refused: "needs an https:// address"},
		{base: "http://192.168.1.20:8080", host: "127.0.0.1:8080", refused: "needs an https:// address"},
		{base: "http://localhost.evil.example:8080", host: "localhost.evil.example:8080", refused: "needs an https:// address"},
	} {
		w.Base, w.try = x.base, loginTry{}
		rec := start(x.host)
		if x.refused != "" {
			c.want(rec, 400, x.refused)
			if w.try.state != "" {
				t.Fatal("started a login that was refused:", x)
			}
			continue
		}
		c.want(rec, 200, `"paste":false`)
		var got struct{ URL string }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(got.URL)
		if to := u.Query().Get("redirect_uri"); to != x.back+"/connect/x" {
			t.Fatalf("%s sends back to %s", x.base, to)
		}
		// X compares the address again when it gets the code.
		c.do("GET", "http://"+x.host+"/connect/x?code=good&state="+w.try.state, "")
		if app.back != x.back+"/connect/x" {
			t.Fatalf("%s finished with %s", x.base, app.back)
		}
	}
	// The other platforms keep their own rule.
	w.Base = "http://localhost:8080"
	if back, _ := w.back(w.profile()); back != "http://localhost:8080/connect/linkedin" {
		t.Fatal(back)
	}
}

func TestConnectX(t *testing.T) {
	c, w, app, start := newXClient(t)
	const host = "127.0.0.1:8080"
	back := func(query, want string) {
		t.Helper()
		if rec := c.do("GET", "http://"+host+"/connect/x?"+query, ""); rec.Header().Get("Location") != "/?x="+want {
			t.Fatalf("got %d %q, want %s", rec.Code, rec.Header().Get("Location"), want)
		}
	}
	state := func() string {
		t.Helper()
		c.want(start(host), 200, "x.example")
		return "state=" + w.try.state
	}
	c.want(start(host), 401, "")
	c.want(c.do("GET", "/connect/x?code=good", ""), 401, "")
	c.want(c.do("DELETE", "/connect/x", ""), 401, "")
	c.login("correct horse")
	w.X = nil
	c.want(start(host), 400, "X_CLIENT_ID and X_CLIENT_SECRET")
	back("code=good&state=", "expired")
	w.X = app
	vault := w.Vault
	w.Vault = nil
	c.want(start(host), 400, "tapal key")
	w.Vault = vault
	c.want(c.do("POST", "http://"+host+"/connect/x", "", "Origin", "http://localhost:8080"), 403, "") // another address is another website
	c.want(c.do("POST", "/check", ""), 200, "redirect URL: http://127.0.0.1:8080/connect/x")
	w.Base = "http://192.168.1.20:8080"
	c.want(c.do("POST", "/check", ""), 200, "X needs an https:// address")
	w.Base = "http://localhost:8080"

	back("code=good&state=", "expired") // nothing was started
	s := state()
	back("code=good&state=guess", "expired")
	old := c.cookie
	c.login("correct horse")
	back("code=good&"+s, "expired") // started in another session
	c.cookie = old
	w.try.until = time.Now().Add(-time.Second)
	back("code=good&"+s, "expired")
	s = state()
	w.try.account = "th"
	back("code=good&"+s, "expired") // started on another platform
	s = state()
	back("error=access_denied&"+s, "cancelled")
	if app.asked != 0 {
		t.Fatal("asked X without a login that was started here")
	}
	back("code=bad&"+state(), "failed")
	app.err = post.Rejected{Reason: "not every permission"}
	back("code=good&"+state(), "none")
	app.err = nil
	s = state()
	back("code=good&"+s, "connected")
	back("code=good&"+s, "expired") // works once

	rec := c.do("GET", "/state", "")
	c.want(rec, 200, `"name":"@fern"`)
	page, check := c.do("GET", "/", ""), c.do("POST", "/check", "")
	c.want(check, 200, "Connected as @fern, and the login works.")
	if strings.Contains(rec.Body.String()+page.Body.String()+check.Body.String(), "hush-hush") {
		t.Fatal("the login reached the browser")
	}
	var token []byte
	if err := w.Store.DB.QueryRow(`SELECT token FROM accounts WHERE id = 'x'`).Scan(&token); err != nil || len(token) == 0 || bytes.Contains(token, []byte("hush-hush")) {
		t.Fatal("the login is not locked", err)
	}
	w.CheckLogins(t.Context())
	if app.checks != 2 {
		t.Fatal("the daily look left X out:", app.checks)
	}

	app.id = "18"
	back("code=good&"+state(), "other")
	c.want(c.do("DELETE", "/connect/x", ""), 200, "")
	if on, err := w.isConnected("x"); on || err != nil {
		t.Fatal("still connected", err)
	}
	back("code=good&"+state(), "connected")
}

func TestConnectXOverTheLimit(t *testing.T) {
	c, w, _, start := newXClient(t)
	c.login("correct horse")
	for limit, code := range map[int64]int{9_999: 400, 10_000: 200} {
		if err := w.Store.SetCap(limit); err != nil {
			t.Fatal(err)
		}
		c.want(start("127.0.0.1:8080"), code, map[int]string{400: "over your monthly limit", 200: "authorize"}[code])
	}
}
