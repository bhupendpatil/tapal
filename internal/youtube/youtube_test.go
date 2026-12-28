package youtube

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

// fakeGoogle answers like the real login pages and API, and remembers what it was asked.
type fakeGoogle struct {
	*httptest.Server
	calls    []string
	about    map[string]any // the video as it was announced
	file     []byte
	cut      int // takes only so many bytes of the first upload, then the line breaks
	seen     string
	updates  []map[string]any
	cover    []byte
	comments []string
	revoked  string
	scope    string
	fail     map[string]func() (int, string) // by path; 0 answers as usual
	lose     bool                            // makes the video visible, but the answer gets lost
	upload   string                          // what YouTube says about the video
	working  string                          // how far YouTube is with it, if it is not done
	listed   []string                        // the playlists that the video is in
	loseAdd  bool                            // puts the video into the playlist, but the answer gets lost
	stats    string                          // the statistics of the video
	owner    string                          // the channel of the video, if it is not the connected one
}

const videoData = "this is a video, of thirty-odd bytes"

func (f *fakeGoogle) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	body, _ := io.ReadAll(r.Body)
	if fail := f.fail[r.URL.Path]; fail != nil {
		if status, text := fail(); status != 0 {
			http.Error(rw, text, status)
			return
		}
	}
	if login := r.URL.Path == "/token" || r.URL.Path == "/revoke"; !login && r.Header.Get("Authorization") != "Bearer ACCESS" {
		http.Error(rw, `{"error":{"code":401,"message":"no","errors":[{"reason":"authError"}]}}`, 401)
		return
	}
	video := func() {
		fmt.Fprintf(rw, `{"id":"vid_-1","snippet":{"channelId":"%s"},"statistics":%s,"status":{"uploadStatus":"%s","privacyStatus":"%s"},"processingDetails":{"processingStatus":"%s"}}`,
			cmp.Or(f.owner, "UC1"), cmp.Or(f.stats, "{}"), f.upload, f.seen, cmp.Or(f.working, "succeeded"))
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /token":
		q, _ := url.ParseQuery(string(body))
		if q.Get("client_id") != "ID" || q.Get("client_secret") != "SECRET" {
			http.Error(rw, `{"error":"invalid_client","error_description":"Unauthorized"}`, 401)
			return
		}
		fmt.Fprintf(rw, `{"access_token":"ACCESS","refresh_token":"REFRESH","expires_in":3599,"scope":"%s"}`, f.scope)
	case "POST /revoke":
		f.revoked = string(body)
	case "GET /youtube/v3/channels":
		io.WriteString(rw, `{"items":[{"id":"UC1","snippet":{"title":"Fern"}}]}`)
	case "POST /upload/youtube/v3/videos":
		if json.Unmarshal(body, &f.about) != nil || r.Header.Get("X-Upload-Content-Length") != fmt.Sprint(len(videoData)) || r.URL.Query().Get("uploadType") != "resumable" {
			panic("wrong start of an upload")
		}
		f.seen = "private"
		rw.Header().Set("Location", f.URL+"/session")
	case "PUT /session":
		if part := r.Header.Get("Content-Range"); strings.HasPrefix(part, "bytes */") {
			body = nil
		} else if want := fmt.Sprintf("bytes %d-%d/%d", len(f.file), len(videoData)-1, len(videoData)); part != want && !(part == "" && len(f.file) == 0) {
			panic("wrong part: " + part)
		}
		if f.cut > 0 {
			f.file, f.cut = body[:f.cut], 0
			panic(http.ErrAbortHandler)
		}
		f.file = append(f.file, body...)
		if len(f.file) < len(videoData) {
			if len(f.file) > 0 {
				rw.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(f.file)-1))
			}
			rw.WriteHeader(308)
			return
		}
		rw.WriteHeader(201)
		video()
	case "GET /youtube/v3/videos":
		io.WriteString(rw, `{"items":[`)
		video()
		io.WriteString(rw, `]}`)
	case "PUT /youtube/v3/videos":
		var in map[string]any
		json.Unmarshal(body, &in)
		f.updates = append(f.updates, in)
		f.seen = in["status"].(map[string]any)["privacyStatus"].(string)
		if f.lose {
			f.lose = false
			panic(http.ErrAbortHandler)
		}
		video()
	case "POST /upload/youtube/v3/thumbnails/set":
		f.cover = body
	case "GET /youtube/v3/playlists":
		if r.URL.Query().Get("mine") != "true" {
			panic("asked for the playlists of others")
		}
		if r.URL.Query().Get("pageToken") == "" {
			io.WriteString(rw, `{"nextPageToken":"2","items":[{"id":"PLb","snippet":{"title":"plants"}}]}`)
		} else {
			io.WriteString(rw, `{"items":[{"id":"PLa","snippet":{"title":"Ferns"}}]}`)
		}
	case "GET /youtube/v3/playlistItems":
		if q := r.URL.Query(); q.Get("videoId") != "vid_-1" || !slices.Contains(f.listed, q.Get("playlistId")) {
			io.WriteString(rw, `{"items":[]}`)
			return
		}
		io.WriteString(rw, `{"items":[{"id":"item"}]}`)
	case "POST /youtube/v3/playlistItems":
		var in struct {
			Snippet struct {
				PlaylistID string
				ResourceID struct{ Kind, VideoID string }
			}
		}
		if json.Unmarshal(body, &in) != nil || in.Snippet.ResourceID.Kind != "youtube#video" || in.Snippet.ResourceID.VideoID != "vid_-1" || f.seen == "private" {
			panic("wrong video for a playlist: " + string(body))
		}
		f.listed = append(f.listed, in.Snippet.PlaylistID)
		if f.loseAdd {
			f.loseAdd = false
			panic(http.ErrAbortHandler)
		}
		io.WriteString(rw, `{"id":"item"}`)
	case "POST /youtube/v3/commentThreads":
		f.comments = append(f.comments, string(body))
	default:
		panic("unexpected " + r.Method + " " + r.RequestURI)
	}
}

