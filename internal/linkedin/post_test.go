package linkedin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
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
	cover    []byte
	listed   string                          // the newest posts of the Page
	stats    string                          // of posts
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
	if r.Method != "PUT" && (r.Header.Get("Authorization") != "Bearer TOKEN" || r.Header.Get("LinkedIn-Version") != version || r.Header.Get("X-Restli-Protocol-Version") != "2.0.0") {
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
	case r.RequestURI == "/cover":
		if r.Header.Get("Media-Type-Family") != "STILLIMAGE" || r.Header.Get("Authorization") != "" || f.final != nil {
			panic("the cover goes with its own header, without the login, and before the video is finished")
		}
		f.cover = body
		rw.WriteHeader(201)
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
		ask, cover := in["initializeUploadRequest"].(map[string]any), ""
		if ask["uploadThumbnail"] == true {
			cover = to + "/cover"
		}
		size := int(ask["fileSizeBytes"].(float64))
		fmt.Fprintf(rw, `{"value":{"thumbnailUploadUrl":%q,"video":"urn:li:video:9","uploadToken":"","uploadInstructions":[{"uploadUrl":"%s/part1","firstByte":0,"lastByte":3},{"uploadUrl":"%s/part2","firstByte":4,"lastByte":%d}]}}`, cover, to, to, size-1)
	case r.RequestURI == "/rest/videos?action=finalizeUpload":
		f.final = in["finalizeUploadRequest"].(map[string]any)
	case r.RequestURI == "/rest/videos/urn%3Ali%3Avideo%3A9":
		fmt.Fprintf(rw, `{"status":%q,"processingFailureReason":"Bad sound."}`, f.statuses[0])
		f.statuses = f.statuses[1:]
	case r.Method == "GET" && (strings.HasPrefix(r.RequestURI, "/rest/images/urn%3Ali%3Aimage%3A") || strings.HasPrefix(r.RequestURI, "/rest/documents/urn%3Ali%3Adocument%3A")):
		fmt.Fprintf(rw, `{"status":%q}`, f.statuses[0])
		f.statuses = f.statuses[1:]
	case r.RequestURI == "/rest/posts?q=author&author=urn%3Ali%3Aorganization%3A5&count=25&sortBy=CREATED":
		if r.Header.Get("X-RestLi-Method") != "FINDER" {
			panic("searching needs its own header")
		}
		fmt.Fprintf(rw, `{"elements":[%s]}`, f.listed)
	case r.URL.Path == "/rest/organizationalEntityShareStatistics":
		if r.Header.Get("X-RestLi-Method") != "FINDER" {
			panic("searching needs its own header")
		}
		fmt.Fprintf(rw, `{"elements":[%s]}`, f.stats)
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
func liveRig(t *testing.T) (*testkit.Rig, *fakeLinkedIn, Publisher) {
	r, dir := testkit.DataDir(t)
	f := &fakeLinkedIn{fail: map[string]func() (int, string){}}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	r.Must(store.AddAccounts(r.Store))
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	app := New("id", "s3cret")
	app.API = f.URL
	p := Publisher{app, r.Store, vault, func(ctx context.Context, _ time.Duration) error { return ctx.Err() }}
	r.S.Pub, r.S.MediaDir = schedule.Live{"li": p}, filepath.Join(dir, "media")
	r.Must(r.Store.SaveLogin("li", post.Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "urn:li:person:me", Name: "Maya"}, vault))
	return r, f, p
}

