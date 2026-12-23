package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/meta"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

func TestConnectThreads(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	renewed, back := 0, ""
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/access_token":
			back = r.PostFormValue("redirect_uri")
			fmt.Fprint(rw, `{"access_token":"SHORT"}`)
		case "/access_token":
			fmt.Fprint(rw, `{"access_token":"LONG","expires_in":5184000}`)
		case "/refresh_access_token":
			renewed++
			fmt.Fprint(rw, `{"access_token":"LONGER","expires_in":5184000}`)
		case "/me":
			fmt.Fprint(rw, `{"id":"17","username":"fern"}`)
		default:
			http.Error(rw, "{}", 500)
		}
	}))
	defer fake.Close()
	const path = "/connect/threads"
	if rec := c.do("POST", path+"/paste", `{}`); rec.Code != 401 {
		t.Fatal("open without a login")
	}
	c.login("correct horse")
	w.Base = "http://localhost:8080"
	c.want(c.do("POST", path, ""), 400, "THREADS_APP_ID")
	c.want(c.do("POST", path+"/paste", `{"address":"https://tapal.example/connect/threads?code=x&state="}`), 200, `"expired"`)
	w.Threads = meta.NewThreads("77", "s3cret")
	w.Threads.API, w.Threads.Tokens.API = fake.URL, fake.URL
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	start := func(paste bool, to string) string {
		t.Helper()
		rec := c.do("POST", path, "")
		c.want(rec, 200, "")
		var got struct {
			URL   string
			Paste bool
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Paste != paste {
			t.Fatal(rec.Body, err)
		}
		u, _ := url.Parse(got.URL)
		if u.Query().Get("redirect_uri") != to {
			t.Fatal(got.URL)
		}
		return "?code=good&state=" + u.Query().Get("state")
	}
	paste := func(address string) *httptest.ResponseRecorder {
		return c.do("POST", path+"/paste", fmt.Sprintf(`{"address":%q}`, address))
	}
	// On localhost, the user carries the address over.
	const nowhere = "https://tapal.example/connect/threads"
	q := start(true, nowhere)
	for _, bad := range []string{"", "hello", "https://tapal.example/connect/threads", "https://evil.example/connect/threads" + q, "http://tapal.example/connect/threads" + q} {
		c.want(paste(bad), 400, "right address")
	}
	c.want(paste(nowhere+"?code=good&state=guess"), 200, `"expired"`)
	rec := paste(" " + nowhere + "/" + q + "#_ ")
	c.want(rec, 200, `"connected"`)
	if strings.Contains(rec.Body.String(), "LONG") || back != nowhere {
		t.Fatal("the login went to the browser, or the address differs:", back)
	}
	c.want(rec, 200, "@fern")
	c.want(paste(nowhere+q), 200, `"expired"`) // works once
	q = start(true, nowhere)
	c.want(paste(nowhere+"?error=access_denied&"+q[1:]), 200, `"cancelled"`)

	// With an address of its own, Tapal gets it from the browser.
	w.Base = "https://example.com"
	q = start(false, "https://example.com"+path)
	if rec := c.do("GET", path+q, ""); rec.Header().Get("Location") != "/?threads=connected" {
		t.Fatal(rec.Header())
	}

	// The daily look renews a login that is over a week old, and no other.
	login := func() post.Login {
		t.Helper()
		l, err := w.Store.Login("th", w.Vault)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	w.CheckLogins(t.Context())
	if renewed != 0 {
		t.Fatal("renewed a new login")
	}
	old := post.Login{Token: "LONG", ID: "17", Name: "@fern", Expires: time.Now().Add(20 * 24 * time.Hour)}
	if err := w.Store.SaveLogin("th", old, w.Vault); err != nil {
		t.Fatal(err)
	}
	old = login()
	w.CheckLogins(t.Context())
	if l := login(); renewed != 1 || l.Token != "LONGER" || time.Until(l.Expires) < 59*24*time.Hour || l.Name != "@fern" {
		t.Fatal(renewed, l)
	}
	// A renewal that comes too late never brings a login back.
	c.want(c.do("DELETE", path, ""), 200, "")
	if err := w.Store.RenewLogin("th", old, old, w.Vault); err != nil {
		t.Fatal(err)
	}
	if on, err := w.isConnected("th"); on || err != nil {
		t.Fatal("connected again", err)
	}
}