func setUp(t *testing.T) (*testkit.Rig, *fakeGoogle, *App) {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	r.S.MediaDir = t.TempDir()
	r.Must(r.Store.SaveLogin("yt", post.Login{Token: "REFRESH", ID: "UC1", Name: "Fern", Expires: post.Never}, vault))
	f := &fakeGoogle{scope: scope, upload: "processed", fail: map[string]func() (int, string){}}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	app := New("ID", "SECRET", r.Store, vault)
	app.WWW, app.Token, app.API = f.URL, f.URL, f.URL
	r.S.Pub = schedule.Live{"yt": Publisher{app, func(context.Context, time.Duration) error { return nil }}}
	return r, f, app
}

func clip(r *testkit.Rig, o post.Options) *post.Post {
	o.Title = " Spring "
	return &post.Post{Text: "Come & see", Media: []int64{r.Media(fmt.Sprintf("%d.mp4", time.Now().UnixNano()), "video", []byte(videoData))}, Options: o}
}

func TestVideo(t *testing.T) {
	r, f, _ := setUp(t)
	p := clip(r, post.Options{AI: true, Paid: true, Visible: "unlisted"})
	p.Comment = "First"
	p.Options.Cover = r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))
	got := r.Goes("yt", p)
	if got.Status != store.Published || got.URL != "https://www.youtube.com/watch?v=vid_-1" || got.Error != "" || got.Comment != store.Published {
		t.Fatalf("%+v", got)
	}
	snippet, first := f.about["snippet"].(map[string]any), f.about["status"].(map[string]any)
	if snippet["title"] != "Spring" || snippet["description"] != "Come & see" || first["privacyStatus"] != "private" || f.about["paidProductPlacementDetails"].(map[string]any)["hasPaidProductPlacement"] != true {
		t.Fatalf("%v", f.about)
	}
	last := f.updates[0]["status"].(map[string]any)
	if last["privacyStatus"] != "unlisted" || first["containsSyntheticMedia"] != true || first["selfDeclaredMadeForKids"] != false || len(last) != 4 || last["embeddable"] != true || last["publicStatsViewable"] != true {
		t.Fatalf("%v", last)
	}
	if string(f.file) != videoData || len(f.cover) == 0 || len(f.comments) != 1 || !strings.Contains(f.comments[0], `"videoId":"vid_-1"`) || !strings.Contains(f.comments[0], "First") {
		t.Fatal("the file, the cover or the comment is wrong:", string(f.file), len(f.cover), f.comments)
	}
}

