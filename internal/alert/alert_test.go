package alert

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

	srv := httptest.NewServer(http.NotFoundHandler())
	send, err := To(srv.URL + "/secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := send(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Error(err)
	}
	srv.Close()
	if err := send(t.Context(), "x"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Error(err)
	}
}