func TestLinkedInPosts(t *testing.T) {
	r, f, _ := liveRig(t)
	one, two := pictures.PngFile(20, 10), pictures.JpegFile(10, 20, 1)
	a, b := r.Media("a.png", "image", one), r.Media("b.jpg", "image", two)
	pdf, film := r.Media("c.pdf", "pdf", []byte("%PDF-1.4 menu")), r.Media("d.mp4", "video", []byte("0123456789"))
	content := func(want string) {
		t.Helper()
		got := f.posts[len(f.posts)-1]
		var c any
		r.Must(json.Unmarshal([]byte(want), &c))
		if !reflect.DeepEqual(got["content"], c) {
			t.Fatalf("got %v, want %v", got["content"], c)
		}
	}

	got := r.Goes("li", &post.Post{Text: "Hello (all)", Comment: "Book (here) #now"})
	if got.Status != store.Published || got.URL != "https://www.linkedin.com/feed/update/urn:li:share:77/" || got.Comment != store.Published {
		t.Fatalf("%+v", got)
	}
	var want map[string]any
	r.Must(json.Unmarshal([]byte(`{"author":"urn:li:person:me","commentary":"Hello \\(all\\)","visibility":"PUBLIC","lifecycleState":"PUBLISHED","isReshareDisabledByAuthor":false,
		"distribution":{"feedDistribution":"MAIN_FEED","targetEntities":[],"thirdPartyDistributionChannels":[]}}`), &want))
	if !reflect.DeepEqual(f.posts[0], want) {
		t.Fatalf("got %v", f.posts[0])
	}
	r.Must(json.Unmarshal([]byte(`{"actor":"urn:li:person:me","object":"urn:li:share:77","message":{"text":"Book (here) #now"}}`), &want))
	delete(want, "author")
	for _, k := range []string{"actor", "object", "message"} {
		if !reflect.DeepEqual(f.comments[0][k], want[k]) {
			t.Fatalf("got %v", f.comments[0])
		}
	}

	r.Goes("li", &post.Post{Text: "One", Media: []int64{a}, Alt: map[int64]string{a: "A red kettle"}})
	content(`{"media":{"id":"urn:li:image:1","altText":"A red kettle"}}`)
	if !bytes.Equal(f.files[0], one) {
		t.Fatal("the picture was changed on the way")
	}
	r.Goes("li", &post.Post{Text: "Two", Media: []int64{b, a}, Alt: map[int64]string{a: "A red kettle"}})
	content(`{"multiImage":{"images":[{"id":"urn:li:image:2"},{"id":"urn:li:image:3","altText":"A red kettle"}]}}`)
	if !bytes.Equal(f.files[1], two) || !bytes.Equal(f.files[2], one) {
		t.Fatal("wrong order")
	}
	f.statuses = []string{"PROCESSING", "AVAILABLE", "AVAILABLE"}
	r.Goes("li", &post.Post{Text: "Menu", Media: []int64{pdf}, Options: post.Options{Title: "Spring (menu)"}})
	content(`{"media":{"id":"urn:li:document:4","title":"Spring (menu)"}}`)
	r.Goes("li", &post.Post{Text: "Swipe", Media: []int64{a, b}, Options: post.Options{Title: "Two photos", Carousel: true}})
	content(`{"media":{"id":"urn:li:document:5","title":"Two photos"}}`)
	if !bytes.HasPrefix(f.files[4], []byte("%PDF")) {
		t.Fatal("the carousel is not a PDF")
	}
	f.statuses = []string{"WAITING_UPLOAD", "PROCESSING", "AVAILABLE"}
	if got := r.Goes("li", &post.Post{Text: "Film", Media: []int64{film}}); got.Status != store.Published || len(f.statuses) != 0 {
		t.Fatalf("%+v, left %v", got, f.statuses)
	}
	content(`{"media":{"id":"urn:li:video:9"}}`)
	if string(f.files[5]) != "0123" || string(f.files[6]) != "456789" || fmt.Sprint(f.final["uploadedPartIds"]) != "[tag6 tag7]" || f.final["video"] != "urn:li:video:9" {
		t.Fatalf("%q %v", f.files[5:], f.final)
	}
	f.on("/rest/videos/urn:li:video:9", func() (int, string) { return 403, `{"message":"no"}` })
	if got := r.Goes("li", &post.Post{Text: "Film two", Media: []int64{film}}); got.Status != store.Published {
		t.Fatalf("a profile that may not look at its video: %+v", got)
	}
	f.on("/rest/videos/urn:li:video:9", nil)
	f.statuses = []string{"PROCESSING_FAILED"}
	if got := r.Goes("li", &post.Post{Text: "Film three", Media: []int64{film}}); got.Status != store.Failed || !strings.Contains(got.Error, "Bad sound.") {
		t.Fatalf("%+v", got)
	}
	if len(f.posts) != 7 {
		t.Fatal(len(f.posts), "posts")
	}
}

