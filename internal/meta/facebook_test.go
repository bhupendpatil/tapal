package meta

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

type ask struct {
	path string
	form map[string]string
	file []byte
}

// fakeFacebook answers like the Graph API and remembers what it was asked.
type fakeFacebook struct {
	*httptest.Server
	mu     sync.Mutex
	asked  []ask
	status []string // of a video, one for each look; the last one stays
	feed   string
	upload string // where Reels go instead
	fail   map[string]func() (int, string)
}

func (f *fakeFacebook) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := ask{path: r.Method + " " + r.URL.Path, form: map[string]string{}}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "OAuth ")
	if strings.HasPrefix(r.URL.Path, "/up") {
		a.file, _ = io.ReadAll(r.Body)
		if r.Header.Get("File_size")+r.Header.Get("file_offset") == "" {
			panic("no size or offset")
		}
	} else {
		r.ParseMultipartForm(20 << 20)
		for k, v := range r.Form {
			a.form[k] = v[0]
		}
		token = a.form["access_token"]
		if r.Method != "GET" && r.URL.RawQuery != "" {
			panic("a token could end up in the address")
		}
		if r.MultipartForm != nil {
			for name, h := range r.MultipartForm.File {
				a.form["file"] = name
				file, _ := h[0].Open()
				a.file, _ = io.ReadAll(file)
			}
		}
	}
	delete(a.form, "access_token")
	f.asked = append(f.asked, a)
	want := "PAGE-TOKEN"
	if strings.HasPrefix(r.URL.Path, "/upload:") || slices.Contains([]string{"/77/uploads", "/me/accounts", "/debug_token"}, r.URL.Path) {
		want = "SYSTEM-TOKEN"
	}
	if token != want {
		panic("wrong token for " + a.path)
	}
	if fail := f.fail[r.URL.Path]; fail != nil {
		if status, text := fail(); status != 0 {
			http.Error(rw, text, status)
			return
		}
	}
	switch a.path {
	case "POST /5/feed":
		fmt.Fprint(rw, `{"id":"5_100"}`)
	case "POST /5/photos":
		fmt.Fprintf(rw, `{"id":"%d"}`, 200+len(f.asked))
	case "POST /5/video_reels", "POST /5/video_stories":
		if a.form["upload_phase"] == "start" {
			to := f.upload
			if to == "" {
				to = f.URL
			}
			fmt.Fprintf(rw, `{"video_id":"300","upload_url":"%s/up/300"}`, to)
			return
		}
		fmt.Fprint(rw, `{"success":true,"post_id":1234}`)
	case "POST /up/300", "POST /300/thumbnails", "POST /5_100":
		fmt.Fprint(rw, `{"success":true}`)
	case "POST /77/uploads":
		fmt.Fprint(rw, `{"id":"upload:abc"}`)
	case "POST /upload:abc":
		fmt.Fprint(rw, `{"h":"HANDLE"}`)
	case "POST /5/videos":
		fmt.Fprint(rw, `{"id":"400"}`)
	case "POST /5/photo_stories":
		fmt.Fprint(rw, `{"success":true,"post_id":1235}`)
	case "GET /300", "GET /400":
		fmt.Fprintf(rw, `{"status":%s}`, f.status[0])
		if len(f.status) > 1 {
			f.status = f.status[1:]
		}
	case "GET /5/feed", "GET /5/videos", "GET /5/stories":
		fmt.Fprint(rw, f.feed)
	case "POST /5_100/comments", "POST /300/comments", "POST /400/comments":
		fmt.Fprint(rw, `{"id":"9"}`)
	case "GET /me/accounts":
		fmt.Fprint(rw, `{"data":[{"id":"5","name":"Fern","access_token":"PAGE-TOKEN","tasks":["CREATE_CONTENT","MODERATE"]},{"id":"6","name":"Only ads","access_token":"T","tasks":["ADVERTISE"]}]}`)
	default:
		panic("unexpected " + a.path)
	}
}

