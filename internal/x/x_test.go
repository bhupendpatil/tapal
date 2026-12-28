package x

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

// fakeX answers like the real API and remembers what it was asked. Files get the ids 501, 502 and so on.
type fakeX struct {
	*httptest.Server
	t         *testing.T
	store     *store.Store
	vault     cipher.AEAD
	mu        sync.Mutex
	logins    int // how often the login was renewed; the tokens are A0 and R0, then A1 and R1
	calls     []string
	started   []map[string]any
	files     map[string][]byte
	chunks    []int
	alts      []map[string]any
	posts     []map[string]any
	keys      []string
	lasts     int
	statuses  []string // of a video, one for each look
	listed    string
	readQuery url.Values
	fail      map[string]func() (int, string) // 0 answers as usual, -1 hangs up
	after     string
}

func (f *fakeX) count(call string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == call {
			n++
		}
	}
	return n
}

func (f *fakeX) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := r.Method + " " + r.URL.Path
	f.calls = append(f.calls, call)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	answer := func(status int, text string) {
		rw.Header().Set("x-request-id", "req-1")
		if f.after != "" {
			rw.Header().Set("retry-after", f.after)
		}
		rw.WriteHeader(status)
		fmt.Fprint(rw, text)
	}
	if fail := f.fail[call]; fail != nil {
		switch status, text := fail(); status {
		case 0:
		case -1:
			conn, _, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				f.t.Error(err)
				return
			}
			conn.Close()
			return
		default:
			answer(status, text)
			return
		}
	}
	if call == "POST /2/oauth2/token" {
		id, secret, _ := r.BasicAuth()
		if r.ParseForm(); id != "app" || secret != "s3cret" || r.Form.Get("grant_type") != "refresh_token" {
			f.t.Error("wrong refresh", r.Form)
		}
		if r.Form.Get("refresh_token") != fmt.Sprint("R", f.logins) {
			answer(400, `{"error":"invalid_grant","error_description":"used"}`)
			return
		}
		f.logins++
		answer(200, fmt.Sprintf(`{"access_token":"A%d","refresh_token":"R%d","expires_in":7200}`, f.logins, f.logins))
		return
	}
	if r.Header.Get("Authorization") != fmt.Sprint("Bearer A", f.logins) {
		answer(401, `{"title":"Unauthorized"}`)
		return
	}
	if l, err := f.store.Login("x", f.vault); err != nil || !strings.Contains(l.Token, fmt.Sprintf(`"A%d"`, f.logins)) {
		f.t.Error("a token was used before it was saved")
	}
	var in map[string]any
	if r.Header.Get("Content-Type") == "application/json" {
		if err := json.Unmarshal(body, &in); err != nil {
			f.t.Error(err)
		}
	}
	id := strings.Split(strings.TrimPrefix(r.URL.Path, "/2/media/upload/"), "/")[0]
	state := func() string {
		out := fmt.Sprintf(`"id":%q,"expires_after_secs":%d`, id, f.lasts)
		if n, err := strconv.Atoi(id); err == nil && f.started[n-501]["media_category"] == "tweet_video" {
			out += `,"processing_info":` + f.statuses[0]
			f.statuses = f.statuses[1:]
		}
		return `{"data":{` + out + `}}`
	}
	switch {
	case call == "POST /2/media/upload/initialize":
		f.started = append(f.started, in)
		answer(200, fmt.Sprintf(`{"data":{"id":"%d"}}`, 500+len(f.started)))
	case strings.HasSuffix(call, "/append"):
		file, _, err := r.FormFile("media")
		if err != nil {
			f.t.Error(err)
			return
		}
		data, _ := io.ReadAll(file)
		n, _ := strconv.Atoi(r.FormValue("segment_index"))
		if n*chunk != len(f.files[id]) {
			f.t.Error("chunk", n, "after", len(f.files[id]), "bytes")
		}
		f.files[id] = append(f.files[id], data...)
		f.chunks = append(f.chunks, len(data))
		answer(200, `{}`)
	case strings.HasSuffix(call, "/finalize"):
		answer(200, state())
	case call == "GET /2/media/upload":
		if id = r.URL.Query().Get("media_id"); r.URL.Query().Get("command") != "STATUS" {
			f.t.Error(r.URL)
		}
		answer(200, state())
	case call == "POST /2/media/metadata":
		f.alts = append(f.alts, in)
		answer(200, `{}`)
	case call == "POST /2/tweets":
		f.posts, f.keys = append(f.posts, in), append(f.keys, r.Header.Get("Idempotency-Key"))
		answer(201, fmt.Sprintf(`{"data":{"id":"%d","text":"x"}}`, 900+len(f.posts)))
	case call == "GET /2/users/17/tweets":
		f.readQuery = r.URL.Query()
		answer(200, f.listed)
	default:
		f.t.Error("unexpected", call)
	}
}

type rig struct {
	*testkit.Rig
	f     *fakeX
	p     Publisher
	waits []time.Duration
}

