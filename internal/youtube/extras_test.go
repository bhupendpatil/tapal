package youtube

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

var _ post.Measurer = Publisher{}

func no(status int, reason string) func() (int, string) {
	return func() (int, string) {
		return status, `{"error":{"message":"no","errors":[{"reason":"` + reason + `"}]}}`
	}
}

func TestPlaylists(t *testing.T) {
	_, f, app := setUp(t)
	got, err := app.Playlists(t.Context())
	if err != nil || !slices.Equal(got, []post.Playlist{{ID: "PLa", Name: "Ferns"}, {ID: "PLb", Name: "plants"}}) {
		t.Fatal(got, err)
	}
	f.fail["/youtube/v3/playlists"] = no(403, "accessNotConfigured")
	if _, err := app.Playlists(t.Context()); !errors.As(err, new(post.Rejected)) {
		t.Fatal(err)
	}
}

func TestPlaylist(t *testing.T) {
	r, f, _ := setUp(t)
	if got := r.Goes("yt", clip(r, post.Options{Playlist: "PLa"})); got.Status != store.Published || got.Error != "" || !slices.Equal(f.listed, []string{"PLa"}) {
		t.Fatalf("%+v %v", got, f.listed)
	}
}

// An answer that got lost must not put the video there twice, neither that of the playlist nor that of the video.
func TestPlaylistLostAnswer(t *testing.T) {
	r, f, _ := setUp(t)
	f.lose, f.loseAdd = true, true
	p := clip(r, post.Options{Playlist: "PLa"})
	r.Goes("yt", p)
	r.Clock = r.Clock.Add(2 * time.Minute)
	r.Tick()
	if got := r.Target("yt", p.ID); got.Status != store.Published || got.Error != "" || len(f.listed) != 1 || len(f.updates) != 1 {
		t.Fatalf("%+v %v", got, f.listed)
	}
}

// Whatever is wrong with the playlist, the video is out, and only once.
func TestPlaylistNeverStopsTheVideo(t *testing.T) {
	for _, x := range []struct {
		method, reason string
		status, times  int // how often it is refused
		want           string
	}{
		{"GET", "playlistNotFound", 404, 9, "not there any more"},
		{"POST", "playlistNotFound", 404, 9, "not there any more"},
		{"POST", "playlistContainsMaximumNumberOfVideos", 403, 9, "playlist is full"},
		{"POST", "playlistItemsNotAccessible", 403, 9, "YouTube refused this: no"},
		{"POST", "quotaExceeded", 403, 9, "allows in a day. You can"},
		{"POST", "backendError", 503, 9, "could not tell"},
		{"POST", "videoNotFound", 404, 9, "is not in your playlist"},
		{"POST", "videoNotFound", 404, 1, ""},
		{"GET", "videoNotFound", 404, 9, ""},
		{"POST", "backendError", 503, 2, ""},
		{"POST", "videoAlreadyInPlaylist", 409, 9, ""},
	} {
		r, f, _ := setUp(t)
		n := 0
		f.fail["/youtube/v3/playlistItems"] = func() (int, string) {
			if !strings.HasPrefix(f.calls[len(f.calls)-1], x.method) {
				return 0, ""
			}
			if n++; n > x.times {
				return 0, ""
			}
			return no(x.status, x.reason)()
		}
		got := r.Goes("yt", clip(r, post.Options{Playlist: "PLa"}))
		if got.Status != store.Published || got.URL == "" || len(f.updates) != 1 || !strings.Contains(got.Error, x.want) || (got.Error == "") != (x.want == "") {
			t.Errorf("%s %s: %+v", x.method, x.reason, got)
		}
	}
}

func TestPlaylistAndCoverWarning(t *testing.T) {
	r, f, _ := setUp(t)
	f.fail["/upload/youtube/v3/thumbnails/set"] = no(403, "forbidden")
	f.fail["/youtube/v3/playlistItems"] = no(404, "playlistNotFound")
	got := r.Goes("yt", clip(r, post.Options{Playlist: "PLa", Cover: r.Media("cover.jpg", "image", pictures.JpegFile(700, 400, 1))}))
	if got.Status != store.Published || !strings.Contains(got.Error, "youtube.com/verify") || !strings.Contains(got.Error, "not in your playlist") {
		t.Fatalf("%+v", got)
	}
}

func TestStats(t *testing.T) {
	_, f, app := setUp(t)
	p, j := NewPublisher(app), post.Job{RemoteID: "vid_-1"}
	f.stats = `{"viewCount":"1200","likeCount":"0","favoriteCount":"0","commentCount":"3"}`
	if got, err := p.Stats(t.Context(), j); err != nil || !maps.Equal(got, post.Stats{post.Views: 1200, post.Likes: 0, post.Comments: 3}) {
		t.Fatal(got, err)
	}
	f.stats = `{"viewCount":"1200"}`
	if got, err := p.Stats(t.Context(), j); err != nil || !maps.Equal(got, post.Stats{post.Views: 1200}) {
		t.Fatal("hidden numbers were not left out:", got, err)
	}
	f.owner = "UC2"
	if _, err := p.Stats(t.Context(), j); !errors.As(err, new(post.Rejected)) {
		t.Error("took the numbers of another channel:", err)
	}
	f.owner, f.upload = "", "deleted"
	if _, err := p.Stats(t.Context(), j); !errors.Is(err, post.ErrNoStats) {
		t.Error(err)
	}
	f.fail["/youtube/v3/videos"] = func() (int, string) { return http.StatusOK, `{"items":[]}` }
	if _, err := p.Stats(t.Context(), j); !errors.Is(err, post.ErrNoStats) {
		t.Error(err)
	}
	for reason, forGood := range map[string]bool{"quotaExceeded": false, "backendError": false, "insufficientPermissions": true} {
		f.fail["/youtube/v3/videos"] = no(map[bool]int{true: 403, false: 503}[forGood], reason)
		if _, err := p.Stats(t.Context(), j); err == nil || errors.Is(err, post.ErrNoStats) || errors.As(err, new(post.Rejected)) != forGood {
			t.Errorf("%s: %v", reason, err)
		}
	}
	f.fail["/youtube/v3/videos"] = nil
	app.forget()
	f.fail["/token"] = func() (int, string) { return 400, `{"error":"invalid_grant"}` }
	if _, err := p.Stats(t.Context(), j); !errors.As(err, new(post.Rejected)) {
		t.Error("does not ask to connect again:", err)
	}
}
