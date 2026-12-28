package web

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

type fakeLists struct {
	fakeX
	lists []post.Playlist
	err   error
}

func (f *fakeLists) Playlists(context.Context) ([]post.Playlist, error) { return f.lists, f.err }

func TestPlaylists(t *testing.T) {
	c, w, _, _ := newXClient(t)
	c.want(c.do("GET", "/youtube/playlists", ""), 401, "")
	c.login("correct horse")
	get := func(code int, want string) { t.Helper(); c.want(c.do("GET", "/youtube/playlists", ""), code, want) }
	get(400, "Connect YouTube in Accounts first")
	app := &fakeLists{}
	w.YouTube = app
	get(400, "Connect YouTube in Accounts first")
	if err := w.Store.SaveLogin("yt", post.Login{Token: "t", ID: "UC1", Expires: post.Never}, w.Vault); err != nil {
		t.Fatal(err)
	}
	get(200, `{"playlists":[]}`)
	app.lists = []post.Playlist{{ID: "PL1", Name: "Tips"}}
	get(200, `{"playlists":[{"id":"PL1","name":"Tips"}]}`)
	app.err = post.Rejected{Reason: "Connect again in Accounts."}
	get(400, "Connect again in Accounts.")
	app.err = errors.New("secret detail")
	get(400, "YouTube did not send your playlists.")
}

func TestAskForResults(t *testing.T) {
	c, w, _, _ := newXClient(t)
	c.want(c.do("POST", "/posts/7/stats", ""), 401, "")
	c.login("correct horse")
	c.want(c.do("POST", "/posts/7/stats", ""), 200, `"id":7`)
	var asked int64
	w.AskNow = func(_ context.Context, id int64) error { asked = id; return nil }
	w.Measures = func(platform string) bool { return platform == "fb" }
	if err := errors.Join(w.Store.SaveLogin("fb", post.Login{Token: "t", ID: "1", Name: "Page", Expires: post.Never}, w.Vault),
		w.Store.SaveLogin("li", post.Login{Token: "t", ID: "2", Name: "Me", Expires: post.Never}, w.Vault)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Store.DB.Exec(`UPDATE accounts SET stats_error = 'Connect again.'`); err != nil {
		t.Fatal(err)
	}
	if got := c.do("GET", "/state", "").Body.String(); strings.Contains(got, `"measured":true`) || strings.Contains(got, "Connect again.") {
		t.Error("practice mode has results")
	}
	w.Live = true
	rec := c.do("POST", "/posts/7/stats", "")
	c.want(rec, 200, `"measured":true,"measureError":"Connect again."`)
	if n := strings.Count(rec.Body.String(), `"measured":true`); n != 1 || asked != 7 {
		t.Error(n, "accounts are measured, asked", asked)
	}
}

// Whatever happens to a post, its options come along.
func TestOptionsTravel(t *testing.T) {
	c, w, _, _ := newXClient(t)
	c.login("correct horse")
	typed := `,"draft":true,"options":{"link":" https://example.com ","title":"T","poll":{"question":" Q? ","choices":[" a ","b"],"days":3},"collaborators":[" @fern","@"],"people":["@ moss "],"playlist":" PL1 "}`
	want := post.Options{Link: "https://example.com", Title: "T", Poll: &post.Poll{Question: "Q?", Choices: []string{"a", "b"}, Days: 3}, Collaborators: []string{"fern"}, People: []string{"moss"}, Playlist: "PL1"}
	body := strings.Replace(postJSON(time.Hour, "hello", typed), `"acc":["fb"]`, `"acc":["fb","th"]`, 1)
	c.want(c.do("POST", "/posts", body), 200, "")
	c.want(c.do("POST", "/posts/1/split", `{"account":"th"}`), 200, "")
	when, _ := json.Marshal(time.Now().Add(48 * time.Hour))
	c.want(c.do("POST", "/ideas/1/move", `{"dates":{"1":`+string(when)+`,"2":`+string(when)+`}}`), 200, "")
	c.want(c.do("POST", "/ideas", `{"name":"copy","posts":[`+body+`]}`), 200, "")
	posts, err := w.Store.Posts()
	if err != nil || len(posts) != 3 {
		t.Fatal(posts, err)
	}
	for _, p := range posts {
		if !reflect.DeepEqual(p.Options, want) {
			t.Errorf("%+v", p.Options)
		}
	}
}

func TestPollInAThread(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if _, err := w.Store.DB.Exec(`INSERT INTO accounts (id, platform, name) VALUES ('th', 'th', 'th');
		INSERT INTO media (id, file, name, kind, size) VALUES (1, 'a.mp4', 'a.mp4', 'video', 1)`); err != nil {
		t.Fatal(err)
	}
	send := func(acc, rest string) string {
		return strings.Replace(postJSON(time.Hour, "Tea or coffee?", `,"comment":"Say why","options":{"poll":{"choices":["Tea","Coffee"]}}`+rest), `"acc":["fb"]`, `"acc":["`+acc+`"]`, 1)
	}
	c.want(c.do("POST", "/posts", send("th", `,"more":[{"text":"","media":[1]}]`)), 200, "")
	c.want(c.do("POST", "/posts", send("th", `,"media":[1]`)), 400, "poll only without files")
	c.want(c.do("POST", "/posts", send("fb", "")), 400, "only on Threads and LinkedIn")
}

func TestTaggedVideosNeedAnAddress(t *testing.T) {
	film, tagged := post.File{Kind: "video"}, []string{"fern"}
	for _, x := range []struct {
		o     post.Options
		files []post.File
		want  bool
	}{
		{post.Options{People: tagged}, []post.File{film}, false},
		{post.Options{Kind: "story"}, []post.File{film}, false},
		{post.Options{Kind: "story", People: tagged}, []post.File{film}, true},
		{post.Options{}, []post.File{film, film}, false},
		{post.Options{People: tagged}, []post.File{film, film}, true},
	} {
		if got := needsAddress("ig", x.o, x.files); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
	}
}