func newRig(t *testing.T) *rig {
	base, dir := testkit.DataDir(t)
	r := &rig{Rig: base}
	r.Must(store.AddAccounts(r.Store))
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	r.f = &fakeX{t: t, store: r.Store, vault: vault, files: map[string][]byte{}, lasts: 86400, fail: map[string]func() (int, string){}}
	r.f.Server = httptest.NewServer(r.f)
	t.Cleanup(r.f.Close)
	app := New("app", "s3cret", r.Store, vault)
	app.API = r.f.URL
	r.p = NewPublisher(app)
	r.p.now = func() time.Time { return r.Clock }
	r.p.wait = func(ctx context.Context, d time.Duration) error { r.waits = append(r.waits, d); return ctx.Err() }
	r.S.Pub, r.S.MediaDir = schedule.Live{"x": r.p}, filepath.Join(dir, "media")
	r.login(2 * time.Hour)
	return r
}

// login connects the account with an access token that ends soon or later.
func (r *rig) login(lasts time.Duration) {
	r.Helper()
	l, err := tokens{fmt.Sprint("A", r.f.logins), fmt.Sprint("R", r.f.logins), time.Now().Add(lasts)}.login("17", "@fern")
	r.Must(err)
	r.Must(r.Store.SaveLogin("x", l, r.f.vault))
}

func (r *rig) spent(want int64) {
	r.Helper()
	if got, _, err := r.Store.Costs(r.Clock); err != nil || got != want {
		r.Errorf("spent %d, want %d (%v)", got, want, err)
	}
}

func (r *rig) once(call string, status int, text string) {
	done := false
	r.f.fail[call] = func() (int, string) {
		if done {
			return 0, ""
		}
		done = true
		return status, text
	}
}

func gifFile() []byte {
	var b bytes.Buffer
	gif.Encode(&b, image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White}), nil)
	return b.Bytes()
}

func TestLogin(t *testing.T) {
	r := newRig(t)
	var form url.Values
	scope, refresh, status, who := strings.Join(scopes, " "), "R", 200, 200
	fake := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/2/users/me" {
			if q.Header.Get("Authorization") != "Bearer A" {
				t.Error("wrong token")
			}
			rw.WriteHeader(who)
			io.WriteString(rw, `{"data":{"id":"17","username":"fern"}}`)
			return
		}
		id, secret, _ := q.BasicAuth()
		if q.ParseForm(); q.URL.Path != "/2/oauth2/token" || id != "app" || secret != "s3cret" || q.URL.RawQuery != "" {
			t.Error("wrong request for tokens")
		}
		form = q.PostForm
		if rw.WriteHeader(status); status != 200 {
			io.WriteString(rw, `{"error":"invalid_request","error_description":"The code was invalid."}`)
			return
		}
		fmt.Fprintf(rw, `{"access_token":"A","refresh_token":%q,"expires_in":7200,"scope":%q}`, refresh, scope)
	}))
	defer fake.Close()
	a := New("app", "s3cret", r.Store, r.f.vault)
	a.API = fake.URL
	finish := func() ([]post.Login, error) {
		u, err := url.Parse(a.LoginURL("http://127.0.0.1:8080/connect/x", "st"))
		r.Must(err)
		q := u.Query()
		if u.Host+u.Path != "x.com/i/oauth2/authorize" || q.Get("state") != "st" || q.Get("client_id") != "app" || q.Get("response_type") != "code" ||
			q.Get("scope") != "tweet.read tweet.write users.read media offline.access" || q.Get("code_challenge_method") != "S256" {
			t.Error(u)
		}
		logins, err := a.Finish(t.Context(), "http://127.0.0.1:8080/connect/x", "THE-CODE")
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || len(form.Get("code_verifier")) < 43 {
			t.Error("the verifier does not fit")
		}
		return logins, err
	}
	logins, err := finish()
	r.Must(err)
	if len(logins) != 1 || logins[0].ID != "17" || logins[0].Name != "@fern" || time.Until(logins[0].Expires) < 179*24*time.Hour || form.Get("code") != "THE-CODE" ||
		form.Get("grant_type") != "authorization_code" || form.Get("redirect_uri") != "http://127.0.0.1:8080/connect/x" {
		t.Fatal(logins, form)
	}
	r.Must(r.Store.SaveLogin("x", logins[0], r.f.vault))
	r.Must(a.Check(t.Context(), logins[0]))
	if spent, _, _ := r.Store.Costs(time.Now()); spent != media.XLogin {
		t.Error("spent", spent)
	}
	var no post.Rejected
	if _, err := a.Finish(t.Context(), "", "THE-CODE"); err == nil {
		t.Error("the verifier works twice:", err)
	}
	for _, missing := range scopes {
		scope = strings.TrimSpace(strings.Replace(strings.Join(scopes, " "), missing, "", 1))
		if _, err := finish(); !errors.As(err, &no) || !strings.Contains(no.Reason, missing) {
			t.Error(missing, err)
		}
	}
	scope, refresh = strings.Join(scopes, " "), ""
	if _, err := finish(); !errors.As(err, &no) {
		t.Error("no refresh token:", err)
	}
	refresh, who = "R", 403
	if _, err := finish(); err == nil {
		t.Error("nobody's login")
	}
	if spent, _, _ := r.Store.Costs(time.Now()); spent != media.XLogin {
		t.Error("a refusal was charged:", spent)
	}
	for _, status = range []int{400, 401} {
		if _, err := finish(); err == nil || errors.As(err, &no) || strings.Contains(err.Error(), "THE-CODE") || strings.Contains(err.Error(), "s3cret") {
			t.Error(status, err)
		}
	}
}