// A line that breaks must neither lose the video nor put it there twice.
func TestCutOff(t *testing.T) {
	r, f, _ := setUp(t)
	f.cut = 10
	p := clip(r, post.Options{})
	if got := r.Goes("yt", p); got.Status != store.Scheduled {
		t.Fatalf("%+v", got)
	}
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Tick()
	r.Tick()
	if got := r.Target("yt", p.ID); got.Status != store.Published || string(f.file) != videoData {
		t.Fatalf("%+v %q", got, f.file)
	}
	starts := slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return c != "POST /upload/youtube/v3/videos" })
	if len(starts) != 1 {
		t.Fatal("started again:", f.calls)
	}
}

func TestSessionOver(t *testing.T) {
	r, f, _ := setUp(t)
	n := 0
	f.fail["/session"] = func() (int, string) {
		if n++; n == 1 {
			return 404, ""
		}
		return 0, ""
	}
	p := clip(r, post.Options{})
	r.Goes("yt", p)
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Tick()
	if got := r.Target("yt", p.ID); got.Status != store.Published {
		t.Fatalf("%+v", got)
	}
}

func TestLostAnswer(t *testing.T) {
	r, f, _ := setUp(t)
	f.lose = true
	p := clip(r, post.Options{})
	if got := r.Goes("yt", p); got.Status != store.Unknown {
		t.Fatalf("%+v", got)
	}
	r.Clock = r.Clock.Add(2 * time.Minute)
	r.Tick()
	if got := r.Target("yt", p.ID); got.Status != store.Published || got.URL == "" || len(f.updates) != 1 {
		t.Fatalf("%+v after %d updates", got, len(f.updates))
	}
}

