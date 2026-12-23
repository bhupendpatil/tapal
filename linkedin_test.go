package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestConnectLinkedIn(t *testing.T) {
	c, w := newClient(t)
	if _, err := w.store.db.Exec(`INSERT INTO accounts (id, platform, name) VALUES ('li', 'li', 'Me')`); err != nil {
		t.Fatal(err)
	}
	w.base = "http://localhost:8080"
	person, scope, asked := "abc", "openid,profile,w_member_social", 0
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		asked++
		switch r.URL.Path {
		case "/oauth/v2/accessToken":
			if r.PostFormValue("code") != "good" || r.PostFormValue("client_secret") != "s3cret" || r.PostFormValue("redirect_uri") != "http://localhost:8080/connect/linkedin" {
				http.Error(rw, `{"error_description":"bad code"}`, 400)
				return
			}
			rw.Write([]byte(`{"access_token":"TOKEN","expires_in":5184000,"scope":"` + scope + `"}`))
		case "/v2/userinfo":
			if r.Header.Get("Authorization") != "Bearer TOKEN" {
				t.Error("no login sent")
			}
			rw.Write([]byte(`{"sub":"` + person + `","name":"Maya Rao"}`))
		}
	}))
	defer fake.Close()

	start := func(host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+host+connectPath, nil)
		if c.cookie != nil {
			r.AddCookie(c.cookie)
		}
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, r)
		return rec
	}
	back := func(query, want string) {
		t.Helper()
		if rec := c.do("GET", connectPath+"?"+query, ""); rec.Header().Get("Location") != "/?linkedin="+want {
			t.Fatalf("got %d %q, want %s", rec.Code, rec.Header().Get("Location"), want)
		}
	}
	state := func() string {
		t.Helper()
		rec := start("localhost:8080")
		c.want(rec, 200, "w_member_social")
		var in struct{ URL string }
		if err := readJSON(rec, httptest.NewRequest("POST", "/", rec.Body), &in); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(in.URL)
		if err != nil || strings.Contains(in.URL, "s3cret") {
			t.Fatal(in.URL, err)
		}
		return "state=" + u.Query().Get("state")
	}

	c.want(start("localhost:8080"), 401, "")
	c.want(c.do("GET", connectPath+"?code=good", ""), 401, "")
	c.login("correct horse")
	c.want(start("localhost:8080"), 400, "LINKEDIN_CLIENT_ID")
	w.linkedin = newLinkedIn("id", "s3cret")
	w.linkedin.www, w.linkedin.api = fake.URL, fake.URL
	c.want(start("localhost:8080"), 400, "tapal key")
	vault, err := newVault(newKey())
	if err != nil {
		t.Fatal(err)
	}
	w.vault = vault
	c.want(start("127.0.0.1:8080"), 400, "Open Tapal at http://localhost:8080")

	back("code=good&state=", "expired") // nothing was started
	state()
	back("code=good&state=guess", "expired")
	s := state()
	old := c.cookie
	c.login("correct horse")
	back("code=good&"+s, "expired") // started in another session
	c.cookie = old
	s = state()
	w.try.until = time.Now().Add(-time.Second)
	back("code=good&"+s, "expired")
	if asked != 0 {
		t.Fatal("asked LinkedIn without a login that was started here")
	}
	back("error=user_cancelled_authorize&"+state(), "cancelled")
	back("code=bad&"+state(), "failed")
	scope = "openid,profile"
	back("code=good&"+state(), "failed")
	scope = "openid,profile,w_member_social"
	s = state()
	back("code=good&"+s, "connected")
	back("code=good&"+s, "expired") // works once

	var token []byte
	var id string
	var expires int64
	read := func() {
		t.Helper()
		if err := w.store.db.QueryRow(`SELECT coalesce(token, ''), remote_id, expires_at FROM accounts WHERE id = 'li'`).Scan(&token, &id, &expires); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if days := time.Until(time.UnixMilli(expires)).Hours() / 24; id != "urn:li:person:abc" || days < 59 || days > 60 || bytes.Contains(token, []byte("TOKEN")) {
		t.Fatal(id, days, token)
	}
	if plain, err := vault.Open(nil, nil, token, []byte("li")); err != nil || string(plain) != "TOKEN" {
		t.Fatal(string(plain), err)
	}
	if _, err := vault.Open(nil, nil, token, []byte("lp")); err == nil {
		t.Fatal("a login can be moved to another account")
	}
	c.want(c.do("GET", "/state", ""), 200, `"name":"Maya Rao"`)
	if strings.Contains(c.do("GET", "/state", "").Body.String(), "TOKEN") {
		t.Fatal("the login reached the browser")
	}

	person = "someone-else"
	back("code=good&"+state(), "other")
	if read(); id != "urn:li:person:abc" {
		t.Fatal("someone else's login replaced the connected one")
	}
	c.want(c.do("DELETE", connectPath, ""), 200, `"expires":0`)
	if read(); len(token) != 0 || id != "" {
		t.Fatal("the login is still there")
	}
	back("code=good&"+state(), "connected")
}

func TestSecretKey(t *testing.T) {
	for _, bad := range []string{"", "abc", newKey()[2:], strings.Repeat("z", 64)} {
		if _, err := newVault(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}