func TestRenew(t *testing.T) {
	// Many posts at once: renewed once, because it is nearly over, or because X refuses it.
	for name, lasts := range map[string]time.Duration{"ending": 14 * time.Minute, "refused": 2 * time.Hour} {
		r := newRig(t)
		r.login(lasts)
		if name == "refused" {
			l, err := tokens{"OLD", "R0", time.Now().Add(lasts)}.login("17", "@fern")
			r.Must(err)
			r.Must(r.Store.SaveLogin("x", l, r.f.vault))
		}
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() {
				if err := r.p.app.call(t.Context(), "17", "POST", "/2/tweets", isJSON, []byte(`{}`), nil); err != nil {
					t.Error(name, err)
				}
			})
		}
		wg.Wait()
		if r.f.logins != 1 || len(r.f.posts) != 20 {
			t.Error(name, r.f.logins, "times renewed,", len(r.f.posts), "posts")
		}
		l, err := r.Store.Login("x", r.f.vault)
		r.Must(err)
		if time.Until(l.Expires) < 179*24*time.Hour || l.ID != "17" || l.Name != "@fern" {
			t.Error(name, l)
		}
	}

	for _, c := range []struct {
		status     int
		text, says string
		later      bool
	}{
		{400, `{"error":"invalid_grant"}`, "login has ended", false},
		{400, `{"error":"invalid_request","error_description":"bad token"}`, "Connect again", false},
		{401, `{"error":"unauthorized_client"}`, "X_CLIENT_ID", false},
		{429, ``, "no more", true},
		{503, ``, "Nothing was posted", true},
		{200, `{"access`, "Nothing was posted", true},
		{-1, ``, "Nothing was posted", true},
	} {
		r := newRig(t)
		r.login(time.Minute)
		r.f.fail["POST /2/oauth2/token"] = func() (int, string) { return c.status, c.text }
		login, err := r.Store.Login("x", r.f.vault)
		r.Must(err)
		err = r.p.app.Check(t.Context(), login)
		var no post.Rejected
		var later post.RetryLater
		if errors.As(err, &later) != c.later || errors.As(err, &no) == c.later || !strings.Contains(no.Reason+later.Reason, c.says) || strings.Contains(err.Error(), "R0") {
			t.Errorf("%d %s: %v", c.status, c.text, err)
		}
		if _, err := r.Store.Login("x", r.f.vault); (err != nil) != strings.Contains(c.text, "invalid_grant") {
			t.Errorf("%d %s: the login is now %v", c.status, c.text, err)
		}
		if n := r.f.count("POST /2/oauth2/token"); n != 1 {
			t.Error("asked", n, "times")
		}
	}
	r := newRig(t)
	r.Must(r.p.app.Check(t.Context(), post.Login{}))
	if len(r.f.calls) != 0 {
		t.Error("checking a good login asked", r.f.calls)
	}
	// A stop of Tapal must not lose the new tokens.
	r.login(time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.Must(r.p.app.Check(ctx, post.Login{}))
}