func TestRefusals(t *testing.T) {
	say := func(reason string) string {
		return `{"error":{"message":"Why <a href=\"/x\">not</a>","errors":[{"reason":"` + reason + `"}]}}`
	}
	for _, x := range []struct {
		path    string
		status  int
		body    string
		want    string // the status
		because string
	}{
		{"/upload/youtube/v3/videos", 400, say("invalidTitle"), store.Failed, "YouTube refused this: Why not"},
		{"/upload/youtube/v3/videos", 400, say("uploadLimitExceeded"), store.Failed, "limit for uploads in a day"},
		{"/upload/youtube/v3/videos", 403, say("rateLimitExceeded"), store.Scheduled, "takes no more"},
		{"/upload/youtube/v3/videos", 403, say("accessNotConfigured"), store.Failed, "not turned on"},
		{"/upload/youtube/v3/videos", 503, "", store.Scheduled, "did not work"},
		{"/token", 400, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`, store.Failed, "login has ended"},
		{"/youtube/v3/videos", 403, say("forbiddenPrivacySetting"), store.Unknown, "The video is on your channel, but"},
	} {
		r, f, _ := setUp(t)
		f.fail[x.path] = func() (int, string) {
			if x.path == "/youtube/v3/videos" && f.calls[len(f.calls)-1][:3] == "GET" {
				return 0, ""
			}
			return x.status, x.body
		}
		if got := r.Goes("yt", clip(r, post.Options{})); got.Status != x.want || !strings.Contains(got.Error, x.because) {
			t.Errorf("%s %d: %+v", x.path, x.status, got)
		}
	}
}

func TestBadVideoAndCover(t *testing.T) {
	r, f, _ := setUp(t)
	f.upload = "rejected"
	if got := r.Goes("yt", clip(r, post.Options{})); got.Status != store.Failed || !strings.Contains(got.Error, "did not take this video") || len(f.updates) != 0 {
		t.Errorf("%+v", got)
	}
	r, f, _ = setUp(t)
	f.fail["/upload/youtube/v3/thumbnails/set"] = func() (int, string) { return 403, `{"error":{"message":"no","errors":[{"reason":"forbidden"}]}}` }
	p := clip(r, post.Options{Kids: true})
	p.Comment = "never sent"
	p.Options.Cover = r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))
	if got := r.Goes("yt", p); got.Status != store.Published || !strings.Contains(got.Error, "youtube.com/verify") || got.Comment != "" || len(f.comments) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestLogin(t *testing.T) {
	_, f, app := setUp(t)
	u, err := url.Parse(app.LoginURL("http://localhost:8080/connect/youtube", "STATE"))
	if q := u.Query(); err != nil || q.Get("access_type") != "offline" || !strings.Contains(q.Get("prompt"), "consent") || q.Get("state") != "STATE" || q.Get("scope") != scope {
		t.Fatal(u, err)
	}
	got, err := app.Finish(t.Context(), "back", "code")
	if err != nil || len(got) != 1 || got[0].ID != "UC1" || got[0].Name != "Fern" || got[0].Token != "REFRESH" || !got[0].Expires.Equal(post.Never) {
		t.Fatal(got, err)
	}
	if err := app.Check(t.Context(), got[0]); err != nil {
		t.Fatal(err)
	}
	if err := app.Revoke(t.Context(), got[0]); err != nil || f.revoked != "token=REFRESH" {
		t.Fatal(err, f.revoked)
	}
	f.scope = "openid"
	if _, err := app.Finish(t.Context(), "back", "code"); !errors.As(err, new(post.Rejected)) {
		t.Fatal("a login without the permission was taken:", err)
	}
}

// The file and the login go nowhere but to Google.
func TestOwns(t *testing.T) {
	app := New("", "", nil, nil)
	for to, want := range map[string]bool{"https://www.googleapis.com/upload/youtube/v3/videos?upload_id=1": true, "https://youtube.googleapis.com/x": true,
		"http://www.googleapis.com/x": false, "https://googleapis.com.evil.example/x": false, "https://evil.example/": false, "": false} {
		if app.owns(to) != want {
			t.Errorf("%q: want %v", to, want)
		}
	}
	if s := refusal(400, bytes.Repeat([]byte("x"), 9)).Error(); !strings.Contains(s, "no reason given") {
		t.Error(s)
	}
}

// The video goes out also when its cover cannot be added in time.
func TestCoverNeverStopsTheVideo(t *testing.T) {
	for _, status := range []int{429, 503} {
		r, f, _ := setUp(t)
		f.fail["/upload/youtube/v3/thumbnails/set"] = func() (int, string) { return status, "" }
		p := clip(r, post.Options{Cover: r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))})
		r.Goes("yt", p)
		for range 4 {
			r.Clock = r.Clock.Add(6 * time.Minute)
			r.Tick()
		}
		if got := r.Target("yt", p.ID); got.Status != store.Published || !strings.Contains(got.Error, "cover could not be added in time") {
			t.Errorf("%d: %+v", status, got)
		}
	}
}

// A cover waits until YouTube is done with the video, but not past the planned time.
func TestCoverWaits(t *testing.T) {
	r, f, _ := setUp(t)
	f.working = "processing"
	p := clip(r, post.Options{Cover: r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))})
	p.Date, p.Acc = time.Now().Add(30*time.Minute), []string{"yt"}
	r.Clock = time.Now()
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	if len(f.file) == 0 || len(f.cover) != 0 {
		t.Fatal("the cover did not wait", len(f.file), len(f.cover))
	}
	r, f, _ = setUp(t)
	f.working = "processing"
	if got := r.Goes("yt", clip(r, post.Options{Cover: r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))})); got.Status != store.Published || !strings.Contains(got.Error, "cover may be missing") || len(f.cover) == 0 {
		t.Errorf("%+v", got)
	}
}

// YouTube can turn a video down between getting it ready and the planned time.
func TestTurnedDownLater(t *testing.T) {
	r, f, _ := setUp(t)
	p := clip(r, post.Options{})
	p.Date, p.Acc = r.Clock.Add(50*time.Minute), []string{"yt"}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	f.upload = "rejected"
	r.Clock = r.Clock.Add(51 * time.Minute)
	r.Tick()
	if got := r.Target("yt", p.ID); got.Status != store.Failed || got.URL != "" || !strings.Contains(got.Error, "did not take this video") {
		t.Fatalf("%+v", got)
	}
}

// A video that took long to upload, and then met one bad answer, was not missed.
func TestLongUploadThenBadAnswer(t *testing.T) {
	r, f, _ := setUp(t)
	uploads, updates := 0, 0
	f.fail["/session"] = func() (int, string) {
		if uploads++; uploads <= 2 {
			r.Clock = r.Clock.Add(40 * time.Minute)
		}
		if uploads == 1 {
			return 503, ""
		}
		return 0, ""
	}
	f.fail["/youtube/v3/videos"] = func() (int, string) {
		if strings.HasPrefix(f.calls[len(f.calls)-1], "PUT") {
			if updates++; updates == 1 {
				return 503, ""
			}
		}
		return 0, ""
	}
	p := clip(r, post.Options{})
	r.Goes("yt", p)
	for range 6 {
		r.Clock = r.Clock.Add(2 * time.Minute)
		r.Tick()
	}
	if got := r.Target("yt", p.ID); got.Status != store.Published || updates != 2 {
		t.Fatalf("%+v after %d updates", got, updates)
	}
}

func TestQuota(t *testing.T) {
	if err := (answered{status: 403, kind: "quotaExceeded"}); untilReset(time.Now()) > time.Hour && !errors.As(err, new(post.Rejected)) {
		t.Error("waits for hours, and would then go out at a time nobody chose")
	}
	for at, want := range map[string]time.Duration{"2027-01-15T07:30:00Z": 31 * time.Minute, "2027-01-15T08:30:00Z": 23*time.Hour + 31*time.Minute, "2027-07-15T06:30:00Z": 31 * time.Minute} {
		now, _ := time.Parse(time.RFC3339, at)
		if got := untilReset(now); got != want {
			t.Errorf("%s: %v, want %v", at, got, want)
		}
	}
}

// An old login that is refused while the user connects again must not end the new one.
func TestOldLoginLeavesNewOne(t *testing.T) {
	r, f, app := setUp(t)
	f.fail["/token"] = func() (int, string) {
		r.Must(r.Store.SaveLogin("yt", post.Login{Token: "NEW", ID: "UC1", Name: "Fern", Expires: post.Never}, app.vault))
		return 400, `{"error":"invalid_grant"}`
	}
	if _, _, err := app.login(t.Context()); !errors.As(err, new(post.RetryLater)) {
		t.Error(err)
	}
	if l, err := r.Store.Login("yt", app.vault); err != nil || l.Token != "NEW" {
		t.Fatal(l.Token, err)
	}
}

// Once the user has made a held back video visible, Tapal knows which one it is, so the link and the comment are not lost.
func TestUserMadeItVisible(t *testing.T) {
	for _, x := range []struct {
		visible string
		comment string
	}{{"", store.Published}, {"private", ""}} {
		r, f, _ := setUp(t)
		f.fail["/youtube/v3/videos"] = func() (int, string) {
			if strings.HasPrefix(f.calls[len(f.calls)-1], "PUT") {
				return 403, `{"error":{"message":"no","errors":[{"reason":"forbiddenPrivacySetting"}]}}`
			}
			return 0, ""
		}
		p := clip(r, post.Options{Visible: x.visible})
		p.Comment = "First"
		if got := r.Goes("yt", p); got.Status != store.Unknown {
			t.Fatalf("%+v", got)
		}
		r.Must(r.Store.Resolve(p.ID, "yt", true))
		r.Tick()
		r.Tick()
		if got := r.Target("yt", p.ID); got.Status != store.Published || got.URL != "https://www.youtube.com/watch?v=vid_-1" || got.Comment != x.comment || got.CommentError != "" {
			t.Errorf("%q: %+v", x.visible, got)
		}
	}
}

// A video that was made visible a moment ago may not be known yet where comments go.
func TestCommentTooEarly(t *testing.T) {
	r, f, _ := setUp(t)
	n := 0
	f.fail["/youtube/v3/commentThreads"] = func() (int, string) {
		if n++; n == 1 {
			return 404, `{"error":{"message":"The video could not be found.","errors":[{"reason":"videoNotFound"}]}}`
		}
		return 0, ""
	}
	p := clip(r, post.Options{})
	p.Comment = "First"
	r.Goes("yt", p)
	r.Clock = r.Clock.Add(3 * time.Minute)
	r.Tick()
	if got := r.Target("yt", p.ID); got.Comment != store.Published || len(f.comments) != 1 {
		t.Errorf("%+v, %d comments", got, len(f.comments))
	}
}