func TestLinkedInOptions(t *testing.T) {
	r, f, _ := liveRig(t)
	r.Goes("li", &post.Post{Text: "For friends", Options: post.Options{Connections: true}})
	r.Goes("li", &post.Post{Text: "Stays here", Options: post.Options{NoReposts: true}})
	for i, want := range []string{"CONNECTIONS false", "PUBLIC true"} {
		if got := fmt.Sprint(f.posts[i]["visibility"], " ", f.posts[i]["isReshareDisabledByAuthor"]); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}

	film, jpg := r.Media("d.mp4", "video", []byte("0123456789")), pictures.JpegFile(10, 20, 1)
	goes := func(cover int64) post.Target {
		f.final, f.cover, f.statuses = nil, nil, []string{"AVAILABLE"}
		return r.Goes("li", &post.Post{Text: "Film", Media: []int64{film}, Options: post.Options{Cover: cover}})
	}
	if got := goes(r.Media("c.jpg", "image", jpg)); got.Status != store.Published || !bytes.Equal(f.cover, jpg) {
		t.Fatalf("%+v, cover %.20q", got, f.cover)
	}
	cover := r.Media("c.png", "image", pictures.PngFile(20, 10))
	if got := goes(cover); got.Status != store.Published || !bytes.HasPrefix(f.cover, []byte("\xff\xd8")) {
		t.Fatalf("a PNG cover has to become a JPEG: %+v, cover %.20q", got, f.cover)
	}
	var big bytes.Buffer
	r.Must(png.Encode(&big, noise(1200, 900)))
	if got := goes(r.Media("big.png", "image", big.Bytes())); got.Status != store.Published || len(f.cover) == 0 || len(f.cover) > 2<<20 || big.Len() < 2<<20 {
		t.Fatalf("a cover can have 2 MB: %+v, %d of %d", got, len(f.cover), big.Len())
	}
	sent := len(f.posts)
	f.on("/cover", func() (int, string) { return 500, "" })
	if got := goes(cover); got.Status != store.Scheduled || !strings.Contains(got.Error, "video cover") || len(f.posts) != sent {
		t.Fatalf("without its cover it has to wait: %+v", got)
	}
}

func noise(w, h int) image.Image {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	x := uint32(1)
	for i := range m.Pix {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		m.Pix[i] = byte(x) | byte(255*(i%4/3)) // no see-through pixels
	}
	return m
}

// A PDF that LinkedIn cannot read must not become a post that nobody sees. If a profile may not look, Tapal only waits.
func TestLinkedInPDFs(t *testing.T) {
	for _, c := range []struct {
		status int
		want   string
	}{{0, store.Failed}, {403, store.Published}, {404, store.Published}} {
		r, f, _ := liveRig(t)
		f.statuses = []string{"PROCESSING_FAILED"}
		f.on("/rest/documents/urn:li:document:1", func() (int, string) { return c.status, "" })
		got := r.Goes("li", &post.Post{Text: "Menu", Media: []int64{r.Media("m.pdf", "pdf", []byte("%PDF-1.4"))}, Options: post.Options{Title: "Menu"}})
		if got.Status != c.want {
			t.Errorf("%d: %+v", c.status, got)
		}
	}
}

