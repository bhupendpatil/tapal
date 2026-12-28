package meta

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

// fakeThreads makes containers 101, 102 and so on. Publishing one twice gives the same post, as Threads promises.
type fakeThreads struct {
	*httptest.Server
	t      *testing.T
	links  *public.Links
	made   []map[string]string
	shared []string
	asked  []string
	out    map[string]int // how often each container was published
	status []string       // of containers that are not out, one for each look; the last one stays
	fail   map[string]func() (int, string)
}

func (f *fakeThreads) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.asked = append(f.asked, r.Method+" "+r.URL.Path)
	r.ParseForm()
	if r.Form.Get("access_token") != "TH-TOKEN" || r.Method != "GET" && r.URL.RawQuery != "" {
		f.t.Error("wrong token, or a token in the address")
	}
	answer := func(status int, text string) {
		rw.WriteHeader(status)
		fmt.Fprint(rw, text)
	}
	if fail := f.fail[r.Method+" "+r.URL.Path]; fail != nil {
		if status, text := fail(); status != 0 {
			answer(status, text)
			return
		}
	}
	id := strings.TrimPrefix(r.URL.Path, "/")
	switch r.Method + " " + r.URL.Path {
	case "POST /17/threads":
		q := map[string]string{}
		for k, v := range r.PostForm {
			q[k] = v[0]
		}
		delete(q, "access_token")
		for _, k := range []string{"image_url", "video_url"} {
			if q[k] == "" {
				continue
			}
			f.shared = append(f.shared, q[k])
			rec := httptest.NewRecorder()
			f.links.ServeHTTP(rec, httptest.NewRequest("GET", q[k], nil))
			if rec.Code != 200 || rec.Body.Len() == 0 {
				f.t.Errorf("%s is not public: %d", k, rec.Code)
			}
			q[k] = "FILE"
		}
		f.made = append(f.made, q)
		answer(200, fmt.Sprintf(`{"id":"%d"}`, 100+len(f.made)))
	case "POST /17/threads_publish":
		c := r.Form.Get("creation_id")
		f.out[c]++
		answer(200, `{"id":"9`+c+`"}`)
	default:
		if strings.HasPrefix(id, "9") && r.Form.Get("fields") == "permalink" {
			answer(200, `{"permalink":"https://www.threads.com/@fern/post/`+id+`"}`)
			return
		}
		if r.Method != "GET" || r.Form.Get("fields") != "status,error_message" {
			f.t.Error("unexpected", r.Method, r.URL)
		}
		if f.out[id] > 0 {
			answer(200, `{"status":"PUBLISHED"}`)
			return
		}
		code, why, _ := strings.Cut(f.status[0], " ")
		if len(f.status) > 1 {
			f.status = f.status[1:]
		}
		answer(200, fmt.Sprintf(`{"status":%q,"error_message":%q}`, code, why))
	}
}

func threadsRig(t *testing.T) (*testkit.Rig, *fakeThreads) {
	r, dir := testkit.DataDir(t)
	r.Must(store.AddAccounts(r.Store))
	f := &fakeThreads{t: t, status: []string{"FINISHED"}, out: map[string]int{}, fail: map[string]func() (int, string){}}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	f.links, err = public.New("https://tapal.example:8443")
	r.Must(err)
	app := NewThreads("77", "s3cret")
	app.API = f.URL
	p := NewThreadsPublisher(app, r.Store, vault, f.links)
	still := func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	p.wait, p.now = still, func() time.Time { return r.Clock }
	r.S.Pub, r.S.MediaDir = schedule.Live{"th": p}, filepath.Join(dir, "media")
	r.Must(r.Store.SaveLogin("th", post.Login{Token: "TH-TOKEN", Expires: time.Now().Add(time.Hour), ID: "17", Name: "@fern"}, vault))
	return r, f
}

