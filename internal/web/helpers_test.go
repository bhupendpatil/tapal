package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/testkit"
)

type client struct {
	*testing.T
	h      http.Handler
	cookie *http.Cookie
}

func newClient(t *testing.T) (*client, *Web) {
	r := testkit.New(t)
	w := &Web{Store: r.Store, Password: "correct horse", MediaDir: t.TempDir()}
	return &client{T: t, h: w.Handler()}, w
}

func (c *client) do(method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, r)
	return rec
}

func (c *client) login(password string) *httptest.ResponseRecorder {
	rec := c.do("POST", "/login", url.Values{"password": {password}}.Encode(), "Content-Type", "application/x-www-form-urlencoded")
	for _, k := range rec.Result().Cookies() {
		c.cookie = k
	}
	return rec
}

func (c *client) want(rec *httptest.ResponseRecorder, code int, contains string) {
	c.Helper()
	if rec.Code != code || !strings.Contains(rec.Body.String(), contains) {
		c.Fatalf("got %d %q, want %d containing %q", rec.Code, rec.Body, code, contains)
	}
}

func postJSON(in time.Duration, text, rest string) string {
	when, _ := json.Marshal(time.Now().Add(in))
	body, _ := json.Marshal(text)
	return `{"date":` + string(when) + `,"text":` + string(body) + `,"acc":["fb"]` + rest + `}`
}
