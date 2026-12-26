package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/linkedin"
	"github.com/bhupendpatil/tapal/internal/meta"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

func TestSetupCheck(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	status, asked := 200, ""
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		asked += r.Method + r.URL.Path + " "
		if r.URL.Path == "/v2/userinfo" && r.Header.Get("Authorization") != "Bearer LI-TOKEN" || r.URL.Path == "/5" && r.URL.Query().Get("access_token") != "FB-TOKEN" {
			t.Error("wrong login")
		}
		rw.WriteHeader(status)
		if status == 401 {
			fmt.Fprint(rw, `{"error":{"code":190,"message":"FB-TOKEN is over"}}`)
			return
		}
		fmt.Fprint(rw, `{"id":"5","sub":"me","name":"Maya"}`)
	}))
	defer fake.Close()
	if rec := c.do("POST", "/check", ""); rec.Code != 401 {
		t.Fatal("open without a login:", rec.Code)
	}
	c.login("correct horse")
	check := func(want ...string) {
		t.Helper()
		rec := c.do("POST", "/check", "")
		for _, s := range want {
			c.want(rec, 200, s)
		}
		if strings.Contains(rec.Body.String(), "TOKEN is") || strings.Contains(rec.Body.String(), "I-TOKEN") {
			t.Fatal("a token went to the browser")
		}
	}
	check(`"Facebook Page","state":"off"`, `"LinkedIn profile","state":"off"`, `"Alerts","state":"off"`)

	w.Facebook, w.LinkedIn = meta.New("77", "SYSTEM"), linkedin.New("id", "s3cret")
	w.Facebook.API, w.LinkedIn.API, w.Base = fake.URL, fake.URL, "http://localhost:8080"
	check("tapal key")
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	check("choose Connect Facebook", "http://localhost:8080/connect/linkedin")
	w.CheckLogins(t.Context())
	if asked != "" {
		t.Fatal("asked without a login:", asked)
	}

	ends := time.Now().Add(30 * 24 * time.Hour)
	for acc, l := range map[string]post.Login{"fb": {Token: "FB-TOKEN", ID: "5", Name: "Fern", Expires: post.Never}, "li": {Token: "LI-TOKEN", ID: "me", Name: "Maya", Expires: ends}} {
		if err := w.Store.SaveLogin(acc, l, w.Vault); err != nil {
			t.Fatal(err)
		}
	}
	var sent string
	w.Alert = func(_ context.Context, text string) error { sent = text; return nil }
	check(`Connected as Fern, and the login works."`, "Connected as Maya, and the login works. It ends on "+ends.Format("2 January 2006"), `"Alerts","state":"ok"`)
	if asked != "GET/5 GET/v2/userinfo " || !strings.Contains(sent, "test") {
		t.Fatal(asked, sent)
	}
	w.Alert = func(context.Context, string) error { return errors.New("the alert address answered 404") }
	check(`"Alerts","state":"fix"`, "404")

	over := func(want int) {
		t.Helper()
		var n int
		if err := w.Store.DB.QueryRow(`SELECT count(*) FROM accounts WHERE token IS NOT NULL AND expires_at <= ?`, time.Now().UnixMilli()).Scan(&n); err != nil || n != want {
			t.Fatalf("%d logins have ended, want %d (%v)", n, want, err)
		}
	}
	status = 500 // trouble there says nothing about the login
	check("Facebook gave no clear answer", "LinkedIn gave no clear answer")
	over(0)
	status = 401
	w.CheckLogins(t.Context())
	over(2)
	check("Your Facebook login has ended", "Your LinkedIn login has ended")

	check(`"Public address","state":"off"`)
	files := httptest.NewServer(http.NotFoundHandler())
	defer files.Close()
	if w.Links, err = public.New("https://" + files.Listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	check(`"Public address","state":"fix"`, "could not open")
	w.Facebook = nil
	check("META_APP_ID and META_SYSTEM_USER_TOKEN are missing")
}

// With a public address of its own, Tapal hands out the files that are being fetched under /files, and nothing else.
func TestFilesWithoutSecondAddress(t *testing.T) {
	links, err := public.New("https://tapal.example/files")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.jpg")
	if err := os.WriteFile(path, []byte("the picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := (&Web{Links: links}).Handler()
	get := func(to string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", to, nil))
		return rec
	}
	address, remove := links.Share(path)
	if rec := get(address); rec.Code != 200 || rec.Body.String() != "the picture" {
		t.Error(rec.Code, rec.Body)
	}
	for _, to := range []string{"/files/a.jpg", "/files/login", "/files/state"} { // Check takes a login page there for the whole of Tapal
		if rec := get(to); rec.Code != 404 {
			t.Errorf("%s: %d", to, rec.Code)
		}
	}
	remove()
	if rec := get(address); rec.Code != 404 {
		t.Error("still there afterwards", rec.Code)
	}
}
