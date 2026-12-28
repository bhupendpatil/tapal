package meta

import (
	"context"
	"fmt"
	"io"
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

// fakeInstagram makes containers 101, 102 and so on, and fetches pictures like Instagram does.
type fakeInstagram struct {
	*httptest.Server
	t      *testing.T
	links  *public.Links
	made   []map[string]string // what each container was made from
	shared []string
	film   string
	asked  []string
	status []string // one for each look; the last one stays
	posts  string
	upload string
	fail   map[string]func() (int, string) // by the end of the path
}

func (f *fakeInstagram) fetch(address string) (int, string) {
	rec := httptest.NewRecorder()
	f.links.ServeHTTP(rec, httptest.NewRequest("GET", address, nil))
	return rec.Code, rec.Body.String()
}

func (f *fakeInstagram) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.asked = append(f.asked, r.Method+" "+r.URL.Path)
	if r.URL.Path == "/up" {
		data, _ := io.ReadAll(r.Body)
		if f.film = string(data); r.Header.Get("Authorization") != "OAuth SYSTEM-TOKEN" || r.Header.Get("File_size") != fmt.Sprint(len(data)) || r.Header.Get("Offset") != "0" {
			f.t.Error("wrong upload:", r.Header)
		}
		fmt.Fprint(rw, `{"success":true}`)
		return
	}
	r.ParseForm()
	if r.Form.Get("access_token") != "SYSTEM-TOKEN" || r.Method != "GET" && r.URL.RawQuery != "" {
		f.t.Error("wrong token, or a token in the address")
	}
	for end, fail := range f.fail {
		if strings.HasSuffix(r.URL.Path, end) {
			if status, text := fail(); status != 0 {
				http.Error(rw, text, status)
				return
			}
		}
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /17/media":
		q := map[string]string{}
		for k, v := range r.PostForm {
			q[k] = v[0]
		}
		delete(q, "access_token")
		for _, k := range []string{"image_url", "cover_url"} {
			if q[k] == "" {
				continue
			}
			f.shared = append(f.shared, q[k])
			if status, body := f.fetch(q[k]); status != 200 || !strings.HasPrefix(body, "\xff\xd8\xff") {
				f.t.Errorf("%s is not a public JPEG: %d", k, status)
			}
			q[k] = "JPEG"
		}
		if q["video_url"] != "" {
			f.shared = append(f.shared, q["video_url"])
			if status, body := f.fetch(q["video_url"]); status != 200 || body != "0123456789" {
				f.t.Errorf("the video is not public: %d %q", status, body)
			}
			q["video_url"] = "FILM"
		}
		f.made = append(f.made, q)
		to := f.upload
		if to == "" {
			to = f.URL
		}
		fmt.Fprintf(rw, `{"id":"%d","uri":"%s/up"}`, 100+len(f.made), to)
	case "POST /17/media_publish":
		if r.Form.Get("creation_id") != fmt.Sprint(100+len(f.made)) {
			f.t.Error("published", r.Form.Get("creation_id"))
		}
		fmt.Fprint(rw, `{"id":"900"}`)
	case "GET /900":
		fmt.Fprint(rw, `{"permalink":"https://www.instagram.com/p/abc/"}`)
	case "POST /900/comments":
		if r.Form.Get("message") == "" {
			f.t.Error("an empty comment")
		}
		fmt.Fprint(rw, `{"id":"901"}`)
	case "GET /17/media", "GET /17/stories":
		fmt.Fprintf(rw, `{"data":[%s]}`, f.posts)
	default:
		if !strings.HasPrefix(r.URL.Path, "/10") || r.Form.Get("fields") != "status_code,status" {
			f.t.Error("unexpected", r.Method, r.URL)
		}
		code, why, _ := strings.Cut(f.status[0], " ")
		fmt.Fprintf(rw, `{"status_code":%q,"status":%q}`, code, why)
		if len(f.status) > 1 {
			f.status = f.status[1:]
		}
	}
}

func (f *fakeInstagram) count(what string) (n int) {
	for _, a := range f.asked {
		if a == what {
			n++
		}
	}
	return n
}