func (f *fakeFacebook) on(path string, status int, answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[path] = func() (int, string) { return status, answer }
}

func (f *fakeFacebook) last(path string) ask {
	for _, a := range slices.Backward(f.asked) {
		if a.path == path {
			return a
		}
	}
	return ask{}
}

func (f *fakeFacebook) count(path string) (n int) {
	for _, a := range f.asked {
		if a.path == path {
			n++
		}
	}
	return n
}

const (
	outNow  = `{"video_status":"ready","publishing_phase":{"status":"complete","publish_status":"published"}}`
	waiting = `{"video_status":"upload_complete","publishing_phase":{"status":"not_started"}}`
	working = `{"video_status":"processing","processing_phase":{"status":"in_progress"},"publishing_phase":{"status":"not_started"}}`
	broken  = `{"video_status":"error","processing_phase":{"status":"error"},"publishing_phase":{"status":"not_started"}}`
)

func liveRig(t *testing.T) (*testkit.Rig, *fakeFacebook, Publisher) {
	r, dir := testkit.DataDir(t)
	f := &fakeFacebook{fail: map[string]func() (int, string){}, status: []string{outNow}, feed: `{"data":[]}`}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	app := New("77", "SYSTEM-TOKEN")
	app.API = f.URL
	p := Publisher{app, r.Store, vault, func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
	r.S.Pub, r.S.MediaDir = schedule.Live{"fb": p}, filepath.Join(dir, "media")
	r.Must(r.Store.SaveLogin("fb", post.Login{Token: "PAGE-TOKEN", Expires: post.Never, ID: "5", Name: "Fern"}, vault))
	return r, f, p
}

func TestFacebookPosts(t *testing.T) {
	r, f, _ := liveRig(t)
	one := pictures.PngFile(20, 10)
	a, b := r.Media("a.png", "image", one), r.Media("b.png", "image", pictures.PngFile(30, 10))
	film, cover := r.Media("d.mp4", "video", []byte("0123456789")), r.Media("c.png", "image", pictures.PngFile(9, 16))
	goes := func(p *post.Post, url string) {
		t.Helper()
		got := r.Goes("fb", p)
		if got.Status != store.Published || got.URL != url || p.Comment != "" && got.Comment != store.Published {
			t.Fatalf("%+v", got)
		}
	}
	is := func(path string, want map[string]string) {
		t.Helper()
		if got := f.last(path).form; fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: got %v, want %v", path, got, want)
		}
	}

	goes(&post.Post{Text: "Hello & welcome + #tea", Comment: "Book here"}, "https://www.facebook.com/5_100")
	is("POST /5/feed", map[string]string{"message": "Hello & welcome + #tea"})
	is("POST /5_100/comments", map[string]string{"message": "Book here"})
	goes(&post.Post{Text: "See https://example.com/a?b=1&c", Options: post.Options{Link: "https://example.com/a?b=1&c"}}, "https://www.facebook.com/5_100")
	is("POST /5/feed", map[string]string{"message": "See https://example.com/a?b=1&c", "link": "https://example.com/a?b=1&c"})

	goes(&post.Post{Text: "Two", Media: []int64{a, b}, Alt: map[int64]string{a: "A kettle"}}, "https://www.facebook.com/5_100")
	var ids []string
	for i, q := range f.asked {
		if q.path == "POST /5/photos" {
			ids = append(ids, fmt.Sprint(201+i))
			if q.form["published"] != "false" || q.form["file"] != "source" || (q.form["alt_text_custom"] == "A kettle") != bytes.Equal(q.file, one) {
				t.Fatal(q.form)
			}
		}
	}
	is("POST /5/feed", map[string]string{"message": "Two", "attached_media[0]": `{"media_fbid":"` + ids[0] + `"}`, "attached_media[1]": `{"media_fbid":"` + ids[1] + `"}`})

	f.status = []string{working, outNow}
	goes(&post.Post{Text: "Reel", Media: []int64{film}, Comment: "Hi", Options: post.Options{Kind: "reel", Cover: cover}}, "https://www.facebook.com/reel/300")
	is("POST /5/video_reels", map[string]string{"upload_phase": "finish", "video_id": "300", "video_state": "PUBLISHED", "description": "Reel"})
	is("POST /300/thumbnails", map[string]string{"is_preferred": "true", "file": "source"})
	if string(f.last("POST /up/300").file) != "0123456789" {
		t.Fatal("wrong bytes")
	}

	goes(&post.Post{Text: "Film", Media: []int64{film}}, "https://www.facebook.com/400")
	is("POST /77/uploads", map[string]string{"file_name": "video.mp4", "file_length": "10", "file_type": "video/mp4"})
	is("POST /5/videos", map[string]string{"description": "Film", "fbuploader_video_file_chunk": "HANDLE"})
	goes(&post.Post{Text: "Film", Media: []int64{film}, Options: post.Options{Cover: cover}}, "https://www.facebook.com/400")
	is("POST /5/videos", map[string]string{"description": "Film", "fbuploader_video_file_chunk": "HANDLE", "file": "thumb"})

	goes(&post.Post{Text: "not shown", Media: []int64{film}, Options: post.Options{Kind: "story"}}, "https://www.facebook.com/1234")
	is("POST /5/video_stories", map[string]string{"upload_phase": "finish", "video_id": "300"})
	goes(&post.Post{Media: []int64{a}, Options: post.Options{Kind: "story"}}, "https://www.facebook.com/1235")

	ai := post.Options{Kind: "story", AI: true}
	goes(&post.Post{Media: []int64{film}, Options: ai}, "https://www.facebook.com/1234")
	is("POST /5/video_stories", map[string]string{"upload_phase": "finish", "video_id": "300", "is_ai_generated": "true"})
	goes(&post.Post{Media: []int64{a}, Options: ai}, "https://www.facebook.com/1235")
	if f.last("POST /5/photo_stories").form["is_ai_generated"] != "" {
		t.Fatal("sent something that Facebook does not know")
	}
	ai.Kind = "reel"
	goes(&post.Post{Text: "AI", Media: []int64{film}, Options: ai}, "https://www.facebook.com/reel/300")
	is("POST /5/video_reels", map[string]string{"upload_phase": "finish", "video_id": "300", "video_state": "PUBLISHED", "description": "AI", "is_ai_generated": "true"})

	f.on("/300/thumbnails", 400, `{"error":{"code":100,"message":"no"}}`)
	if got := r.Goes("fb", &post.Post{Text: "Out without its cover", Media: []int64{film}, Options: post.Options{Kind: "reel", Cover: cover}}); got.Status != store.Published || got.URL != "https://www.facebook.com/reel/300" || !strings.Contains(got.Error, "did not take your cover") {
		t.Fatalf("%+v", got)
	}

	// Facebook can say "processing" and give an error all the same.
	for status, says := range map[string]string{broken: "H.264",
		`{"video_status":"upload_failed"}`: "H.264",
		`{"video_status":"processing","uploading_phase":{"status":"complete"},"processing_phase":{"status":"not_started","error":{"message":"Resolution too low."}},"publishing_phase":{"status":"not_started"}}`: "Resolution too low."} {
		f.status = []string{status}
		if got := r.Goes("fb", &post.Post{Text: "Bad film", Media: []int64{film}, Options: post.Options{Kind: "reel"}}); got.Status != store.Failed || !strings.Contains(got.Error, "could not use this video") || !strings.Contains(got.Error, says) {
			t.Fatalf("%s: %+v", status, got)
		}
	}

	goes(&post.Post{Text: "AI", Media: []int64{a}, Options: post.Options{AI: true}}, "https://www.facebook.com/5_100")
	is("POST /5_100", map[string]string{"is_ai_generated": "true"})
	f.on("/5_100", 400, `{"error":{"code":100,"message":"no"}}`)
	if got := r.Goes("fb", &post.Post{Text: "AI", Options: post.Options{AI: true}}); got.Status != store.Published || !strings.Contains(got.Error, "AI label") {
		t.Fatalf("%+v", got)
	}
}

