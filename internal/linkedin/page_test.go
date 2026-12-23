package linkedin

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

func pageRig(t *testing.T) (*testkit.Rig, *fakeLinkedIn) {
	r, f, p := liveRig(t)
	p.app = NewPage("id2", "s3cret2")
	p.app.API = f.URL
	r.S.Pub = schedule.Live{"lp": p}
	r.Must(r.Store.SaveLogin("lp", post.Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "urn:li:organization:5", Name: "Fern"}, p.vault))
	return r, f
}

func TestPagePosts(t *testing.T) {
	r, f := pageRig(t)
	got := r.Goes("lp", &post.Post{Text: "Hello", Comment: "Book here", Options: post.Options{Connections: true, NoReposts: true}})
	if got.Status != store.Published || got.Comment != store.Published {
		t.Fatalf("%+v", got)
	}
	if q := f.posts[0]; q["author"] != "urn:li:organization:5" || q["visibility"] != "PUBLIC" || q["isReshareDisabledByAuthor"] != true || f.comments[0]["actor"] != "urn:li:organization:5" {
		t.Fatalf("%v %v", q, f.comments)
	}

	a, b := r.Media("a.png", "image", pictures.PngFile(20, 10)), r.Media("b.png", "image", pictures.PngFile(10, 20))
	f.statuses = []string{"PROCESSING", "AVAILABLE", "AVAILABLE"}
	if got := r.Goes("lp", &post.Post{Text: "Two", Media: []int64{a, b}}); got.Status != store.Published || len(f.statuses) != 0 {
		t.Fatalf("%+v, left %v", got, f.statuses)
	}
	f.statuses = []string{"PROCESSING_FAILED"}
	if got := r.Goes("lp", &post.Post{Text: "Menu", Media: []int64{r.Media("c.pdf", "pdf", []byte("%PDF-1.4"))}, Options: post.Options{Title: "Menu"}}); got.Status != store.Failed || len(f.posts) != 2 {
		t.Fatalf("%+v", got)
	}
	f.on("/rest/images/urn:li:image:4", func() (int, string) { return 403, "{}" })
	f.on("/rest/images/urn:li:image:5", func() (int, string) { return 403, "{}" })
	looks := f.count("GET /rest/images")
	if got := r.Goes("lp", &post.Post{Text: "Content admin", Media: []int64{a, b}}); got.Status != store.Published || f.count("GET /rest/images") != looks+1 {
		t.Fatalf("someone who may not look at files: %+v", got)
	}
	f.on("/rest/posts", func() (int, string) { return 403, `{"message":"no role"}` })
	if got := r.Goes("lp", &post.Post{Text: "x"}); got.Status != store.Failed || !strings.Contains(got.Error, "admin of the Page") {
		t.Fatalf("%+v", got)
	}
}