func instagramRig(t *testing.T) (*testkit.Rig, *fakeInstagram, InstagramPublisher) {
	r, dir := testkit.DataDir(t)
	r.Must(store.AddAccounts(r.Store))
	f := &fakeInstagram{t: t, status: []string{"FINISHED"}, fail: map[string]func() (int, string){}}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	f.links, err = public.New("https://tapal.example:8443")
	r.Must(err)
	app := New("77", "SYSTEM-TOKEN")
	app.API = f.URL
	p := NewInstagram(app, r.Store, vault, f.links)
	p.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	p.now = func() time.Time { return r.Clock }
	r.S.Pub, r.S.MediaDir = schedule.Live{"ig": p}, filepath.Join(dir, "media")
	r.Must(r.Store.SaveLogin("ig", post.Login{Token: "SYSTEM-TOKEN", Expires: post.Never, ID: "17", Name: "@fern"}, vault))
	return r, f, p
}

func TestInstagramPosts(t *testing.T) {
	r, f, _ := instagramRig(t)
	a, b := r.Media("a.png", "image", pictures.PngFile(20, 20)), r.Media("b.jpg", "image", pictures.JpegFile(20, 20, 1))
	film, cover := r.Media("d.mp4", "video", []byte("0123456789")), r.Media("c.png", "image", pictures.PngFile(9, 16))
	goes := func(p *post.Post, want ...map[string]string) {
		t.Helper()
		f.made, f.film = nil, ""
		got := r.Goes("ig", p)
		if got.Status != store.Published || got.URL != "https://www.instagram.com/p/abc/" || got.Error != "" || p.Comment != "" && got.Comment != store.Published {
			t.Fatalf("%+v", got)
		}
		if fmt.Sprint(f.made) != fmt.Sprint(want) {
			t.Fatalf("got  %v\nwant %v", f.made, want)
		}
		if slices.ContainsFunc(want, func(q map[string]string) bool { return q["upload_type"] != "" }) != (f.film == "0123456789") {
			t.Fatalf("the video that arrived is %q", f.film)
		}
	}
	type q = map[string]string
	goes(&post.Post{Text: "Tea & #cake", Media: []int64{a}, Alt: map[int64]string{a: "A kettle"}, Comment: "Book here"}, q{"image_url": "JPEG", "caption": "Tea & #cake", "alt_text": "A kettle"})
	f.status = []string{"IN_PROGRESS", "IN_PROGRESS", "FINISHED"}
	goes(&post.Post{Text: "Three", Media: []int64{a, film, b}, Alt: map[int64]string{b: "Cake"}},
		q{"is_carousel_item": "true", "image_url": "JPEG"},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "upload_type": "resumable"},
		q{"is_carousel_item": "true", "image_url": "JPEG", "alt_text": "Cake"},
		q{"media_type": "CAROUSEL", "children": "101,102,103", "caption": "Three"})
	goes(&post.Post{Text: "Film", Media: []int64{film}, Options: post.Options{Cover: cover}}, q{"media_type": "REELS", "upload_type": "resumable", "caption": "Film", "cover_url": "JPEG"})
	goes(&post.Post{Text: "not shown", Media: []int64{a}, Alt: map[int64]string{a: "x"}, Options: post.Options{Kind: "story"}}, q{"media_type": "STORIES", "image_url": "JPEG"})
	goes(&post.Post{Media: []int64{film}, Options: post.Options{Kind: "story", Cover: cover}}, q{"media_type": "STORIES", "upload_type": "resumable"})
	labels := post.Options{AI: true, Paid: true, ReelsOnly: true}
	goes(&post.Post{Text: "Ad", Media: []int64{a}, Options: labels}, q{"image_url": "JPEG", "caption": "Ad", "is_ai_generated": "true", "is_paid_partnership": "true"})
	goes(&post.Post{Text: "Ads", Media: []int64{a, film}, Options: labels},
		q{"is_carousel_item": "true", "image_url": "JPEG"},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "upload_type": "resumable"},
		q{"media_type": "CAROUSEL", "children": "101,102", "caption": "Ads", "is_ai_generated": "true", "is_paid_partnership": "true"})
	goes(&post.Post{Text: "AI", Media: []int64{film}, Options: post.Options{AI: true}}, q{"media_type": "REELS", "upload_type": "resumable", "caption": "AI", "is_ai_generated": "true"})
	// These two do not work with a direct upload.
	goes(&post.Post{Text: "Quiet", Media: []int64{film}, Options: post.Options{Kind: "reel", ReelsOnly: true}}, q{"media_type": "REELS", "video_url": "FILM", "share_to_feed": "false", "caption": "Quiet"})
	goes(&post.Post{Text: "Paid", Media: []int64{film}, Options: post.Options{Paid: true}}, q{"media_type": "REELS", "video_url": "FILM", "share_to_feed": "true", "caption": "Paid", "is_paid_partnership": "true"})
	// People go on the first picture, each with a place of its own. Only pictures have places.
	people := post.Options{People: []string{"tea.house", "fern_"}}
	at := `[{"username":"tea.house","x":0.25,"y":0.5},{"username":"fern_","x":0.75,"y":0.5}]`
	named := `[{"username":"tea.house"},{"username":"fern_"}]`
	goes(&post.Post{Text: "Us", Media: []int64{a}, Options: people}, q{"image_url": "JPEG", "caption": "Us", "user_tags": at})
	goes(&post.Post{Text: "Us", Media: []int64{film, a, b}, Options: people},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "upload_type": "resumable"},
		q{"is_carousel_item": "true", "image_url": "JPEG", "user_tags": at},
		q{"is_carousel_item": "true", "image_url": "JPEG"},
		q{"media_type": "CAROUSEL", "children": "101,102,103", "caption": "Us"})
	goes(&post.Post{Text: "Us", Media: []int64{film}, Options: people}, q{"media_type": "REELS", "upload_type": "resumable", "caption": "Us", "user_tags": named})
	goes(&post.Post{Media: []int64{a}, Options: post.Options{Kind: "story", People: people.People}}, q{"media_type": "STORIES", "image_url": "JPEG", "user_tags": named})
	// A direct upload takes tags only for a Reel.
	goes(&post.Post{Media: []int64{film}, Options: post.Options{Kind: "story", People: people.People}}, q{"media_type": "STORIES", "video_url": "FILM", "user_tags": named})
	film2 := r.Media("e.mp4", "video", []byte("0123456789"))
	goes(&post.Post{Text: "Us", Media: []int64{film, film2}, Options: people},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "video_url": "FILM", "user_tags": named},
		q{"is_carousel_item": "true", "media_type": "VIDEO", "upload_type": "resumable"},
		q{"media_type": "CAROUSEL", "children": "101,102", "caption": "Us"})

	f.fail["/900/collaborators"] = func() (int, string) {
		return 200, `{"data":[{"username":"tea.house","invite_status":"Pending"}]}`
	}
	with := post.Options{Collaborators: []string{"Tea.House"}}
	goes(&post.Post{Text: "Both", Media: []int64{a}, Options: with}, q{"image_url": "JPEG", "caption": "Both", "collaborators": `["Tea.House"]`})
	goes(&post.Post{Text: "Both", Media: []int64{film}, Options: with}, q{"media_type": "REELS", "upload_type": "resumable", "caption": "Both", "collaborators": `["Tea.House"]`})
	goes(&post.Post{Text: "Both", Media: []int64{a, b}, Options: with},
		q{"is_carousel_item": "true", "image_url": "JPEG"},
		q{"is_carousel_item": "true", "image_url": "JPEG"},
		q{"media_type": "CAROUSEL", "children": "101,102", "caption": "Both", "collaborators": `["Tea.House"]`})
	if len(f.shared) != 18 {
		t.Fatal(len(f.shared), "files were public")
	}
	for _, address := range f.shared {
		if status, _ := f.fetch(address); status != 404 {
			t.Error("still public after posting:", address)
		}
	}
}