func TestFacebookAnswers(t *testing.T) {
	why := func(code int) string {
		return fmt.Sprintf(`{"error":{"code":%d,"type":"OAuthException","message":"for developers","error_user_msg":"for people"}}`, code)
	}
	for _, c := range []struct {
		status             int
		answer, want, says string
	}{
		{400, why(100), store.Failed, "for people"},
		{400, why(190), store.Failed, "Facebook login has ended"},
		{403, why(200), store.Failed, "permissions"},
		{400, why(368), store.Failed, "blocked"},
		{400, why(4), store.Scheduled, "takes no more"},
		{400, why(1609005), store.Failed, "could not open the link"},
		{400, `{"error":{"code":1500,"error_subcode":1609005,"message":"This link could not be posted"}}`, store.Failed, "could not open the link"},
		{400, why(506), store.Unknown, "may or may not"},
		{500, why(1), store.Unknown, "may or may not"},
		{400, why(2), store.Unknown, "may or may not"},
		{200, why(100), store.Failed, "for people"},
		{302, ``, store.Unknown, "may or may not"},
		{502, `<html>`, store.Unknown, "may or may not"},
	} {
		r, f, _ := liveRig(t)
		f.on("/5/feed", c.status, c.answer)
		got := r.Goes("fb", &post.Post{Text: "Hello"})
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "TOKEN") {
			t.Errorf("%d %s: %+v", c.status, c.answer, got)
		}
		var ended bool
		r.Must(r.Store.DB.QueryRow(`SELECT expires_at <= ? FROM accounts WHERE id = 'fb'`, time.Now().UnixMilli()).Scan(&ended))
		if ended != strings.Contains(c.answer, ":190,") {
			t.Errorf("%s: login ended is %v", c.answer, ended)
		}
	}
	r, f, _ := liveRig(t)
	f.Close()
	if got := r.Goes("fb", &post.Post{Text: "Hello"}); got.Status != store.Scheduled || !strings.Contains(got.Error, "could not reach Facebook") {
		t.Fatalf("%+v", got)
	}
}