func TestLinkedInAnswers(t *testing.T) {
	for _, c := range []struct {
		status       int
		answer, want string
		says         string
	}{
		{400, `{"code":"FIELD_LENGTH_TOO_LONG","message":"commentary"}`, store.Failed, "FIELD_LENGTH_TOO_LONG commentary"},
		{400, `{"code":"MEDIA_ASSET_WAITING_UPLOAD"}`, store.Scheduled, "still processing"},
		{401, `{"code":"REVOKED_ACCESS_TOKEN"}`, store.Failed, "login has ended"},
		{403, `{"message":"Not enough permissions"}`, store.Failed, "Share on LinkedIn"},
		{409, `{}`, store.Unknown, "may or may not"},
		{422, `{"message":"Content is a duplicate of urn:li:share:5"}`, store.Unknown, "urn:li:share:5"},
		{426, `{"code":"NONEXISTENT_VERSION"}`, store.Failed, "Update Tapal"},
		{429, `{}`, store.Scheduled, "midnight UTC"},
		{302, ``, store.Unknown, "may or may not"},
		{500, `<html>`, store.Unknown, "may or may not"},
		{503, `{}`, store.Unknown, "may or may not"},
	} {
		r, f, _ := liveRig(t)
		f.on("/rest/posts", func() (int, string) { return c.status, c.answer })
		got := r.Goes("li", &post.Post{Text: "Hello"})
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "TOKEN") && c.status != 401 {
			t.Errorf("%d: %+v", c.status, got)
		}
		// Without a clear answer it is never sent again, whatever happens later.
		r.Clock = r.Clock.Add(5 * time.Minute)
		r.Tick()
		r.Tick()
		if n := f.count("POST /rest/posts"); c.want != store.Scheduled && n != 1 {
			t.Errorf("%d: sent %d times", c.status, n)
		}
		var ended bool
		r.Must(r.Store.DB.QueryRow(`SELECT expires_at <= ? FROM accounts WHERE id = 'li'`, time.Now().UnixMilli()).Scan(&ended))
		if ended != (c.status == 401) {
			t.Errorf("%d: login ended is %v", c.status, ended)
		}
	}

	r, f, _ := liveRig(t)
	f.on("/rest/posts", func() (int, string) { panic(http.ErrAbortHandler) }) // the line goes dead after it was sent
	if got := r.Goes("li", &post.Post{Text: "Hello"}); got.Status != store.Unknown || f.count("POST /rest/posts") != 1 {
		t.Fatalf("%+v", got)
	}
	r, f, _ = liveRig(t)
	f.Close() // nobody there, so certainly not posted
	if got := r.Goes("li", &post.Post{Text: "Hello"}); got.Status != store.Scheduled || !strings.Contains(got.Error, "could not reach LinkedIn") {
		t.Fatalf("%+v", got)
	}
	r, f, _ = liveRig(t)
	f.on("/rest/socialActions/urn:li:share:77/comments", func() (int, string) { return 403, `{}` })
	if got := r.Goes("li", &post.Post{Text: "Hello", Comment: "Hi"}); got.Status != store.Published || got.Comment != store.Failed || !strings.Contains(got.CommentError, "yourself") || len(f.posts) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestLinkedInUploadGoesOn(t *testing.T) {
	r, f, p := liveRig(t)
	a, b := r.Media("a.png", "image", pictures.PngFile(20, 10)), r.Media("b.png", "image", pictures.PngFile(30, 10))
	puts := 0
	f.on("/up", func() (int, string) {
		if puts++; puts == 2 {
			return 500, ""
		}
		return 0, ""
	})
	got := r.Goes("li", &post.Post{Text: "Two", Media: []int64{a, b}})
	if got.Status != store.Scheduled || strings.Contains(got.Error, "secret") {
		t.Fatalf("%+v", got)
	}
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Tick()
	if puts != 3 || len(f.posts) != 1 {
		t.Fatal("the first picture was uploaded again, or the post did not go out:", puts, len(f.posts))
	}

	f.on("/up", func() (int, string) { panic(http.ErrAbortHandler) }) // upload addresses are secret, and this error is shown
	if got := r.Goes("li", &post.Post{Text: "Three", Media: []int64{a}}); got.Status != store.Scheduled || got.Error == "" || strings.Contains(got.Error, "secret") {
		t.Fatalf("%+v", got)
	}
	f.on("/up", func() (int, string) { puts++; return 0, "" })

	// Files that were uploaded for someone else are of no use.
	var kept string
	j := post.Job{Account: "li", Media: []int64{a}, Files: []string{filepath.Join(r.S.MediaDir, "a.png")}, Prepared: `{"owner":"urn:li:person:other","kind":"images","ids":["urn:li:image:50"],"ready":true}`, Keep: func(s string) error { kept = s; return nil }}
	r.Must(p.Prepare(t.Context(), j))
	if puts != 4 || strings.Contains(kept, "image:50") {
		t.Fatal(puts, kept)
	}
	var no post.Rejected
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
	f.on("/rest/socialActions/urn:li:share:77/comments", func() (int, string) { return 429, "{}" })
	if got := r.Goes("li", &post.Post{Text: "Out", Comment: "Later"}); got.Comment != store.Scheduled {
		t.Fatalf("%+v", got)
	}
	f.on("/rest/socialActions/urn:li:share:77/comments", func() (int, string) { return 0, "{}" })
	wait := &post.Post{Date: r.Clock.Add(2 * time.Hour), Text: "Waiting", Acc: []string{"li", "x"}}
	r.Must(r.Store.SavePost(wait, false))
	idea := &post.Post{Date: r.Clock.Add(2 * time.Hour), Text: "Draft", Acc: []string{"li"}}
	r.Must(r.Store.SavePost(idea, true))
	r.Must(r.Store.ForgetLogin("li"))
	r.Must(r.Store.SaveLogin("li", post.Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "urn:li:person:other", Name: "Someone else"}, p.vault))
	r.Clock = r.Clock.Add(2 * time.Hour)
	r.Tick()
	r.Tick()
	if len(f.posts) != 1 || len(f.comments) != 0 {
		t.Fatal("went out under another name:", f.posts, f.comments)
	}
	if got := r.Target("li", wait.ID); got.Status != store.Failed || !strings.Contains(got.Error, "disconnected") {
		t.Fatalf("%+v", got)
	}
	posts, err := r.Store.Posts()
	r.Must(err)
	for _, q := range posts {
		if q.ID == idea.ID && q.Status != store.Draft {
			t.Fatal("the draft is now", q.Status)
		}
	}
}