func TestInstagramProblems(t *testing.T) {
	why := func(code, sub int) string {
		return fmt.Sprintf(`{"error":{"code":%d,"error_subcode":%d,"message":"for developers","error_user_msg":"for people"}}`, code, sub)
	}
	for _, c := range []struct {
		where              string
		status             int
		answer, want, says string
	}{
		{"/media", 400, why(36003, 2207009), store.Failed, "Instagram refused this: for people"},
		{"/media", 400, why(9004, 2207052), store.Scheduled, "public address of Tapal"},
		{"/media", 400, why(-1, 2207001), store.Scheduled, "did not work"},
		{"/media", 502, "", store.Scheduled, "did not work"},
		{"/media", 400, why(190, 0), store.Failed, "Your Instagram login has ended"},
		{"/media_publish", 400, why(4, 2207051), store.Failed, "spam"},
		{"/media_publish", 400, why(25, 2207050), store.Failed, "restricted"},
		{"/media_publish", 400, why(9, 2207042), store.Scheduled, "no more posts"},
		{"/media_publish", 400, why(9007, 2207027), store.Scheduled, "not finished"},
		{"/media_publish", 400, why(-1, 2207001), store.Unknown, "may or may not"},
		{"/media_publish", 502, "", store.Unknown, "may or may not"},
		{"/101", 502, "", store.Scheduled, "did not work"},
	} {
		r, f, _ := instagramRig(t)
		f.fail[c.where] = func() (int, string) { return c.status, c.answer }
		got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{r.Media("a.png", "image", pictures.PngFile(20, 20))}})
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "TOKEN") {
			t.Errorf("%s %s: %+v", c.where, c.answer, got)
		}
		for _, address := range f.shared {
			if status, _ := f.fetch(address); status != 404 {
				t.Error("still public after a problem")
			}
		}
	}
	for status, says := range map[string]string{"ERROR Error: 2207026": "refused this: error 2207026", "ERROR": "could not use", "EXPIRED": "could not use"} {
		r, f, _ := instagramRig(t)
		f.status = []string{status}
		if got := r.Goes("ig", &post.Post{Media: []int64{r.Media("d.mp4", "video", []byte("0123"))}}); got.Status != store.Failed || !strings.Contains(got.Error, says) {
			t.Errorf("%s: %+v", status, got)
		}
	}

	// The text can be lost while the post goes out.
	r, f, p := instagramRig(t)
	f.fail["/media_publish"] = func() (int, string) { return 200, `{"id":"900","config_issue":"CAPTION_NOT_ATTACHED"}` }
	pic := r.Media("a.png", "image", pictures.PngFile(20, 20))
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}}); got.Status != store.Published || !strings.Contains(got.Error, "left out the text") {
		t.Errorf("%+v", got)
	}

	f.fail["/media_publish"] = func() (int, string) { return 200, `{"id":"900","config_issue":"USER_TAGGING_FAILURE"}` }
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}, Options: post.Options{People: []string{"fern"}}}); got.Status != store.Published || !strings.Contains(got.Error, "did not tag") {
		t.Errorf("%+v", got)
	}
	delete(f.fail, "/media_publish")

	// Someone who cannot be invited: not said, not known, or refused.
	with := post.Options{Collaborators: []string{"fern", "moss"}, People: []string{"ivy"}}
	f.fail["/900/collaborators"] = func() (int, string) { return 200, `{"data":[{"username":"fern"}]}` }
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}, Options: with}); got.Status != store.Published || got.URL == "" || !strings.Contains(got.Error, "no invitation for @moss.") {
		t.Errorf("%+v", got)
	}
	f.fail["/900/collaborators"] = func() (int, string) { return 500, "" }
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}, Options: with}); got.Status != store.Published || got.URL == "" || got.Error != "" {
		t.Errorf("%+v", got)
	}
	for _, answer := range []string{why(210, 2207066), why(110, 0)} {
		f.fail["/17/media"] = func() (int, string) { return 400, answer }
		if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}, Options: with}); got.Status != store.Failed || !strings.Contains(got.Error, "Check the names: @fern, @moss, @ivy.") || !strings.Contains(got.Error, "for people") {
			t.Errorf("%+v", got)
		}
	}
	delete(f.fail, "/17/media")

	// Only pictures need the public address.
	p.links = nil
	r.S.Pub = schedule.Live{"ig": p}
	delete(f.fail, "/media_publish")
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{pic}}); got.Status != store.Failed || !strings.Contains(got.Error, "TAPAL_MEDIA_URL") {
		t.Errorf("%+v", got)
	}
	film := r.Media("d.mp4", "video", []byte("0123"))
	f.made = nil
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{film}}); got.Status != store.Published {
		t.Errorf("%+v", got)
	}

	sends := f.count("POST /17/media_publish")
	j := post.Job{Account: "ig", Platform: "ig", Media: []int64{pic}, Prepared: `{"account":"18","id":"101"}`}
	if _, err := p.Publish(t.Context(), j); err == nil || !strings.Contains(err.Error(), "another account") || f.count("POST /17/media_publish") != sends {
		t.Error("posted the files of another account:", err)
	}
	if _, err := p.Check(t.Context(), j); err != post.ErrCannotCheck {
		t.Error(err)
	}

	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a stranger got the video") }))
	defer stranger.Close()
	f.upload = stranger.URL
	if got := r.Goes("ig", &post.Post{Text: "Hello", Media: []int64{film}}); got.Status == store.Published {
		t.Errorf("%+v", got)
	}
}