func TestThreadsPosts(t *testing.T) {
	r, f := threadsRig(t)
	a, film := r.Media("a.png", "image", pictures.PngFile(20, 20)), r.Media("d.mp4", "video", []byte("0123456789"))
	type q = map[string]string
	goes := func(p *post.Post, want ...q) {
		t.Helper()
		f.made, f.out = nil, map[string]int{}
		got := r.Goes("th", p)
		if len(p.More) > 0 { // its second part
			r.Clock = r.Clock.Add(time.Minute)
			r.Tick()
			got = r.Target("th", p.ID)
		}
		main := len(want) - len(p.More)
		if p.Comment != "" {
			main--
		}
		if got.Status != store.Published || got.URL != fmt.Sprintf("https://www.threads.com/@fern/post/9%d", 100+main) || got.Error != "" || p.Comment != "" && got.Comment != store.Published {
			t.Fatalf("%+v", got)
		}
		if fmt.Sprint(f.made) != fmt.Sprint(want) {
			t.Fatalf("got  %v\nwant %v", f.made, want)
		}
	}
	goes(&post.Post{Text: "Tea & cake", Comment: "Book here"}, q{"media_type": "TEXT", "text": "Tea & cake"}, q{"media_type": "TEXT", "text": "Book here", "reply_to_id": "9101"})
	all := post.Options{Topic: " Food ", Replies: "followers", AI: true, Paid: true, ReelsOnly: true}
	goes(&post.Post{Text: "One", Media: []int64{a}, Alt: map[int64]string{a: "A kettle"}, Options: all},
		q{"media_type": "IMAGE", "image_url": "FILE", "text": "One", "alt_text": "A kettle", "topic_tag": "Food", "reply_control": "followers_only", "is_made_with_ai": "true"})
	f.status = []string{"IN_PROGRESS", "FINISHED"}
	goes(&post.Post{Media: []int64{film}, Alt: map[int64]string{film: "Steam"}, Options: post.Options{Replies: "following"}},
		q{"media_type": "VIDEO", "video_url": "FILE", "alt_text": "Steam", "reply_control": "accounts_you_follow"})
	goes(&post.Post{Text: "Two", Media: []int64{a, film}, Alt: map[int64]string{film: "Steam"}, Options: post.Options{AI: true, Replies: "mentioned"}},
		q{"is_carousel_item": "true", "media_type": "IMAGE", "image_url": "FILE"},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "video_url": "FILE", "alt_text": "Steam"},
		q{"media_type": "CAROUSEL", "children": "101,102", "text": "Two", "is_made_with_ai": "true", "reply_control": "mentioned_only"})
	goes(&post.Post{Text: "Tea or coffee?", More: []post.Part{{Text: "Tell us why"}}, Options: post.Options{Topic: "Food", Replies: "followers", AI: true, Poll: &post.Poll{Choices: []string{" Tea & \"cake\" ", "कॉफ़ी", "Both"}}}},
		q{"media_type": "TEXT", "text": "Tea or coffee?", "topic_tag": "Food", "reply_control": "followers_only", "is_made_with_ai": "true",
			"poll_attachment": `{"option_a":"Tea \u0026 \"cake\"","option_b":"कॉफ़ी","option_c":"Both"}`},
		q{"media_type": "TEXT", "text": "Tell us why", "reply_to_id": "9101", "is_made_with_ai": "true"})
	for _, address := range f.shared {
		rec := httptest.NewRecorder()
		if f.links.ServeHTTP(rec, httptest.NewRequest("GET", address, nil)); rec.Code != 404 {
			t.Error("still public after posting")
		}
	}
	if len(f.shared) != 4 {
		t.Error(len(f.shared), "files were public")
	}
}

func TestThreadsProblems(t *testing.T) {
	why := func(code int) string { return fmt.Sprintf(`{"error":{"code":%d,"message":"for people"}}`, code) }
	for _, c := range []struct {
		where              string
		status             int
		answer, want, says string
	}{
		{"POST /17/threads", 400, why(100), store.Failed, "Threads refused this: for people"},
		{"POST /17/threads", 400, why(190), store.Failed, "Your Threads login has ended"},
		{"POST /17/threads", 403, why(10), store.Failed, "Connect it again"},
		{"POST /17/threads", 502, "", store.Scheduled, "did not work"},
		{"GET /101", 502, "", store.Scheduled, "did not work"},
		{"GET /101", 200, `{"status":"ERROR","error_message":"INVALID_FRAME_RATE"}`, store.Failed, "23 to 60"},
		{"GET /101", 200, `{"status":"ERROR","error_message":"FAILED_DOWNLOADING_VIDEO"}`, store.Scheduled, "public address of Tapal"},
		{"GET /101", 200, `{"status":"ERROR","error_message":"UNKNOWN"}`, store.Scheduled, "trouble"},
		{"GET /101", 200, `{"status":"ERROR"}`, store.Failed, "could not use"},
		{"POST /17/threads_publish", 400, why(4), store.Scheduled, "takes no more"},
		{"POST /17/threads_publish", 502, "", store.Unknown, "may or may not"},
	} {
		r, f := threadsRig(t)
		f.fail[c.where] = func() (int, string) { return c.status, c.answer }
		got := r.Goes("th", &post.Post{Text: "Hello"})
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "TOKEN") {
			t.Errorf("%s %s: %+v", c.where, c.answer, got)
		}
	}
}

func TestThreadsAfterALostAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		arrived bool // the post went out, and only the answer was lost
		sends   int
	}{"out": {true, 2}, "not out": {false, 2}} {
		r, f := threadsRig(t)
		lost := false
		f.fail["POST /17/threads_publish"] = func() (int, string) {
			if lost {
				return 0, ""
			}
			lost = true
			if c.arrived {
				f.out["101"]++
			}
			return 502, ""
		}
		p := &post.Post{Text: "Hello", Comment: "First"}
		if got := r.Goes("th", p); got.Status != store.Unknown {
			t.Fatalf("%s: %+v", name, got)
		}
		for range 8 {
			r.Clock = r.Clock.Add(time.Minute)
			r.Tick()
		}
		got := r.Target("th", p.ID)
		sends := 0
		for _, a := range f.asked {
			if a == "POST /17/threads_publish" {
				sends++
			}
		}
		// Two containers in all: the post and its reply. A second one for the post would be a second post.
		if got.Status != store.Published || got.URL != "https://www.threads.com/@fern/post/9101" || got.Comment != store.Published || len(f.made) != 2 || sends != c.sends+1 {
			t.Errorf("%s: %+v, %d containers, %d sends", name, got, len(f.made), sends)
		}
	}

	// It went out late. A refusal to name it must not look like a post that never went out, or the user posts it twice.
	r, f := threadsRig(t)
	lost, live := false, false
	f.fail["POST /17/threads_publish"] = func() (int, string) {
		if live {
			return 400, `{"error":{"code":100}}`
		}
		lost = true
		return 502, ""
	}
	f.fail["GET /101"] = func() (int, string) {
		if live {
			return 200, `{"status":"PUBLISHED"}`
		}
		return 0, ""
	}
	late := &post.Post{Text: "Hello"}
	r.Goes("th", late)
	for range 12 {
		live = live || lost && r.Target("th", late.ID).Status == store.Scheduled
		r.Clock = r.Clock.Add(time.Minute)
		r.Tick()
	}
	if got := r.Target("th", late.ID); !live || got.Status != store.Unknown {
		t.Errorf("out late: %v %+v", live, got)
	}

	// A reply finds out at once, because its container is not kept.
	for name, c := range map[string]struct {
		status  int
		arrived bool
		want    string
	}{"out": {502, true, store.Published}, "not known": {502, false, store.Unknown}, "refused": {400, false, store.Failed}} {
		r, f := threadsRig(t)
		f.fail["POST /17/threads_publish"] = func() (int, string) {
			if len(f.made) < 2 {
				return 0, ""
			}
			if c.arrived {
				f.out["102"]++
			}
			return c.status, `{"error":{"code":` + map[int]string{502: "2", 400: "100"}[c.status] + `}}`
		}
		if got := r.Goes("th", &post.Post{Text: "Hello", Comment: "First"}); got.Status != store.Published || got.Comment != c.want {
			t.Errorf("reply, %s: %+v", name, got)
		}
	}
	r, f = threadsRig(t)
	f.fail["GET /102"] = func() (int, string) { return 502, "" }
	if got := r.Goes("th", &post.Post{Text: "Hello", Comment: "First"}); got.Comment != store.Scheduled || !strings.Contains(got.CommentError, "Nothing was posted") {
		t.Errorf("a reply that was not sent yet: %+v", got)
	}
}

