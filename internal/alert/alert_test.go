package alert

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/post"
)

type fakeNet func(*http.Request) (*http.Response, error)

func (f fakeNet) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTo(t *testing.T) {
	var body, kind string
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = fakeNet(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		body, kind = string(b), r.Header.Get("Content-Type")
		return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
	})
	for to, want := range map[string]string{
		"https://ntfy.sh/tapal-x":                 "Hi \"you\"",
		"https://discord.com/api/webhooks/1/x":    `{"content":"Hi \"you\""}`,
		"https://hooks.slack.com/services/T/B/x":  `{"text":"Hi \"you\""}`,
		"https://discord.com.evil.example/a/hook": "Hi \"you\"",
	} {
		send, err := To(to)
		if err != nil {
			t.Fatal(err)
		}
		if err := send(t.Context(), `Hi "you"`); err != nil || body != want || strings.HasPrefix(want, "{") != (kind == "application/json") {
			t.Errorf("%s got %q as %s (%v)", to, body, kind, err)
		}
	}
	for _, bad := range []string{"ntfy.sh/tapal", "file:///etc/passwd", "https://", "%"} {
		if _, err := To(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	http.DefaultTransport = old

	// Only an error that is a RetryLater promises that nothing arrived.
	var later post.RetryLater
	busy := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(502) }))
	defer busy.Close()
	send, err := To(busy.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := send(t.Context(), "x"); err == nil || errors.As(err, &later) {
		t.Error(err)
	}

	srv := httptest.NewServer(http.NotFoundHandler())
	if send, err = To(srv.URL + "/secret"); err != nil {
		t.Fatal(err)
	}
	if err := send(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "404") || !errors.As(err, &later) {
		t.Error(err)
	}
	srv.Close()
	if err := send(t.Context(), "x"); err == nil || strings.Contains(err.Error(), "secret") || !errors.As(err, &later) {
		t.Error(err)
	}
}