// The container says whether it was published, so nothing is ever posted twice and nothing is left open.
func TestInstagramAfterALostAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		status []string // after the lost answer
		posts  string   // %s is the time of the post
		want   string
		url    string
		sends  int
	}{
		"out":               {[]string{"PUBLISHED"}, `{"id":"900","caption":"Hello","permalink":"https://www.instagram.com/p/abc/","timestamp":"%s"}`, store.Published, "https://www.instagram.com/p/abc/", 1},
		"out, not found":    {[]string{"PUBLISHED"}, `{"id":"900","caption":"Another","permalink":"https://www.instagram.com/p/abc/","timestamp":"%s"}`, store.Published, "", 1},
		"out, a bad link":   {[]string{"PUBLISHED"}, `{"id":"900","caption":"Hello","permalink":"javascript:alert(1)","timestamp":"%s"}`, store.Published, "", 1},
		"out in the end":    {[]string{"FINISHED", "PUBLISHED"}, ``, store.Published, "", 1},
		"never published":   {[]string{"FINISHED"}, ``, store.Published, "https://www.instagram.com/p/abc/", 2},
		"out before a send": {[]string{"FINISHED", "FINISHED", "FINISHED", "PUBLISHED"}, ``, store.Published, "", 1},
		"dropped":           {[]string{"EXPIRED"}, ``, store.Failed, "", 1},
	} {
		r, f, _ := instagramRig(t)
		lost := false
		f.fail["/media_publish"] = func() (int, string) {
			if !lost {
				lost = true
				f.status = c.status
				return 502, ""
			}
			return 0, ""
		}
		if f.posts = c.posts; c.posts != "" {
			f.posts = fmt.Sprintf(c.posts, r.Clock.Format("2006-01-02T15:04:05-0700"))
		}
		p := &post.Post{Text: "Hello", Media: []int64{r.Media("a.png", "image", pictures.PngFile(20, 20))}}
		if got := r.Goes("ig", p); got.Status != store.Unknown {
			t.Fatalf("%s: %+v", name, got)
		}
		for range 8 {
			r.Clock = r.Clock.Add(time.Minute)
			r.Tick()
		}
		if got := r.Target("ig", p.ID); got.Status != c.want || got.URL != c.url || f.count("POST /17/media_publish") != c.sends || len(f.made) != 1 {
			t.Errorf("%s: %+v after %d sends", name, got, f.count("POST /17/media_publish"))
		}
	}
}

