package linkedin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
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
	poll := &post.Poll{Question: "Tea?", Choices: []string{"Yes", "No"}, Days: 3}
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
		"same poll":        {post.Post{Options: post.Options{Poll: poll}}, `{"id":"urn:li:ugcPost:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"","content":{"poll":{"question":"Tea?"}}}`, true},
		"another poll":     {post.Post{Text: "Soup", Options: post.Options{Poll: poll}}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soup","content":{"poll":{"question":"Coffee?"}}}`, false},
		"same link":        {post.Post{Text: "Soup", Options: post.Options{Link: "https://a.example/x", Title: "Menu", Cover: 1}}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soup","content":{"article":{"source":"https://a.example/x","title":"Menu"}}}`, true},
		"link, other text": {post.Post{Text: "Soup", Options: post.Options{Link: "https://a.example/x", Title: "Menu"}}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Stew","content":{"article":{"source":"https://a.example/x","title":"Menu"}}}`, false},
		"link is missing":  {post.Post{Text: "Soup", Options: post.Options{Link: "https://a.example/x", Title: "Menu"}}, `{"id":"urn:li:share:9","lifecycleState":"PUBLISHED","createdAt":%d,"commentary":"Soup"}`, false},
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

func TestLinkCardsAndPolls(t *testing.T) {
	r, f := pageRig(t)
	content := func(want string) {
		t.Helper()
		var c any
		r.Must(json.Unmarshal([]byte(want), &c))
		if got := f.posts[len(f.posts)-1]["content"]; !reflect.DeepEqual(got, c) {
			t.Fatalf("got %v, want %v", got, c)
		}
	}
	link := post.Options{Link: "https://a.example/x_y?b=(1)", Title: " Our (new) menu "}
	if got := r.Goes("lp", &post.Post{Text: "Look", Options: link}); got.Status != store.Published {
		t.Fatalf("%+v", got)
	}
	content(`{"article":{"source":"https://a.example/x_y?b=(1)","title":"Our (new) menu"}}`)

	link.Cover = r.Media("c.png", "image", pictures.PngFile(20, 10))
	f.statuses = []string{"PROCESSING", "AVAILABLE"}
	if got := r.Goes("lp", &post.Post{Text: "Look", Options: link}); got.Status != store.Published || len(f.statuses) != 0 || !strings.HasPrefix(string(f.files[0]), "\xff\xd8") {
		t.Fatalf("%+v, left %v", got, f.statuses)
	}
	content(`{"article":{"source":"https://a.example/x_y?b=(1)","title":"Our (new) menu","thumbnail":"urn:li:image:1"}}`)

	f.statuses = []string{"PROCESSING_FAILED"}
	if got := r.Goes("lp", &post.Post{Text: "Look", Options: link}); got.Status != store.Failed || !strings.Contains(got.Error, "picture") || len(f.posts) != 2 {
		t.Fatalf("a picture that LinkedIn refuses: %+v", got)
	}
	f.on("/up", func() (int, string) { return 400, "" })
	if got := r.Goes("lp", &post.Post{Text: "Look", Options: link}); got.Status != store.Scheduled || len(f.posts) != 2 {
		t.Fatalf("the picture did not arrive: %+v", got)
	}

	for days, want := range map[int]string{1: "ONE_DAY", 3: "THREE_DAYS", 7: "SEVEN_DAYS", 14: "FOURTEEN_DAYS"} {
		if got := r.Goes("lp", &post.Post{Text: "Tell us", Options: post.Options{Poll: &post.Poll{Question: "Tea? ", Choices: []string{"Yes", " No (never)"}, Days: days}}}); got.Status != store.Published {
			t.Fatalf("%+v", got)
		}
		content(`{"poll":{"question":"Tea?","options":[{"text":"Yes"},{"text":"No (never)"}],"settings":{"duration":"` + want + `"}}}`)
	}

	r, f, _ = liveRig(t) // a profile may not ask whether the picture is ready
	link.Cover = r.Media("c.png", "image", pictures.PngFile(20, 10))
	if got := r.Goes("li", &post.Post{Text: "Look", Options: link}); got.Status != store.Published || f.count("GET /rest/images") != 0 {
		t.Fatalf("%+v", got)
	}
	content(`{"article":{"source":"https://a.example/x_y?b=(1)","title":"Our (new) menu","thumbnail":"urn:li:image:1"}}`)
}

func TestPageStats(t *testing.T) {
	r, f := pageRig(t)
	page := r.S.Pub.(schedule.Live)["lp"].(post.Measurer)
	job := post.Job{Account: "lp", RemoteID: "urn:li:share:77", Sent: &post.Sent{At: time.Now()}}
	f.stats = `{"share":"urn:li:share:77","totalShareStatistics":{"impressionCount":120,"likeCount":-1,"commentCount":3,"shareCount":2,"clickCount":9,"engagement":0.1}}`
	got, err := page.Stats(t.Context(), job)
	if want := (post.Stats{post.Views: 120, post.Likes: 0, post.Comments: 3, post.Shares: 2}); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	const ask = "GET /rest/organizationalEntityShareStatistics?q=organizationalEntity&organizationalEntity=urn%3Ali%3Aorganization%3A5&"
	if f.count(ask+"shares=List(urn%3Ali%3Ashare%3A77)") != 1 {
		t.Fatal(f.calls)
	}

	job.RemoteID = "urn:li:ugcPost:8"
	if got, err := page.Stats(t.Context(), job); err == nil {
		t.Fatal("the numbers of another post:", got)
	}
	f.stats = "" // nobody has seen it yet
	if got, err := page.Stats(t.Context(), job); err != nil || len(got) != 4 || got[post.Views] != 0 || f.count(ask+"ugcPosts=List(urn%3Ali%3AugcPost%3A8)") != 2 {
		t.Fatal(got, err, f.calls)
	}

	const path = "/rest/organizationalEntityShareStatistics"
	var no post.Rejected
	f.on(path, func() (int, string) { return 403, "{}" })
	if _, err := page.Stats(t.Context(), job); !errors.As(err, &no) || !strings.Contains(no.Reason, "super admin") {
		t.Fatal(err)
	}
	for _, status := range []int{429, 500} {
		f.on(path, func() (int, string) { return status, "{}" })
		if _, err := page.Stats(t.Context(), job); err == nil || errors.As(err, &no) || errors.Is(err, post.ErrNoStats) {
			t.Fatal(status, "may work later:", err)
		}
	}

	calls := len(f.calls)
	old, nameless := job, job
	old.Sent, nameless.RemoteID = &post.Sent{At: time.Now().AddDate(-1, 0, -1)}, ""
	for _, j := range []post.Job{old, nameless} {
		if _, err := page.Stats(t.Context(), j); err != post.ErrNoStats {
			t.Fatal(err)
		}
	}
	if len(f.calls) != calls {
		t.Fatal(f.calls[calls:])
	}
	_, f, profile := liveRig(t)
	if _, err := profile.Stats(t.Context(), post.Job{Account: "li", RemoteID: "urn:li:share:77", Sent: job.Sent}); err != post.ErrNoStats || len(f.calls) != 0 {
		t.Fatal(err, f.calls)
	}
}