// After an answer that got lost, Tapal looks on the Page. It never sends the post again by itself.
func TestPageLooksForAPost(t *testing.T) {
	for name, c := range map[string]struct {
		post   post.Post
		listed string // %d is when the post was sent
		found  bool
	}{
		"same words":       {post.Post{Text: "Soup (hot) #winter_menu"}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soup \\(hot\\) {hashtag|\\#|winter_menu}"}`, true},
		"other words":      {post.Post{Text: "Soup"}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soups"}`, false},
		"an older copy":    {post.Post{Text: "Soup"}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d000,"commentary":"Soup"}`, false},
		"failed later":     {post.Post{Text: "Soup"}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISH_FAILED","createdAt":%d,"commentary":"Soup"}`, false},
		"same file":        {post.Post{Media: []int64{1}}, `{"id":"urn:li:ugcPost:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"","content":{"media":{"id":"urn:li:image:1"}}}`, true},
		"another file":     {post.Post{Text: "Soup", Media: []int64{1}}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soup","content":{"media":{"id":"urn:li:image:11"}}}`, false},
		"nothing is there": {post.Post{Text: "Soup"}, ``, false},
	} {
		t.Run(name, func(t *testing.T) {
			r, f := pageRig(t)
			r.Media("a.png", "image", pictures.PngFile(20, 10))
			f.statuses = []string{"AVAILABLE"}
			f.on("/rest/posts", func() (int, string) {
				if len(f.posts) == 0 && f.count("GET /rest/posts") == 0 {
					return 503, "{}"
				}
				return 0, ""
			})
			if c.listed != "" {
				f.listed = fmt.Sprintf(c.listed, r.Clock.UnixMilli())
				if name == "an older copy" {
					f.listed = strings.Replace(f.listed, fmt.Sprint(r.Clock.UnixMilli())+"000", fmt.Sprint(r.Clock.Add(-time.Hour).UnixMilli()), 1)
				}
			}
			q := c.post
			if got := r.Goes("lp", &q); got.Status != store.Unknown {
				t.Fatalf("%+v", got)
			}
			r.Clock = r.Clock.Add(2 * time.Minute)
			r.Tick()
			got := r.Target("lp", q.ID)
			if c.found && (got.Status != store.Published || !strings.HasSuffix(got.URL, ":9/")) || !c.found && got.Status != store.Unknown {
				t.Fatalf("%+v", got)
			}
			if n := f.count("POST /rest/posts"); n != 1 || f.count("GET /rest/posts") != 1 {
				t.Fatal("sent", n, "times:", f.calls)
			}
		})
	}
}

func TestPageLogins(t *testing.T) {
	roles, status := "", 200
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/v2/accessToken" && (r.Header.Get("LinkedIn-Version") != version || r.Header.Get("Authorization") != "Bearer TOKEN") {
			t.Error("wrong headers on", r.URL)
		}
		switch r.URL.Path {
		case "/oauth/v2/accessToken":
			fmt.Fprint(rw, `{"access_token":"TOKEN","expires_in":5184000,"scope":"w_organization_social r_organization_social"}`)
		case "/rest/organizationAcls":
			rw.WriteHeader(status)
			fmt.Fprintf(rw, `{"elements":[%s]}`, roles)
		case "/rest/organizations/5":
			fmt.Fprint(rw, `{"localizedName":"Fern & Kiln"}`)
		default:
			http.Error(rw, "{}", 403)
		}
	}))
	defer fake.Close()
	app := NewPage("id", "s3cret")
	app.WWW, app.API = fake.URL, fake.URL
	if _, err := app.Finish(t.Context(), "back", "code"); err == nil || !strings.Contains(err.Error(), "any Page") {
		t.Fatal(err)
	}
	roles = `{"role":"ADMINISTRATOR","organization":"urn:li:organization:5"},{"role":"ANALYST","organization":"urn:li:organization:6"},
		{"role":"CONTENT_ADMINISTRATOR","organizationTarget":"urn:li:organization:7"},{"role":"CURATOR","organization":"urn:li:organization:5"}`
	got, err := app.Finish(t.Context(), "back", "code")
	if err != nil || len(got) != 2 || got[0].Name != "Fern & Kiln" || got[0].ID != "urn:li:organization:5" || got[1].Name != "Page 7" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := app.Check(t.Context(), got[0]); err != nil {
		t.Fatal(err)
	}
	if err := app.Check(t.Context(), post.Login{Token: "TOKEN", ID: "urn:li:organization:6", Name: "Other"}); err == nil || !strings.Contains(err.Error(), "may not post to Other") {
		t.Fatal(err)
	}
	status = 401
	if err := app.Check(t.Context(), got[0]); err != store.LoginEnded("LinkedIn") {
		t.Fatal(err)
	}
	app.needs = "w_organization_social_feed_x"
	if _, err := app.Finish(t.Context(), "back", "code"); err == nil || !strings.Contains(err.Error(), "no permission") {
		t.Fatal(err)
	}
}
