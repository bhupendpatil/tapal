package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/facebook"
	"github.com/bhupendpatil/tapal/internal/store"
)

func TestConnectFacebook(t *testing.T) {
	c, w := newClient(t)
	const path = "/connect/facebook"
	pages, status := `{"id":"5","name":"Fern & Kiln","access_token":"PAGE-TOKEN","tasks":["CREATE_CONTENT"]}`, 200
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(status)
		switch {
		case status != 200:
			fmt.Fprint(rw, `{"error":{"code":190,"message":"SYSTEM-TOKEN is over"}}`)
		case r.URL.Path == "/debug_token":
			fmt.Fprint(rw, `{"data":{"expires_at":0}}`)
		default:
			fmt.Fprintf(rw, `{"data":[%s]}`, pages)
		}
	}))
	defer fake.Close()
	if rec := c.do("POST", path, `{}`); rec.Code != 401 {
		t.Fatal("open without a login:", rec.Code)
	}
	c.login("correct horse")
	c.want(c.do("POST", path, `{}`), 400, "FACEBOOK_APP_ID")
	w.Facebook = facebook.New("77", "SYSTEM-TOKEN")
	w.Facebook.API = fake.URL
	c.want(c.do("POST", path, `{}`), 400, "tapal key")
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	connected := func(want string) {
		t.Helper()
		var id string
		var token []byte
		if err := w.Store.DB.QueryRow(`SELECT remote_id, coalesce(token, '') FROM accounts WHERE id = 'fb'`).Scan(&id, &token); err != nil || id != want || strings.Contains(string(token), "TOKEN") {
			t.Fatalf("connected to %q, want %q (%v)", id, want, err)
		}
	}
	rec := c.do("POST", path, `{}`) // the only Page needs no question
	c.want(rec, 200, `Fern \u0026 Kiln`)
	if strings.Contains(rec.Body.String(), "TOKEN") {
		t.Fatal("the token went to the browser")
	}
	connected("5")

	pages += `,{"id":"6","name":"Other","access_token":"OTHER-TOKEN","tasks":["CREATE_CONTENT"]}`
	c.want(c.do("POST", path, `{"page":"6"}`), 400, "Disconnect it first")
	connected("5")
	c.want(c.do("DELETE", path, ""), 200, "")
	connected("")
	rec = c.do("POST", path, `{}`)
	c.want(rec, 200, `"pages":[{"id":"5"`)
	if strings.Contains(rec.Body.String(), "TOKEN") {
		t.Fatal("the token went to the browser")
	}
	connected("")
	c.want(c.do("POST", path, `{"page":"6"}`), 200, "")
	connected("6")
	status = 400
	rec = c.do("POST", path, `{}`)
	c.want(rec, 400, "Make a new one")
}

func TestConnectInstagram(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	const path = "/connect/instagram"
	accounts := `{"tasks":["CREATE_CONTENT"],"instagram_business_account":{"id":"17","username":"fern"}}`
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debug_token" {
			fmt.Fprint(rw, `{"data":{"expires_at":0}}`)
			return
		}
		fmt.Fprintf(rw, `{"data":[%s]}`, accounts)
	}))
	defer fake.Close()
	if rec := c.do("POST", path, `{}`); rec.Code != 401 {
		t.Fatal("open without a login:", rec.Code)
	}
	c.login("correct horse")
	w.Facebook = facebook.New("77", "SYSTEM-TOKEN")
	w.Facebook.API = fake.URL
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	connected := func(want string) {
		t.Helper()
		var ig, fb string
		if err := w.Store.DB.QueryRow(`SELECT (SELECT remote_id FROM accounts WHERE id = 'ig'), (SELECT remote_id FROM accounts WHERE id = 'fb')`).Scan(&ig, &fb); err != nil || ig != want || fb != "" {
			t.Fatalf("connected to %q and %q, want %q (%v)", ig, fb, want, err)
		}
	}
	rec := c.do("POST", path, `{}`)
	c.want(rec, 200, "@fern")
	if strings.Contains(rec.Body.String(), "TOKEN") {
		t.Fatal("the token went to the browser")
	}
	connected("17")
	accounts = strings.ReplaceAll(accounts, "17", "18") + "," + accounts
	c.want(c.do("POST", path, `{"page":"18"}`), 400, "Another account is connected")
	c.want(c.do("DELETE", path, ""), 200, "")
	c.want(c.do("POST", path, `{}`), 200, `"pages":[{"id":"18","name":"@fern"}`)
	connected("")
}