func TestPosts(t *testing.T) {
	r := newRig(t)
	png, moving := r.Media("a.png", "image", pictures.PngFile(20, 20)), r.Media("b.gif", "image", gifFile())
	webp, film := r.Media("c.jpg", "image", pictures.JpegFile(20, 20, 1)), r.Media("d.mp4", "video", []byte("0123456789"))
	mov := r.Media("e.mov", "video", []byte("mov"))
	total := int64(0)
	goes := func(p *post.Post, cost int64, want string, kinds ...string) {
		t.Helper()
		r.f.posts, r.f.started, r.f.alts, r.f.keys, r.f.files = nil, nil, nil, nil, map[string][]byte{}
		got := r.Goes("x", p)
		if got.Status != store.Published || got.URL != "https://x.com/fern/status/901" || got.Error != "" || p.Comment != "" && got.Comment != store.Published {
			t.Fatalf("%+v", got)
		}
		out, err := json.Marshal(r.f.posts)
		r.Must(err)
		if string(out) != want {
			t.Errorf("got  %s\nwant %s", out, want)
		}
		if len(r.f.keys[0]) < 20 {
			t.Error("no key")
		}
		if len(kinds) != len(r.f.started) {
			t.Error(r.f.started)
		}
		for i, k := range kinds {
			if s := r.f.started[i]; fmt.Sprint(s["media_type"], " ", s["media_category"]) != k {
				t.Error(s)
			}
		}
		total += cost
		r.spent(total)
	}
	goes(&post.Post{Text: "Tea & cake"}, 15_000, `[{"text":"Tea \u0026 cake"}]`)
	goes(&post.Post{Text: "See example.com", Comment: "Book here"}, 215_000,
		`[{"text":"See example.com"},{"reply":{"in_reply_to_tweet_id":"901"},"text":"Book here"}]`)
	goes(&post.Post{Text: "All", Options: post.Options{Replies: "mentioned", AI: true, Paid: true, Topic: "Food", Kind: "reel", NoReposts: true}}, 15_000,
		`[{"made_with_ai":true,"paid_partnership":true,"reply_settings":"mentionedUsers","text":"All"}]`)
	goes(&post.Post{Text: "F", Options: post.Options{Replies: "following"}}, 15_000, `[{"reply_settings":"following","text":"F"}]`)
	goes(&post.Post{Text: "V", Options: post.Options{Replies: "verified"}}, 15_000, `[{"reply_settings":"verified","text":"V"}]`)
	goes(&post.Post{Text: "Two", Media: []int64{png, webp}, Alt: map[int64]string{webp: "A kettle"}}, 50_000,
		`[{"media":{"media_ids":["501","502"]},"text":"Two"}]`, "image/png tweet_image", "image/jpeg tweet_image")
	if fmt.Sprint(r.f.alts) != "[map[id:502 metadata:map[alt_text:map[text:A kettle]]]]" {
		t.Error(r.f.alts)
	}
	goes(&post.Post{Media: []int64{moving}, Alt: map[int64]string{moving: "Steam"}}, 35_000, `[{"media":{"media_ids":["501"]}}]`, "image/gif tweet_gif")
	if len(r.f.alts) != 1 {
		t.Error(r.f.alts)
	}
	r.waits, r.f.statuses = nil, []string{`{"state":"pending","check_after_secs":5}`, `{"state":"in_progress","check_after_secs":900}`, `{"state":"succeeded"}`}
	goes(&post.Post{Text: "Film", Media: []int64{film}, Alt: map[int64]string{film: "Never sent"}}, 30_000, `[{"media":{"media_ids":["501"]},"text":"Film"}]`, "video/mp4 tweet_video")
	if len(r.f.alts) != 0 || fmt.Sprint(r.waits) != "[5s 1m0s]" {
		t.Error(r.f.alts, r.waits)
	}
	r.f.statuses = []string{`{"state":"succeeded"}`}
	goes(&post.Post{Media: []int64{mov}}, 30_000, `[{"media":{"media_ids":["501"]}}]`, "video/quicktime tweet_video")

	// A part of a chain replies to the one before it.
	r.f.posts = nil
	got, err := r.p.Publish(t.Context(), post.Job{Text: "Part 2", Part: 1, RemoteID: "901", Options: post.Options{Replies: "verified"}, Prepared: `{"account":"17","key":"k"}`})
	if err != nil || got.ID != "901" || fmt.Sprint(r.f.posts) != "[map[reply:map[in_reply_to_tweet_id:901] text:Part 2]]" {
		t.Error(got, err, r.f.posts)
	}

	// X may refuse the description of a GIF. The post goes out without it, and without its charge.
	total += 30_000
	r.f.fail["POST /2/media/metadata"] = func() (int, string) { return 400, `{"detail":"not for GIFs"}` }
	res := r.Goes("x", &post.Post{Media: []int64{moving}, Alt: map[int64]string{moving: "Steam"}})
	if res.Status != store.Published || !strings.Contains(res.Error, "description of the GIF") {
		t.Errorf("%+v", res)
	}
	total += 15_000
	r.spent(total)
	total += 15_000 // its upload
	if res := r.Goes("x", &post.Post{Media: []int64{png}, Alt: map[int64]string{png: "A kettle"}}); res.Status != store.Failed {
		t.Errorf("a picture without its description: %+v", res)
	}
	r.spent(total)
}

