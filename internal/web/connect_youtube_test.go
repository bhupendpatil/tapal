package web

import (
	"context"
	"errors"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
)

type fakeYouTube struct {
	fakeX
	revoked string
	gone    bool
}

func (f *fakeYouTube) Revoke(_ context.Context, l post.Login) error {
	f.revoked = l.Token
	if f.gone {
		return errors.New("Google is not there")
	}
	return nil
}

func TestConnectYouTube(t *testing.T) {
	c, w, _, _ := newXClient(t)
	c.login("correct horse")
	app := &fakeYouTube{fakeX: fakeX{id: "UC1"}}
	c.want(c.do("POST", "http://localhost:8080/connect/youtube", ""), 400, "Add YOUTUBE_CLIENT_ID")
	w.YouTube = app
	for _, x := range []struct{ base, host, refused string }{
		{"http://localhost:8080", "localhost:8080", ""},
		{"https://tapal.example.net", "tapal.example.net", ""},
		{"http://localhost:8080", "127.0.0.1:8080", "Open Tapal at http://localhost:8080 to connect YouTube"},
		{"http://192.168.1.20:8080", "192.168.1.20:8080", "Google needs an https:// address"},
	} {
		w.Base = x.base
		rec := c.do("POST", "http://"+x.host+"/connect/youtube", "")
		if x.refused != "" {
			c.want(rec, 400, x.refused)
			continue
		}
		c.want(rec, 200, `"paste":false`)
	}
	w.Base = "http://localhost:8080"
	c.want(c.do("POST", "http://localhost:8080/connect/youtube", ""), 200, "x.example")
	if to := c.do("GET", "http://localhost:8080/connect/youtube?code=good&state="+w.try.state, "").Header().Get("Location"); to != "/?youtube=connected" {
		t.Fatal(to)
	}
	c.want(c.do("DELETE", "http://localhost:8080/connect/youtube", ""), 200, `"id":"yt"`)
	if on, err := w.isConnected("yt"); err != nil || on || app.revoked != "hush-hush" {
		t.Fatal("still connected, or not ended at Google:", on, err, app.revoked)
	}
	// Tapal forgets the login also without Google, and says what is left to do.
	app.gone = true
	c.want(c.do("POST", "http://localhost:8080/connect/youtube", ""), 200, "x.example")
	c.do("GET", "http://localhost:8080/connect/youtube?code=good&state="+w.try.state, "")
	c.want(c.do("DELETE", "http://localhost:8080/connect/youtube", ""), 400, "Google did not confirm it")
	if on, err := w.isConnected("yt"); err != nil || on {
		t.Fatal("still connected:", on, err)
	}
}