func TestFacebookFindsAPostAfterALostAnswer(t *testing.T) {
	later := func(r *testkit.Rig) {
		r.Clock = r.Clock.Add(2 * time.Minute)
		r.Tick()
		r.Tick()
	}
	made := func(r *testkit.Rig, text string, ago time.Duration) string {
		return fmt.Sprintf(`{"data":[{"id":"5_100","message":%q,"description":%q,"created_time":%q}]}`, text, text, r.Clock.Add(-ago).Format("2006-01-02T15:04:05-0700"))
	}
	for name, c := range map[string]struct {
		text string
		ago  time.Duration
		want string
	}{"found": {"Hello", 0, store.Published}, "older copy": {"Hello", time.Hour, store.Unknown}, "another post": {"Bye", 0, store.Unknown}} {
		r, f, _ := liveRig(t)
		lost := true
		f.fail["/5/feed"] = func() (int, string) {
			if lost {
				lost = false
				return 502, ""
			}
			return 0, ""
		}
		f.feed = made(r, c.text, c.ago)
		p := &post.Post{Text: "Hello", Options: post.Options{Link: "https://example.com"}}
		if got := r.Goes("fb", p); got.Status != store.Unknown {
			t.Fatalf("%+v", got)
		}
		later(r)
		if got := r.Target("fb", p.ID); got.Status != c.want || f.count("POST /5/feed") != 1 {
			t.Errorf("%s: %+v after %d sends", name, got, f.count("POST /5/feed"))
		}
	}

	// A Reel has its id before it is out, so Tapal knows for certain.
	for name, c := range map[string]struct {
		status, want string
		sends        int
	}{"out": {outNow, store.Published, 1}, "not finished": {waiting, store.Published, 2}, "still working": {working, store.Unknown, 1}} {
		r, f, _ := liveRig(t)
		film := r.Media("d.mp4", "video", []byte("0123456789"))
		finishes := 0
		f.fail["/5/video_reels"] = func() (int, string) {
			if f.asked[len(f.asked)-1].form["upload_phase"] == "finish" {
				if finishes++; finishes == 1 {
					return 502, ""
				}
			}
			return 0, ""
		}
		f.status = []string{c.status, outNow}
		if c.want == store.Unknown {
			f.status = f.status[:1]
		}
		p := &post.Post{Text: "Reel", Media: []int64{film}, Options: post.Options{Kind: "reel"}}
		r.Goes("fb", p)
		later(r)
		if got := r.Target("fb", p.ID); got.Status != c.want || finishes != c.sends || f.count("POST /up/300") != 1 {
			t.Errorf("%s: %+v after %d sends", name, got, finishes)
		}
	}
}