func TestUpload(t *testing.T) {
	r := newRig(t)
	data := make([]byte, 2*chunk+12345)
	for i := range data {
		data[i] = byte(rand.Uint32())
	}
	film := r.Media("d.mp4", "video", data)
	r.f.statuses = []string{`{"state":"succeeded"}`}
	if got := r.Goes("x", &post.Post{Media: []int64{film}}); got.Status != store.Published {
		t.Fatalf("%+v", got)
	}
	if !bytes.Equal(r.f.files["501"], data) || fmt.Sprint(r.f.chunks) != fmt.Sprint([]int{chunk, chunk, 12345}) || r.f.started[0]["total_bytes"] != float64(len(data)) {
		t.Error("the file did not arrive whole:", r.f.chunks, r.f.started)
	}

	r.f.statuses = []string{`{"state":"pending"}`, `{"state":"failed","error":{"name":"InvalidMedia"}}`}
	if got := r.Goes("x", &post.Post{Media: []int64{film}}); got.Status != store.Failed || !strings.Contains(got.Error, "H.264") {
		t.Errorf("%+v", got)
	}
	r.f.statuses = nil
	for range 61 {
		r.f.statuses = append(r.f.statuses, `{"state":"pending"}`)
	}
	p := &post.Post{Media: []int64{film}}
	if got := r.Goes("x", p); got.Status != store.Scheduled || !strings.Contains(got.Error, "taking long") {
		t.Errorf("%+v", got)
	}
	r.f.statuses = []string{`{"state":"succeeded"}`}
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Tick()
	if got := r.Target("x", p.ID); got.Status != store.Published || len(r.f.started) != 3 {
		t.Errorf("%+v after %d uploads", got, len(r.f.started))
	}
}

func TestTryingAgain(t *testing.T) {
	for name, c := range map[string]struct {
		call       string
		status     int
		alts, cost int64
	}{
		"upload":      {"POST /2/media/upload/502/finalize", 503, 2, 70_000},
		"description": {"POST /2/media/metadata", 503, 2, 60_000}, // the first may have been charged
		"limit":       {"POST /2/media/metadata", 429, 2, 55_000},
	} {
		r := newRig(t)
		a, b := r.Media("a.png", "image", pictures.PngFile(20, 20)), r.Media("b.png", "image", pictures.PngFile(30, 20))
		r.once(c.call, c.status, "")
		p := &post.Post{Text: "Hi", Media: []int64{a, b}, Alt: map[int64]string{a: "A", b: "B"}}
		if got := r.Goes("x", p); got.Status != store.Scheduled {
			t.Fatalf("%s: %+v", name, got)
		}
		r.Clock = r.Clock.Add(20 * time.Minute)
		r.Tick()
		got := r.Target("x", p.ID)
		uploads := 2
		if name == "upload" {
			uploads = 3
		}
		if got.Status != store.Published || len(r.f.started) != uploads || int64(len(r.f.alts)) != c.alts || len(r.f.posts) != 1 {
			t.Errorf("%s: %+v, %d uploads, %d descriptions", name, got, len(r.f.started), len(r.f.alts))
		}
		r.spent(c.cost)
	}

	// What an earlier try kept is used, except files that end too soon, and all of it after another account.
	r := newRig(t)
	path := filepath.Join(t.TempDir(), "a.png")
	r.Must(os.WriteFile(path, pictures.PngFile(9, 9), 0o600))
	due := r.Clock.Add(30 * time.Minute)
	for _, c := range []struct {
		account string
		ends    time.Time
		uploads int
	}{{"17", due.Add(61 * time.Minute), 0}, {"17", due.Add(59 * time.Minute), 1}, {"18", due.Add(9 * time.Hour), 2}} {
		r.f.started, r.f.alts, r.f.files = nil, nil, map[string][]byte{}
		good := file{ID: "71", Ends: due.Add(9 * time.Hour), Ready: true, Alt: true}
		state, err := json.Marshal(prepared{Account: c.account, Key: "KEY", Files: []file{good, {ID: "72", Ends: c.ends, Ready: true, Alt: true}}})
		r.Must(err)
		var have prepared
		r.Must(r.p.Prepare(t.Context(), post.Job{Due: due, Media: []int64{1, 2}, Files: []string{path, path}, Alt: map[int64]string{1: "A", 2: "B"}, Prepared: string(state),
			Keep: func(s string) error { have = prepared{}; return json.Unmarshal([]byte(s), &have) }}))
		if len(r.f.started) != c.uploads || len(r.f.alts) != c.uploads || have.Account != "17" || (have.Key == "KEY") != (c.account == "17") || (have.Files[0].ID == "71") != (c.account == "17") {
			t.Errorf("%+v: %d uploads, %+v", c, len(r.f.started), have)
		}
	}
	stop := errors.New("changed")
	if err := r.p.Prepare(t.Context(), post.Job{Text: "Hi", Keep: func(string) error { return stop }}); !errors.Is(err, stop) {
		t.Error(err)
	}

	// Files that end before the post goes out: it fails, and scheduling it again uploads them again.
	r = newRig(t)
	a := r.Media("a.png", "image", pictures.PngFile(20, 20))
	r.f.lasts, r.f.after = 86400, "86400"
	r.once("POST /2/tweets", 429, "")
	p := &post.Post{Media: []int64{a}}
	if got := r.Goes("x", p); got.Status != store.Scheduled {
		t.Fatalf("%+v", got)
	}
	r.Clock = r.Clock.Add(24 * time.Hour)
	r.Tick()
	if got := r.Target("x", p.ID); got.Status != store.Failed || !strings.Contains(got.Error, "schedule it again") || len(r.f.posts) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := r.Goes("x", p); got.Status != store.Published || len(r.f.started) != 2 || fmt.Sprint(r.f.posts[0]["media"]) != "map[media_ids:[502]]" {
		t.Errorf("%+v %v", got, r.f.posts)
	}
}

