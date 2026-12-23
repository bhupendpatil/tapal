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