func TestFacebookUploads(t *testing.T) {
	r, f, p := liveRig(t)
	a, b := r.Media("a.png", "image", pictures.PngFile(20, 10)), r.Media("b.png", "image", pictures.PngFile(30, 10))
	n := 0
	f.fail["/5/photos"] = func() (int, string) {
		if n++; n == 2 {
			return 500, ""
		}
		return 0, ""
	}
	if got := r.Goes("fb", &post.Post{Text: "Two", Media: []int64{a, b}}); got.Status != store.Scheduled {
		t.Fatalf("%+v", got)
	}
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Tick()
	if n != 3 || f.count("POST /5/feed") != 1 {
		t.Fatal("the first picture was uploaded again, or the post did not go out:", n)
	}

	r.Media("d.mp4", "video", []byte("0123456789"))
	j := post.Job{Account: "fb", Media: []int64{a}, Files: []string{filepath.Join(r.S.MediaDir, "d.mp4")}, Options: post.Options{Kind: "reel"}, Prepared: `{"page":"6","video":"50"}`, Keep: func(string) error { return nil }}
	var no post.Rejected
	if _, err := p.Publish(t.Context(), j); !errors.As(err, &no) {
		t.Fatal("a file of another Page was used:", err)
	}
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a stranger got the file") }))
	defer stranger.Close()
	f.upload = stranger.URL
	if err := p.Prepare(t.Context(), j); err == nil {
		t.Fatal("uploaded to a stranger")
	}
}

func TestPages(t *testing.T) {
	_, f, p := liveRig(t)
	get := func(status int, answer string) (post.Login, error) {
		t.Helper()
		f.on("/debug_token", status, answer)
		pages, err := p.app.Pages(t.Context())
		if err != nil {
			return post.Login{}, err
		}
		if len(pages) != 1 || pages[0].ID != "5" || pages[0].Token != "PAGE-TOKEN" {
			t.Fatal("wrong Pages", len(pages))
		}
		return pages[0], nil
	}
	all := `"` + strings.Join(needed, `","`) + `"`
	for answer, want := range map[string]time.Time{
		`{"data":{"expires_at":0,"scopes":[` + all + `]}}`:          post.Never,
		`{"data":{"expires_at":1893456000,"scopes":[` + all + `]}}`: time.Unix(1893456000, 0),
	} {
		if got, err := get(200, answer); err != nil || !got.Expires.Equal(want) {
			t.Error(got.Expires, err)
		}
	}
	if got, err := get(400, `{"error":{"code":100,"message":"not allowed to ask"}}`); err != nil || !got.Expires.Equal(post.Never) {
		t.Error(got.Expires, err)
	}
	if _, err := get(200, `{"data":{"scopes":["pages_show_list"]}}`); err == nil || !strings.Contains(err.Error(), "pages_manage_posts") {
		t.Error(err)
	}
	if _, err := get(400, `{"error":{"code":190}}`); err == nil {
		t.Error("an ended token was accepted")
	}
}