func TestOverTheLimit(t *testing.T) {
	r := newRig(t)
	a := r.Media("a.png", "image", pictures.PngFile(20, 20))
	r.Must(r.Store.SetCap(19_999))
	if got := r.Goes("x", &post.Post{Text: "Hi", Media: []int64{a}, Alt: map[int64]string{a: "A"}}); got.Status != store.Failed || !strings.Contains(got.Error, "limit") {
		t.Errorf("%+v", got)
	}
	job := post.Job{Text: "Hi", Comment: "example.com", RemoteID: "1", Prepared: `{"account":"17","key":"k"}`}
	if err := r.p.Comment(t.Context(), job); !errors.As(err, new(post.Rejected)) {
		t.Error(err)
	}
	r.Must(r.Store.SetCap(14_999))
	if _, err := r.p.Publish(t.Context(), job); !errors.As(err, new(post.Rejected)) {
		t.Error(err)
	}
	if _, err := r.p.Check(t.Context(), job); err != post.ErrCannotCheck {
		t.Error(err)
	}
	r.spent(0)
	if len(r.f.calls) != 0 {
		t.Error("asked", r.f.calls)
	}
}

func TestProblems(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	why := func(kind, detail string) string {
		return fmt.Sprintf(`{"type":"https://api.twitter.com/2/problems/%s","title":"T","detail":%q}`, kind, detail)
	}
	for _, c := range []struct {
		status             int
		answer, want, says string
		cost               int64
	}{
		{400, why("invalid-request", "Too long."), store.Failed, "X refused this: Too long.", 0},
		{402, why("credits-depleted", ""), store.Failed, "Add credits", 0},
		{402, "", store.Failed, "Add credits", 0},
		{403, why("spend-cap-reached", ""), store.Failed, "Add credits", 0},
		{429, why("usage-capped", ""), store.Failed, "Add credits", 0},
		{429, why("spend-cap-reached", ""), store.Failed, "Add credits", 0},
		{429, `{"type":"about:blank"}`, store.Scheduled, "takes no more", 0},
		{403, why("missing-scopes", ""), store.Failed, "Connect X again", 0},
		{403, why("client-forbidden", "Not enrolled"), store.Failed, "console.x.com", 0},
		{403, why("not-authorized-for-resource", "No address"), store.Failed, "X did not allow this: No address", 0},
		{403, why("user-suspended", ""), store.Failed, "suspended", 0},
		{403, `{"type":"about:blank","detail":"You are not allowed to create a Tweet with duplicate content."}`, store.Failed, "Look at your profile", 0},
		{403, `{"type":"about:blank","detail":"No long videos."}`, store.Failed, "No long videos.", 0},
		{401, "", store.Failed, "login has ended", 0},
		{422, why("idempotency-key-mismatch", ""), store.Unknown, "may or may not", 15_000},
		{409, why("idempotency-conflict", ""), store.Unknown, "may or may not", 15_000},
		{408, "", store.Unknown, "may or may not", 15_000},
		{302, "", store.Unknown, "may or may not", 15_000},
		{500, "", store.Unknown, "may or may not", 15_000},
		{502, "", store.Unknown, "may or may not", 15_000},
		{503, why("credits-depleted", ""), store.Unknown, "may or may not", 15_000},
		{504, "", store.Unknown, "may or may not", 15_000},
		{201, `{"data":{"id":"9`, store.Unknown, "could not be read", 15_000},
		{201, `{"data":{}}`, store.Unknown, "no id", 15_000},
		{-1, "", store.Unknown, "may or may not", 15_000},
	} {
		r := newRig(t)
		a := r.Media("a.png", "image", pictures.PngFile(20, 20)) // its upload leaves an open connection, which Go would send again on
		r.f.after = "1200"
		r.f.fail["POST /2/tweets"] = func() (int, string) { return c.status, c.answer }
		p := &post.Post{Text: "Hello", Media: []int64{a}}
		got := r.Goes("x", p)
		if got.Status != c.want || !strings.Contains(got.Error, c.says) || strings.Contains(got.Error, "A0") {
			t.Errorf("%d %s: %+v", c.status, c.answer, got)
		}
		const file = 15_000 // was uploaded in every case
		r.spent(file + c.cost)
		r.f.listed = `{}`
		for range 19 {
			r.Clock = r.Clock.Add(time.Minute)
			r.Tick()
		}
		sends := 1
		if c.status == 401 {
			sends = 2 // with a new token
			if _, err := r.Store.Login("x", r.f.vault); err == nil || r.f.logins != 1 {
				t.Error("the login goes on")
			}
		}
		if n := r.f.count("POST /2/tweets"); n != sends {
			t.Errorf("%d %s: sent %d times", c.status, c.answer, n)
		}
		if c.want == store.Scheduled {
			delete(r.f.fail, "POST /2/tweets")
			r.Clock = r.Clock.Add(time.Minute)
			r.Tick()
			if got := r.Target("x", p.ID); got.Status != store.Published {
				t.Errorf("after the time that X named: %+v", got)
			}
		}
		r.spent(file + map[bool]int64{true: 15_000, false: c.cost}[c.want == store.Scheduled])
	}
	if !strings.Contains(logged.String(), "req-1") {
		t.Error("the request id is not in the log")
	}
	for _, secret := range []string{"A0", "A1", "R0", "R1", "s3cret"} {
		if strings.Contains(logged.String(), secret) {
			t.Error("the log has", secret)
		}
	}

	r := newRig(t) // refused once, and fine with a new token
	r.once("POST /2/tweets", 401, "")
	if got := r.Goes("x", &post.Post{Text: "Hello"}); got.Status != store.Published || r.f.logins != 1 {
		t.Errorf("%+v", got)
	}
	r.spent(15_000)

	r = newRig(t)
	r.f.Close()
	if got := r.Goes("x", &post.Post{Text: "Hello"}); got.Status != store.Scheduled || !strings.Contains(got.Error, "internet") {
		t.Errorf("without a connection: %+v", got)
	}
	r.spent(0)

	for status, want := range map[int]string{403: store.Failed, 503: store.Unknown} {
		r := newRig(t)
		r.f.fail["POST /2/tweets"] = func() (int, string) {
			if len(r.f.posts) == 0 {
				return 0, ""
			}
			return status, ""
		}
		got := r.Goes("x", &post.Post{Text: "Hello", Comment: "First"})
		if got.Status != store.Published || got.Comment != want || status == 403 && got.CommentError != "X did not allow this reply. Add it on X yourself." {
			t.Errorf("reply: %+v", got)
		}
		r.spent(map[int]int64{403: 15_000, 503: 30_000}[status])
	}
}

