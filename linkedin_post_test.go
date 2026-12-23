package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLittleText(t *testing.T) {
	for in, want := range map[string]string{
		"plain, with 100% & \"quotes\"": "plain, with 100% & \"quotes\"",
		`\|{}@[]()<>#*_~`:               `\\\|\{\}\@\[\]\(\)\<\>\#\*\_\~`,
		"New (today) #SpringMenu!":      `New \(today\) {hashtag|\#|SpringMenu}!`,
		"#a #b":                         `{hashtag|\#|a} {hashtag|\#|b}`,
		"#a#b":                          `{hashtag|\#|a}\#b`,
		"#नमस्ते दुनिया":                `{hashtag|\#|नमस्ते} दुनिया`,
		"#spring_menu":                  `{hashtag|\#|spring\_menu}`,
		"We are #1, in C#sharp":         `We are \#1, in C\#sharp`,
		"https://a.example/x_y#top (b)": `https://a.example/x\_y\#top \(b\)`,
		"me@example.com":                `me\@example.com`,
		"1\ufe0f\u20e3 #\ufe0f\u20e3":   "1\ufe0f\u20e3 \\#\ufe0f\u20e3",
		"line\nbreak #end":              "line\nbreak {hashtag|\\#|end}",
	} {
		if got := littleText(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// fakeLinkedIn answers like the real API and remembers what it was asked.
type fakeLinkedIn struct {
	*httptest.Server
	mu       sync.Mutex
	calls    []string
	posts    []map[string]any
	comments []map[string]any
	files    [][]byte
	final    map[string]any
	statuses []string                        // of the video, one for each look
	fail     map[string]func() (int, string) // by path; 0 answers as usual
	upload   string                          // where files go instead
}

func (f *fakeLinkedIn) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := r.Method + " " + r.RequestURI
	f.calls = append(f.calls, call)
	body, _ := io.ReadAll(r.Body)
	if r.Method != "PUT" && (r.Header.Get("Authorization") != "Bearer TOKEN" || r.Header.Get("LinkedIn-Version") != linkedInVersion || r.Header.Get("X-Restli-Protocol-Version") != "2.0.0") {
		panic("wrong headers on " + call)
	}
	if fail := f.fail[r.URL.Path]; fail != nil {
		if status, text := fail(); status != 0 {
			http.Error(rw, text, status)
			return
		}
	}
	var in map[string]any
	if r.Method == "POST" {
		if err := json.Unmarshal(body, &in); err != nil {
			panic(err)
		}
	}
	to := f.upload
	if to == "" {
		to = f.URL
	}
	n := len(f.files) + 1
	switch {
	case r.Method == "PUT":
		if part := strings.HasPrefix(r.URL.Path, "/part"); part == (r.Header.Get("Authorization") != "") {
			panic("the login goes with pictures and PDFs, and never with a video")
		}
		f.files = append(f.files, body)
		rw.Header().Set("ETag", fmt.Sprintf(`"tag%d"`, n))
		rw.WriteHeader(201)
	case r.RequestURI == "/rest/images?action=initializeUpload":
		fmt.Fprintf(rw, `{"value":{"uploadUrl":"%s/up?secret","image":"urn:li:image:%d"}}`, to, n)
	case r.RequestURI == "/rest/documents?action=initializeUpload":
		fmt.Fprintf(rw, `{"value":{"uploadUrl":"%s/up?secret","document":"urn:li:document:%d"}}`, to, n)
	case r.RequestURI == "/rest/videos?action=initializeUpload":
		size := int(in["initializeUploadRequest"].(map[string]any)["fileSizeBytes"].(float64))
		fmt.Fprintf(rw, `{"value":{"video":"urn:li:video:9","uploadToken":"","uploadInstructions":[{"uploadUrl":"%s/part1","firstByte":0,"lastByte":3},{"uploadUrl":"%s/part2","firstByte":4,"lastByte":%d}]}}`, to, to, size-1)
	case r.RequestURI == "/rest/videos?action=finalizeUpload":
		f.final = in["finalizeUploadRequest"].(map[string]any)
	case r.RequestURI == "/rest/videos/urn%3Ali%3Avideo%3A9":
		fmt.Fprintf(rw, `{"status":%q,"processingFailureReason":"Bad sound."}`, f.statuses[0])
		f.statuses = f.statuses[1:]
	case r.RequestURI == "/rest/posts":
		f.posts = append(f.posts, in)
		rw.Header().Set("x-restli-id", "urn:li:share:77")
		rw.WriteHeader(201)
	case r.RequestURI == "/rest/socialActions/urn%3Ali%3Ashare%3A77/comments":
		f.comments = append(f.comments, in)
		rw.WriteHeader(201)
	default:
		panic("unexpected " + call)
	}
}

// on changes how a path answers.
func (f *fakeLinkedIn) on(path string, answer func() (int, string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[path] = answer
}

func (f *fakeLinkedIn) count(path string) (n int) {
	for _, c := range f.calls {
		if strings.Contains(c, path) {
			n++
		}
	}
	return n
}

// liveRig posts through the scheduler to the fake.
func liveRig(t *testing.T) (*rig, *fakeLinkedIn, linkedInPublisher) {
	r, dir := dataDir(t)
	f := &fakeLinkedIn{fail: map[string]func() (int, string){}}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	r.must(addAccounts(r.store))
	vault, err := newVault(newKey())
	r.must(err)
	app := newLinkedIn("id", "s3cret")
	app.api = f.URL
	p := linkedInPublisher{app, r.store, vault, func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
	r.s.pub, r.s.mediaDir = livePublisher{"li": p}, filepath.Join(dir, "media")
	r.must(r.store.SaveLogin("li", Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "urn:li:person:me", Name: "Maya"}, vault))
	return r, f, p
}

func (r *rig) media(name, kind string, data []byte) int64 {
	r.Helper()
	r.must(os.WriteFile(filepath.Join(r.s.mediaDir, name), data, 0o600))
	var id int64
	r.must(r.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, ?, ?) RETURNING id`, name, name, kind, len(data)).Scan(&id))
	return id
}

// goes saves a post for now, lets the scheduler work, and returns how it ended.
func (r *rig) goes(p *Post) Target {
	r.Helper()
	p.Date, p.Acc = r.clock, []string{"li"}
	r.must(r.store.SavePost(p, false))
	r.tick()
	r.tick() // the comment
	return r.target(p.ID)
}

func (r *rig) target(id int64) Target {
	r.Helper()
	posts, err := r.store.Posts()
	r.must(err)
	i := slices.IndexFunc(posts, func(q *Post) bool { return q.ID == id })
	return posts[i].Targets["li"]
}

func TestLinkedInPosts(t *testing.T) {
	r, f, _ := liveRig(t)
	one, two := pngFile(20, 10), jpegFile(10, 20, 1)
	a, b := r.media("a.png", "image", one), r.media("b.jpg", "image", two)
	pdf, film := r.media("c.pdf", "pdf", []byte("%PDF-1.4 menu")), r.media("d.mp4", "video", []byte("0123456789"))
	content := func(want string) {
		t.Helper()
		got := f.posts[len(f.posts)-1]
		var c any
		r.must(json.Unmarshal([]byte(want), &c))
		if !reflect.DeepEqual(got["content"], c) {
			t.Fatalf("got %v, want %v", got["content"], c)
		}
	}

	got := r.goes(&Post{Text: "Hello (all)", Comment: "Book (here) #now"})
	if got.Status != published || got.URL != "https://www.linkedin.com/feed/update/urn:li:share:77/" || got.Comment != published {
		t.Fatalf("%+v", got)
	}
	var want map[string]any
	r.must(json.Unmarshal([]byte(`{"author":"urn:li:person:me","commentary":"Hello \\(all\\)","visibility":"PUBLIC","lifecycleState":"PUBLISHED","isReshareDisabledByAuthor":false,
		"distribution":{"feedDistribution":"MAIN_FEED","targetEntities":[],"thirdPartyDistributionChannels":[]}}`), &want))
	if !reflect.DeepEqual(f.posts[0], want) {
		t.Fatalf("got %v", f.posts[0])
	}
	r.must(json.Unmarshal([]byte(`{"actor":"urn:li:person:me","object":"urn:li:share:77","message":{"text":"Book (here) #now"}}`), &want))
	delete(want, "author")
	for _, k := range []string{"actor", "object", "message"} {
		if !reflect.DeepEqual(f.comments[0][k], want[k]) {
			t.Fatalf("got %v", f.comments[0])
		}
	}

	r.goes(&Post{Text: "One", Media: []int64{a}, Alt: map[int64]string{a: "A red kettle"}})
	content(`{"media":{"id":"urn:li:image:1","altText":"A red kettle"}}`)
	if !bytes.Equal(f.files[0], one) {
		t.Fatal("the picture was changed on the way")
	}
	r.goes(&Post{Text: "Two", Media: []int64{b, a}, Alt: map[int64]string{a: "A red kettle"}})
	content(`{"multiImage":{"images":[{"id":"urn:li:image:2"},{"id":"urn:li:image:3","altText":"A red kettle"}]}}`)
	if !bytes.Equal(f.files[1], two) || !bytes.Equal(f.files[2], one) {
		t.Fatal("wrong order")
	}
	r.goes(&Post{Text: "Menu", Media: []int64{pdf}, Options: Options{Title: "Spring (menu)"}})
	content(`{"media":{"id":"urn:li:document:4","title":"Spring (menu)"}}`)
	r.goes(&Post{Text: "Swipe", Media: []int64{a, b}, Options: Options{Title: "Two photos", Carousel: true}})
	content(`{"media":{"id":"urn:li:document:5","title":"Two photos"}}`)
	if !bytes.HasPrefix(f.files[4], []byte("%PDF")) {
		t.Fatal("the carousel is not a PDF")
	}
	f.statuses = []string{"WAITING_UPLOAD", "PROCESSING", "AVAILABLE"}
	if got := r.goes(&Post{Text: "Film", Media: []int64{film}}); got.Status != published || len(f.statuses) != 0 {
		t.Fatalf("%+v, left %v", got, f.statuses)
	}
	content(`{"media":{"id":"urn:li:video:9"}}`)
	if string(f.files[5]) != "0123" || string(f.files[6]) != "456789" || fmt.Sprint(f.final["uploadedPartIds"]) != "[tag6 tag7]" || f.final["video"] != "urn:li:video:9" {
		t.Fatalf("%q %v", f.files[5:], f.final)
	}
	f.on("/rest/videos/urn:li:video:9", func() (int, string) { return 403, `{"message":"no"}` })
	if got := r.goes(&Post{Text: "Film two", Media: []int64{film}}); got.Status != published {
		t.Fatalf("a profile that may not look at its video: %+v", got)
	}
	f.on("/rest/videos/urn:li:video:9", nil)
	f.statuses = []string{"PROCESSING_FAILED"}
	if got := r.goes(&Post{Text: "Film three", Media: []int64{film}}); got.Status != failed || !strings.Contains(got.Error, "Bad sound.") {
		t.Fatalf("%+v", got)
	}
	if len(f.posts) != 7 {
		t.Fatal(len(f.posts), "posts")
	}
}

func TestLinkedInAnswers(t *testing.T) {
	for _, c := range []struct {
		status       int
		answer, want string
		says         string
	}{
		{400, `{"code":"FIELD_LENGTH_TOO_LONG","message":"commentary"}`, failed, "FIELD_LENGTH_TOO_LONG commentary"},
		{400, `{"code":"MEDIA_ASSET_WAITING_UPLOAD"}`, scheduled, "still processing"},
		{401, `{"code":"REVOKED_ACCESS_TOKEN"}`, failed, "login has ended"},
		{403, `{"message":"Not enough permissions"}`, failed, "Share on LinkedIn"},
		{409, `{}`, unknown, "may or may not"},
		{422, `{"message":"Content is a duplicate of urn:li:share:5"}`, unknown, "urn:li:share:5"},
		{426, `{"code":"NONEXISTENT_VERSION"}`, failed, "Update Tapal"},
		{429, `{}`, scheduled, "150"},
		{302, ``, unknown, "may or may not"},
		{500, `<html>`, unknown, "may or may not"},
		{503, `{}`, unknown, "may or may not"},
	} {
		r, f, _ := liveRig(t)
		f.on("/rest/posts", func() (int, string) { return c.status, c.answer })
		got := r.goes(&Post{Text: "Hello"})
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "TOKEN") && c.status != 401 {
			t.Errorf("%d: %+v", c.status, got)
		}
		// Without a clear answer it is never sent again, whatever happens later.
		r.clock = r.clock.Add(5 * time.Minute)
		r.tick()
		r.tick()
		if n := f.count("POST /rest/posts"); c.want != scheduled && n != 1 {
			t.Errorf("%d: sent %d times", c.status, n)
		}
		var ended bool
		r.must(r.store.db.QueryRow(`SELECT expires_at <= ? FROM accounts WHERE id = 'li'`, time.Now().UnixMilli()).Scan(&ended))
		if ended != (c.status == 401) {
			t.Errorf("%d: login ended is %v", c.status, ended)
		}
	}

	r, f, _ := liveRig(t)
	f.on("/rest/posts", func() (int, string) { panic(http.ErrAbortHandler) }) // the line goes dead after it was sent
	if got := r.goes(&Post{Text: "Hello"}); got.Status != unknown || f.count("POST /rest/posts") != 1 {
		t.Fatalf("%+v", got)
	}
	r, f, _ = liveRig(t)
	f.Close() // nobody there, so certainly not posted
	if got := r.goes(&Post{Text: "Hello"}); got.Status != scheduled || !strings.Contains(got.Error, "could not reach LinkedIn") {
		t.Fatalf("%+v", got)
	}
	r, f, _ = liveRig(t)
	f.on("/rest/socialActions/urn:li:share:77/comments", func() (int, string) { return 403, `{}` })
	if got := r.goes(&Post{Text: "Hello", Comment: "Hi"}); got.Status != published || got.Comment != failed || !strings.Contains(got.CommentError, "yourself") || len(f.posts) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestLinkedInUploadGoesOn(t *testing.T) {
	r, f, p := liveRig(t)
	a, b := r.media("a.png", "image", pngFile(20, 10)), r.media("b.png", "image", pngFile(30, 10))
	puts := 0
	f.on("/up", func() (int, string) {
		if puts++; puts == 2 {
			return 500, ""
		}
		return 0, ""
	})
	got := r.goes(&Post{Text: "Two", Media: []int64{a, b}})
	if got.Status != scheduled || strings.Contains(got.Error, "secret") {
		t.Fatalf("%+v", got)
	}
	r.clock = r.clock.Add(5 * time.Minute)
	r.tick()
	if puts != 3 || len(f.posts) != 1 {
		t.Fatal("the first picture was uploaded again, or the post did not go out:", puts, len(f.posts))
	}

	f.on("/up", func() (int, string) { panic(http.ErrAbortHandler) }) // upload addresses are secret, and this error is shown
	if got := r.goes(&Post{Text: "Three", Media: []int64{a}}); got.Status != scheduled || got.Error == "" || strings.Contains(got.Error, "secret") {
		t.Fatalf("%+v", got)
	}
	f.on("/up", func() (int, string) { puts++; return 0, "" })

	// Files that were uploaded for someone else are of no use.
	var kept string
	j := Job{Account: "li", Media: []int64{a}, Files: []string{filepath.Join(r.s.mediaDir, "a.png")}, Prepared: `{"owner":"urn:li:person:other","kind":"images","ids":["urn:li:image:50"],"ready":true}`, Keep: func(s string) error { kept = s; return nil }}
	r.must(p.Prepare(t.Context(), j))
	if puts != 4 || strings.Contains(kept, "image:50") {
		t.Fatal(puts, kept)
	}
	var no Rejected
	if _, err := p.Publish(t.Context(), j); !errors.As(err, &no) {
		t.Fatal(err)
	}

	// The login and the files go to LinkedIn only.
	stranger := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a stranger got the file") }))
	defer stranger.Close()
	f.upload, j.Prepared = stranger.URL, ""
	if err := p.Prepare(t.Context(), j); err == nil {
		t.Fatal("uploaded to a stranger")
	}
}

func TestDisconnectStopsWaitingPosts(t *testing.T) {
	r, f, p := liveRig(t)
	r.on(f, "/rest/socialActions/urn:li:share:77/comments", 429)
	if got := r.goes(&Post{Text: "Out", Comment: "Later"}); got.Comment != scheduled {
		t.Fatalf("%+v", got)
	}
	r.on(f, "/rest/socialActions/urn:li:share:77/comments", 0)
	wait := &Post{Date: r.clock.Add(2 * time.Hour), Text: "Waiting", Acc: []string{"li", "x"}}
	r.must(r.store.SavePost(wait, false))
	idea := &Post{Date: r.clock.Add(2 * time.Hour), Text: "Draft", Acc: []string{"li"}}
	r.must(r.store.SavePost(idea, true))
	r.must(r.store.ForgetLogin("li"))
	r.must(r.store.SaveLogin("li", Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "urn:li:person:other", Name: "Someone else"}, p.vault))
	r.clock = r.clock.Add(2 * time.Hour)
	r.tick()
	r.tick()
	if len(f.posts) != 1 || len(f.comments) != 0 {
		t.Fatal("went out under another name:", f.posts, f.comments)
	}
	if got := r.target(wait.ID); got.Status != failed || !strings.Contains(got.Error, "disconnected") {
		t.Fatalf("%+v", got)
	}
	posts, err := r.store.Posts()
	r.must(err)
	for _, q := range posts {
		if q.ID == idea.ID && q.Status != draft {
			t.Fatal("the draft is now", q.Status)
		}
	}
}

func (r *rig) on(f *fakeLinkedIn, path string, status int) {
	f.on(path, func() (int, string) { return status, "{}" })
}

func TestLiveLogins(t *testing.T) {
	r, f, p := liveRig(t)
	set := func(expires time.Time) {
		r.must(r.store.SaveLogin("li", Login{Token: "TOKEN", Expires: expires, ID: "urn:li:person:me", Name: "Maya"}, p.vault))
	}
	set(time.Now().Add(-time.Minute))
	if got := r.goes(&Post{Text: "Late"}); got.Status != failed || !strings.Contains(got.Error, "has ended") {
		t.Fatalf("%+v", got)
	}
	r.must(r.store.ForgetLogin("li"))
	if got := r.goes(&Post{Text: "Nobody"}); got.Status != failed || !strings.Contains(got.Error, "not connected") {
		t.Fatalf("%+v", got)
	}
	set(time.Now().Add(time.Hour))
	other, _ := newVault(newKey())
	p.vault = other
	r.s.pub = livePublisher{"li": p}
	if got := r.goes(&Post{Text: "New key"}); got.Status != failed || !strings.Contains(got.Error, "TAPAL_SECRET_KEY") {
		t.Fatalf("%+v", got)
	}
	q := &Post{Date: r.clock, Text: "Elsewhere", Acc: []string{"x"}}
	r.must(r.store.SavePost(q, false))
	r.tick()
	posts, err := r.store.Posts()
	r.must(err)
	for _, s := range posts {
		if s.ID == q.ID && (s.Status != failed || !strings.Contains(s.Targets["x"].Error, "cannot post to X yet")) {
			t.Fatalf("%+v", s.Targets["x"])
		}
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}

	// The page is told before anything is scheduled.
	w := &Web{store: r.store, password: "correct horse", mediaDir: r.s.mediaDir, live: true}
	c := &client{T: t, h: w.Handler()}
	c.login("correct horse")
	body := strings.Replace(postJSON(time.Hour, "hi", ""), `"fb"`, `"li"`, 1)
	c.want(c.do("GET", "/state", ""), 200, `"live":true`)
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", "")), 400, "Facebook is not connected")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", `,"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", body), 200, "")
	set(time.Now().Add(-time.Minute))
	c.want(c.do("POST", "/posts", body), 400, "login has ended")
}