func TestLiveLogins(t *testing.T) {
	r, f, p := liveRig(t)
	set := func(expires time.Time) {
		r.Must(r.Store.SaveLogin("li", post.Login{Token: "TOKEN", Expires: expires, ID: "urn:li:person:me", Name: "Maya"}, p.vault))
	}
	set(time.Now().Add(-time.Minute))
	if got := r.Goes("li", &post.Post{Text: "Late"}); got.Status != store.Failed || !strings.Contains(got.Error, "has ended") {
		t.Fatalf("%+v", got)
	}
	r.Must(r.Store.ForgetLogin("li"))
	if got := r.Goes("li", &post.Post{Text: "Nobody"}); got.Status != store.Failed || !strings.Contains(got.Error, "not connected") {
		t.Fatalf("%+v", got)
	}
	set(time.Now().Add(time.Hour))
	other, _ := store.NewVault(store.NewKey())
	p.vault = other
	r.S.Pub = schedule.Live{"li": p}
	if got := r.Goes("li", &post.Post{Text: "New key"}); got.Status != store.Failed || !strings.Contains(got.Error, "TAPAL_SECRET_KEY") {
		t.Fatalf("%+v", got)
	}
	q := &post.Post{Date: r.Clock, Text: "Elsewhere", Acc: []string{"x"}}
	r.Must(r.Store.SavePost(q, false))
	r.Tick()
	posts, err := r.Store.Posts()
	r.Must(err)
	for _, s := range posts {
		if s.ID == q.ID && (s.Status != store.Failed || !strings.Contains(s.Targets["x"].Error, "cannot post to X yet")) {
			t.Fatalf("%+v", s.Targets["x"])
		}
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}