func TestCheck(t *testing.T) {
	const link = `"entities":{"urls":[{"url":"https://t.co/a","expanded_url":"https://a.example/?a=1&copy=2"},{"url":"https://t.co/b","expanded_url":"http://b.com"},{"url":"https://t.co/m","expanded_url":"https://x.com/fern/status/31/photo/1"}]}`
	one := `{"id":"31","text":"Tea &amp; &lt;cake&gt; https://t.co/a\nor https://t.co/b https://t.co/m",` + link + `}`
	other := `{"id":"30","text":"Tea"}`
	text := "Tea & <cake> https://a.example/?a=1&copy=2\nor b.com"
	for name, c := range map[string]struct {
		text, parent string
		listed       []string
		found        bool
	}{
		"there":          {text, "", []string{other, one}, true},
		"not there":      {text, "", []string{other}, false},
		"nothing":        {text, "", nil, false},
		"twice":          {"Tea", "", []string{other, strings.Replace(other, "30", "31", 1)}, false},
		"a reply":        {"Tea", "", []string{`{"id":"31","text":"Tea","referenced_tweets":[{"type":"replied_to","id":"5"}]}`}, false},
		"a part":         {"Tea", "5", []string{other, `{"id":"31","text":"Tea","referenced_tweets":[{"type":"replied_to","id":"5"}]}`}, true},
		"another's part": {"Tea", "6", []string{`{"id":"31","text":"Tea","referenced_tweets":[{"type":"replied_to","id":"5"}]}`}, false},
	} {
		r := newRig(t)
		r.f.listed = `{"data":[` + strings.Join(c.listed, ",") + `]}`
		got, err := r.p.Check(t.Context(), post.Job{Text: c.text, RemoteID: c.parent, Attempt: r.Clock, Prepared: `{"account":"17","key":"k"}`})
		if c.found != (err == nil) || c.found && (got.ID != "31" || got.URL != "https://x.com/fern/status/31") || errors.Is(err, post.NotThere{}) || errors.Is(err, post.ErrCannotCheck) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if q := r.f.readQuery; q.Get("max_results") != "5" || q.Get("start_time") != "2026-12-22T08:59:00Z" || !strings.Contains(q.Get("tweet.fields"), "entities") {
			t.Error(q)
		}
		r.spent(5_000 * int64(len(c.listed)))
	}
	for status, cost := range map[int]int64{403: 0, 429: 0, 503: 25_000} {
		r := newRig(t)
		r.f.fail["GET /2/users/17/tweets"] = func() (int, string) { return status, "" }
		if _, err := r.p.Check(t.Context(), post.Job{Text: "Hi", Prepared: `{"account":"17","key":"k"}`}); err == nil || errors.Is(err, post.NotThere{}) {
			t.Error(status, err)
		}
		r.spent(cost)
	}
	r := newRig(t)
	if _, err := r.p.Check(t.Context(), post.Job{Text: "Hi", Prepared: `{"account":"18","key":"k"}`}); err != post.ErrCannotCheck {
		t.Error("files of another account:", err)
	}
	if _, err := r.p.Check(t.Context(), post.Job{Text: " ", Prepared: `{"account":"17","key":"k"}`}); err != post.ErrCannotCheck || len(r.f.calls) != 0 {
		t.Error("nothing to know it by:", err, r.f.calls)
	}
	r.Must(r.Store.SetCap(24_999))
	if _, err := r.p.Check(t.Context(), post.Job{Text: "Hi", Prepared: `{"account":"17","key":"k"}`}); err != post.ErrCannotCheck || len(r.f.calls) != 0 {
		t.Error("over the limit:", err, r.f.calls)
	}
	r.spent(0)

	// The whole way: the answer is lost, and the post shows up at the second look. Its reply follows.
	r = newRig(t)
	r.once("POST /2/tweets", 504, "")
	r.f.listed = `{"data":[]}`
	p := &post.Post{Text: "Tea", Comment: "Cake"}
	if got := r.Goes("x", p); got.Status != store.Unknown {
		t.Fatalf("%+v", got)
	}
	for range 5 {
		r.Clock = r.Clock.Add(time.Minute)
		r.Tick()
		if r.f.readQuery != nil {
			r.f.listed = `{"data":[` + other + `]}`
		}
	}
	r.Tick()
	if got := r.Target("x", p.ID); got.Status != store.Published || got.URL != "https://x.com/fern/status/30" || got.Comment != store.Published || r.f.count("POST /2/tweets") != 2 {
		t.Errorf("%+v", got)
	}
	r.spent(35_000) // the post, one read, the reply
}

