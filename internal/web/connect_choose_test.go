package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/linkedin"
	"github.com/bhupendpatil/tapal/internal/store"
)

func TestConnectLinkedInPage(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	pages := []string{"5"}
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oauth/v2/accessToken":
			if r.PostFormValue("client_id") != "id2" || r.PostFormValue("redirect_uri") != "http://example.com/connect/linkedin-page" {
				t.Error("wrong app or address:", r.PostForm)
			}
			fmt.Fprint(rw, `{"access_token":"TOKEN","expires_in":5184000,"scope":"w_organization_social"}`)
		case r.URL.Path == "/rest/organizationAcls":
			var all []string
			for _, p := range pages {
				all = append(all, `{"role":"ADMINISTRATOR","organization":"urn:li:organization:`+p+`"}`)
			}
			fmt.Fprintf(rw, `{"elements":[%s]}`, strings.Join(all, ","))
		default:
			fmt.Fprintf(rw, `{"localizedName":"Page of %s"}`, r.URL.Path[len("/rest/organizations/"):])
		}
	}))
	defer fake.Close()
	const path, choose = connectPath + "-page", connectPath + "-page/choose"
	if rec := c.do("POST", choose, `{}`); rec.Code != 401 {
		t.Fatal("open without a login")
	}
	c.login("correct horse")
	w.Base = "http://example.com" // what httptest calls itself
	c.want(c.do("POST", path, ""), 400, "LINKEDIN_PAGE_CLIENT_ID")
	w.LinkedInPage, w.LinkedIn = linkedin.NewPage("id2", "s3cret"), linkedin.New("id", "s3cret")
	w.LinkedInPage.WWW, w.LinkedInPage.API = fake.URL, fake.URL
	var err error
	if w.Vault, err = store.NewVault(store.NewKey()); err != nil {
		t.Fatal(err)
	}
	back := func(want string) {
		t.Helper()
		rec := c.do("POST", path, "")
		c.want(rec, 200, "w_organization_social")
		_, state, _ := strings.Cut(rec.Body.String(), "state=")
		if state, err = url.QueryUnescape(strings.TrimRight(state, "\"}\n")); err != nil {
			t.Fatal(err)
		}
		if rec := c.do("GET", connectPath+"?code=good&state="+state, ""); rec.Header().Get("Location") != "/?linkedin=expired" {
			t.Fatal("a login for the Page was taken for the profile:", rec.Header())
		}
		if rec := c.do("GET", path+"?code=good&state="+state, ""); rec.Header().Get("Location") != "/?linkedinPage="+want {
			t.Fatal(rec.Header().Get("Location"), "want", want)
		}
	}
	connected := func(want string) {
		t.Helper()
		var id string
		if err := w.Store.DB.QueryRow(`SELECT remote_id FROM accounts WHERE id = 'lp'`).Scan(&id); err != nil || id != want {
			t.Fatalf("connected to %q, want %q (%v)", id, want, err)
		}
	}
	c.want(c.do("POST", choose, `{}`), 400, "too long") // nothing was started
	back("connected")                                   // the only Page needs no question
	connected("urn:li:organization:5")

	pages = []string{"6", "5"}
	back("connected") // the same one again
	connected("urn:li:organization:5")
	pages = []string{"6"}
	back("other")
	pages = nil
	back("none")
	c.want(c.do("DELETE", path, ""), 200, "")
	connected("")

	pages = []string{"6", "7"}
	back("choose")
	connected("")
	rec := c.do("POST", choose, `{}`)
	c.want(rec, 200, `"pages":[{"id":"urn:li:organization:6","name":"Page of 6"}`)
	if strings.Contains(rec.Body.String(), "TOKEN") {
		t.Fatal("the login went to the browser")
	}
	old := c.cookie
	c.login("correct horse")
	c.want(c.do("POST", choose, `{"page":"urn:li:organization:7"}`), 400, "too long") // another browser
	c.cookie = old
	c.want(c.do("POST", choose, `{"page":"urn:li:organization:8"}`), 200, `"pages"`)
	c.want(c.do("POST", choose, `{"page":"urn:li:organization:7"}`), 200, "Page of 7")
	connected("urn:li:organization:7")
	c.want(c.do("POST", choose, `{"page":"urn:li:organization:6"}`), 400, "too long") // works once
	c.want(c.do("DELETE", path, ""), 200, "")
	back("choose")
	w.choice.until = time.Now()
	c.want(c.do("POST", choose, `{"page":"urn:li:organization:6"}`), 400, "too long")
}
