package public

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinks(t *testing.T) {
	for _, bad := range []string{"", "http://tapal.example", "tapal.example", "https://", "https://a:b@tapal.example", "https://tapal.example?x=1"} {
		if _, err := New(bad); err == nil {
			t.Errorf("took %q", bad)
		}
	}
	l, err := New("https://tapal.example:8443/")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(l)
	defer srv.Close()
	dir := t.TempDir()
	secret, shared := filepath.Join(dir, "secret.jpg"), filepath.Join(dir, "My picture.JPG")
	for _, p := range []string{secret, shared} {
		if err := os.WriteFile(p, []byte(filepath.Base(p)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	get := func(method, path string) (int, string, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body), res.Header.Get("Content-Type")
	}
	address, remove := l.Share(shared)
	path, ok := strings.CutPrefix(address, "https://tapal.example:8443")
	if !ok || strings.Contains(address, "picture") || len(path) < 26 {
		t.Fatal(address)
	}
	if status, body, kind := get("GET", path); status != 200 || body != "My picture.JPG" || kind != "image/jpeg" {
		t.Fatal(status, body, kind)
	}
	if status, _, _ := get("POST", path); status != 405 {
		t.Fatal(status)
	}
	for _, p := range []string{"/secret.jpg", "/login", "/state", "/media/secret.jpg", "/../secret.jpg", "/%2e%2e/secret.jpg", path + "/"} {
		if status, body, _ := get("GET", p); status != 404 {
			t.Errorf("%s: %d %s", p, status, body)
		}
	}
	film := filepath.Join(dir, "a.mov")
	if err := os.WriteFile(film, []byte("film"), 0o600); err != nil {
		t.Fatal(err)
	}
	address, hide := l.Share(film)
	if status, _, kind := get("GET", strings.TrimPrefix(address, l.base)); status != 200 || kind != "video/quicktime" {
		t.Fatal(status, kind)
	}
	hide()
	remove()
	if status, _, _ := get("GET", path); status != 404 {
		t.Fatal("still public:", status)
	}

	l.base = srv.URL
	if err := l.Check(t.Context()); err != nil || len(l.files) != 0 {
		t.Fatal(err, l.files)
	}
	for says, h := range map[string]http.HandlerFunc{
		"Danger":        func(rw http.ResponseWriter, r *http.Request) { io.WriteString(rw, "the login page") },
		"does not lead": http.NotFound,
	} {
		other := httptest.NewServer(h)
		l.base = other.URL
		if err := l.Check(t.Context()); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", says, err)
		}
		other.Close()
		if err := l.Check(t.Context()); err == nil || !strings.Contains(err.Error(), "could not open") {
			t.Error(err)
		}
	}
}