func TestInstagramAccounts(t *testing.T) {
	accounts := ""
	scopes := `"` + strings.Join(neededInstagram, `","`) + `"`
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debug_token" {
			fmt.Fprintf(rw, `{"data":{"scopes":[%s]}}`, scopes)
			return
		}
		fmt.Fprintf(rw, `{"data":[{"id":"5","tasks":["CREATE_CONTENT"]},{"id":"6","tasks":["ADVERTISE"],"instagram_business_account":{"id":"16","username":"ads"}}%s]}`, accounts)
	}))
	defer fake.Close()
	app := New("77", "SYSTEM-TOKEN")
	app.API = fake.URL
	if _, err := app.Instagram().Accounts(t.Context()); err == nil || !strings.Contains(err.Error(), "Business or Creator") {
		t.Fatal(err)
	}
	accounts = `,{"id":"7","tasks":["CREATE_CONTENT"],"instagram_business_account":{"id":"17","username":"fern"}}`
	got, err := app.Instagram().Accounts(t.Context())
	if err != nil || len(got) != 1 || got[0] != (post.Login{Token: "SYSTEM-TOKEN", Expires: post.Never, ID: "17", Name: "@fern"}) {
		t.Fatal(got, err)
	}
	scopes = `"instagram_basic"`
	if _, err := app.Instagram().Accounts(t.Context()); err == nil || !strings.Contains(err.Error(), "instagram_content_publish") {
		t.Fatal(err)
	}
}