// The next account must not reply under a post of the one before.
func TestReplyAfterAnotherAccount(t *testing.T) {
	r := newRig(t)
	n := 0
	r.f.fail["POST /2/tweets"] = func() (int, string) {
		if n++; n == 2 {
			return 504, ""
		}
		return 0, ""
	}
	p := &post.Post{Text: "Tea", Comment: "Cake"}
	if got := r.Goes("x", p); got.Status != store.Published || got.Comment != store.Unknown {
		t.Fatalf("%+v", got)
	}
	r.Must(r.Store.ForgetLogin("x"))
	l, err := tokens{"A0", "R0", time.Now().Add(2 * time.Hour)}.login("18", "@other")
	r.Must(err)
	r.Must(r.Store.SaveLogin("x", l, r.f.vault))
	if err := r.Store.ResolveComment(p.ID, "x", false); !errors.Is(err, store.ErrNoComment) {
		t.Error(err)
	}
	r.Tick()
	if n != 2 {
		t.Error("asked X", n, "times")
	}
	r.Must(r.Store.ResolveComment(p.ID, "x", true))
}

func TestRefusedReply(t *testing.T) {
	for answer, want := range map[string]string{
		`{"detail":"You may only reply if mentioned."}`:                                 "Add it on X yourself",
		`{"detail":"You are not allowed to create a Tweet with duplicate content."}`:    "already has a post with this text",
		`{"type":"https://api.x.com/2/problems/client-forbidden","detail":"Set it up"}`: "may not post yet",
	} {
		r := newRig(t)
		r.f.fail["POST /2/tweets"] = func() (int, string) { return 403, answer }
		var no post.Rejected
		if err := r.p.Comment(t.Context(), post.Job{Comment: "Cake", RemoteID: "1"}); !errors.As(err, &no) || !strings.Contains(no.Reason, want) {
			t.Error(want, err)
		}
	}
}

// A post for the new month is prepared in the old one, where the limit may be used up.
func TestNewMonth(t *testing.T) {
	r := newRig(t)
	r.Must(r.Store.SaveSettings("UTC", nil))
	r.Must(r.Store.SetCap(35_000))
	r.Clock = time.Date(2026, 12, 31, 23, 20, 0, 0, time.UTC)
	_, err := r.Store.Spend("post", 1, 35_000, r.Clock)
	r.Must(err)
	a := r.Media("a.png", "image", pictures.PngFile(20, 20))
	p := &post.Post{Text: "Hi", Media: []int64{a}, Alt: map[int64]string{a: "A"}, Acc: []string{"x"}, Date: time.Date(2027, 1, 1, 0, 10, 0, 0, time.UTC)}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	if got := r.Target("x", p.ID); got.Status != store.Scheduled || r.f.count("POST /2/media/metadata") != 0 {
		t.Fatalf("%+v", got)
	}
	r.spent(35_000)
	r.Clock = p.Date.Add(time.Second)
	r.Tick()
	r.Tick()
	if got := r.Target("x", p.ID); got.Status != store.Published || r.f.count("POST /2/media/upload/initialize") != 1 {
		t.Errorf("%+v %v", got, r.f.calls)
	}
	r.spent(35_000)

	r.Must(r.Store.SetCap(64_999)) // enough for a post, but not with its reply
	if got := r.Goes("x", &post.Post{Text: "Tea", Comment: "Cake"}); got.Status != store.Failed || !strings.Contains(got.Error, "limit") {
		t.Errorf("%+v", got)
	}
}