func TestThreadsLogin(t *testing.T) {
	scopes, grant, username := strings.Join(neededThreads, `","`), int64(0), "fern"
	var asked []string
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Form.Get("access_token"))
		has := func(k, want string) {
			if r.Form.Get(k) != want {
				t.Errorf("%s: %s is %q", r.URL.Path, k, r.Form.Get(k))
			}
		}
		switch r.URL.Path {
		case "/oauth/access_token":
			has("client_id", "77")
			has("client_secret", "s3cret")
			has("redirect_uri", "https://t.example/back")
			if r.Form.Get("code") != "good" || r.URL.RawQuery != "" {
				rw.WriteHeader(400)
				fmt.Fprint(rw, `{"error_type":"OAuthException","code":400,"error_message":"Invalid code"}`)
				return
			}
			fmt.Fprint(rw, `{"access_token":"SHORT","user_id":17841405793187218}`)
		case "/access_token":
			has("grant_type", "th_exchange_token")
			has("client_secret", "s3cret")
			fmt.Fprint(rw, `{"access_token":"LONG","expires_in":5184000}`)
		case "/refresh_access_token":
			has("grant_type", "th_refresh_token")
			fmt.Fprint(rw, `{"access_token":"LONGER","expires_in":5184000}`)
		case "/v1/me":
			fmt.Fprintf(rw, `{"id":"17","username":%q}`, username)
		case "/v1/debug_token":
			fmt.Fprintf(rw, `{"data":{"scopes":["%s"],"data_access_expires_at":%d}}`, scopes, grant)
		}
	}))
	defer fake.Close()
	app := NewThreads("77", "s3cret")
	app.API, app.Tokens.API = fake.URL+"/v1", fake.URL
	if u := app.LoginURL("https://t.example/back", "STATE"); !strings.HasPrefix(u, "https://threads.com/oauth/authorize?") || !strings.Contains(u, "threads_manage_replies") || !strings.Contains(u, "state=STATE") || strings.Contains(u, "s3cret") {
		t.Fatal(u)
	}
	if strings.Contains(app.LoginURL("", ""), seeThreads) {
		t.Fatal("asks for a permission that the app may not have")
	}
	app.Results = true // and the answers below never have it, which must not matter
	if !strings.Contains(app.LoginURL("", ""), "threads_read_replies%2C"+seeThreads) {
		t.Fatal(app.LoginURL("", ""))
	}
	got, err := app.Finish(t.Context(), "https://t.example/back", "good")
	if err != nil || len(got) != 1 || got[0].ID != "17" || got[0].Name != "@fern" || got[0].Token != "LONG" || time.Until(got[0].Expires) < 59*24*time.Hour {
		t.Fatal(got, err)
	}
	if want := []string{"POST /oauth/access_token ", "GET /access_token SHORT", "GET /v1/me LONG", "GET /v1/debug_token TH|77|s3cret"}; !slices.Equal(asked, want) {
		t.Fatal(asked)
	}
	grant = time.Now().Add(20 * 24 * time.Hour).Unix() // a private profile
	newer, err := app.Renew(t.Context(), got[0])
	if err != nil || newer.Token != "LONGER" || newer.ID != "17" || newer.Expires.Unix() != grant {
		t.Fatal(newer, err)
	}
	if _, err := app.Finish(t.Context(), "https://t.example/back", "bad"); err == nil || !strings.Contains(err.Error(), "Invalid code") || strings.Contains(err.Error(), "s3cret") {
		t.Fatal(err)
	}
	scopes = "threads_basic"
	if _, err := app.Finish(t.Context(), "https://t.example/back", "good"); err == nil || !strings.Contains(err.Error(), "threads_content_publish") {
		t.Fatal(err)
	}
	username = ""
	if _, err := app.Finish(t.Context(), "https://t.example/back", "good"); err == nil {
		t.Fatal("a login of nobody")
	}
}

func TestThreadsChain(t *testing.T) {
	r, f := threadsRig(t)
	a := r.Media("a.png", "image", pictures.PngFile(20, 20))
	lost := false
	f.fail["POST /17/threads_publish"] = func() (int, string) {
		if len(f.made) != 2 || lost {
			return 0, ""
		}
		lost = true
		f.out["102"]++ // part 2 goes out, and only the answer is lost
		return 502, ""
	}
	p := &post.Post{Text: "One", Comment: "Link", More: []post.Part{{Text: "Two", Media: []int64{a}}, {Text: "Three"}}, Alt: map[int64]string{a: "A kettle"}, Options: post.Options{Topic: "Food", Replies: "followers", AI: true}}
	r.Goes("th", p)
	for range 8 {
		r.Clock = r.Clock.Add(time.Minute)
		r.Tick()
	}
	got := r.Target("th", p.ID)
	if got.Status != store.Published || got.URL != "https://www.threads.com/@fern/post/9101" || got.Comment != store.Published || len(got.Sent.Parts()) != 3 {
		t.Fatalf("%+v", got)
	}
	want := []map[string]string{
		{"media_type": "TEXT", "text": "One", "topic_tag": "Food", "reply_control": "followers_only", "is_made_with_ai": "true"},
		{"media_type": "IMAGE", "image_url": "FILE", "alt_text": "A kettle", "text": "Two", "reply_to_id": "9101", "is_made_with_ai": "true"},
		{"media_type": "TEXT", "text": "Three", "reply_to_id": "9102", "is_made_with_ai": "true"},
		{"media_type": "TEXT", "text": "Link", "reply_to_id": "9103"},
	}
	if fmt.Sprint(f.made) != fmt.Sprint(want) {
		t.Fatalf("got  %v\nwant %v", f.made, want)
	}
}

func TestThreadsStats(t *testing.T) {
	r, f := threadsRig(t)
	p := r.S.Pub.(schedule.Live)["th"].(ThreadsPublisher)
	one := post.Job{Account: "th", Platform: "th", RemoteID: "9101", Sent: &post.Sent{Text: "One"}}
	chain := one
	chain.RemoteID, chain.Sent = "9103", &post.Sent{Text: "One", More: []post.Part{{Text: "Two"}, {Text: "Three"}}}
	number := func(name string, n int) string {
		return fmt.Sprintf(`{"name":%q,"period":"lifetime","values":[{"value":%d}]}`, name, n)
	}
	all := `{"data":[` + strings.Join([]string{number("views", 100), number("likes", 0), number("replies", 3), number("reposts", 4), number("quotes", 5), number("shares", 6)}, ",") + `]}`
	full := post.Stats{post.Views: 100, post.Likes: 0, post.Comments: 3, post.Shares: 15}
	why := func(code int) string { return fmt.Sprintf(`{"error":{"code":%d,"message":"for people"}}`, code) }
	for name, c := range map[string]struct {
		job           post.Job
		root          string // what Threads says about the last part
		status        int
		answer        string
		want          post.Stats
		rejects, says string
	}{
		"one post":          {job: one, status: 200, answer: all, want: full},
		"chain":             {job: chain, root: `{"root_post":{"id":"9101"},"id":"9103"}`, status: 200, answer: all, want: full},
		"some are missing":  {job: one, status: 200, answer: `{"data":[` + number("likes", 2) + `,{"name":"views","values":[]},{"name":"shares","values":[{}]}]}`, want: post.Stats{post.Likes: 2}},
		"none":              {job: one, status: 200, answer: `{"data":[]}`, says: "no results"},
		"no permission":     {job: one, status: 500, answer: why(10), rejects: "threads_manage_insights"},
		"no permission 200": {job: one, status: 403, answer: why(200), rejects: "connect Threads again"},
		"trouble":           {job: one, status: 502, says: "502"},
	} {
		f.fail["GET /9103"] = func() (int, string) { return 200, c.root }
		f.fail["GET /9101/insights"] = func() (int, string) { return c.status, c.answer }
		got, err := p.Stats(t.Context(), c.job)
		var no post.Rejected
		rejected := errors.As(err, &no)
		if fmt.Sprint(got) != fmt.Sprint(c.want) || (err == nil) != (c.want != nil) || rejected != (c.rejects != "") || !strings.Contains(no.Reason, c.rejects) || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	// The user confirmed the second part, so the id is still that of the first, which has no root.
	f.fail["GET /9101"] = func() (int, string) { return 200, `{"id":"9101"}` }
	f.fail["GET /9101/insights"] = func() (int, string) { return 200, all }
	chain.RemoteID = "9101"
	if got, err := p.Stats(t.Context(), chain); err != nil || fmt.Sprint(got) != fmt.Sprint(full) {
		t.Error(got, err)
	}
	f.fail["GET /9101/insights"] = func() (int, string) { return 401, why(190) }
	for range 2 { // the second time, Tapal knows
		var no post.Rejected
		if _, err := p.Stats(t.Context(), one); !errors.As(err, &no) || !strings.Contains(no.Reason, "login has ended") {
			t.Error(err)
		}
	}
	one.RemoteID = ""
	if _, err := p.Stats(t.Context(), one); !errors.Is(err, post.ErrNoStats) {
		t.Error(err)
	}
}
