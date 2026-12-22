package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type client struct {
	*testing.T
	h      http.Handler
	cookie *http.Cookie
}

func newClient(t *testing.T) (*client, *Web) {
	r := newRig(t)
	w := &Web{store: r.store, password: "correct horse", mediaDir: t.TempDir()}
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

func TestLogin(t *testing.T) {
	c, w := newClient(t)
	for _, p := range [][2]string{{"GET", "/state"}, {"POST", "/posts"}, {"DELETE", "/posts/1"}, {"POST", "/posts/1/resolve"}, {"POST", "/media"}, {"GET", "/media/x.jpg"}} {
		c.want(c.do(p[0], p[1], "{}"), 401, "log in")
	}
	if loc := c.login("wrong").Header().Get("Location"); loc != "/login?wrong" || c.cookie != nil {
		t.Fatal(loc, c.cookie)
	}
	c.login("correct horse")
	c.want(c.do("GET", "/state", ""), 200, `"posts":[]`)
	if !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal(c.cookie)
	}
	w.password = "a new password"
	c.want(c.do("GET", "/state", ""), 401, "")
	w.password = "correct horse"
	old := c.cookie
	c.do("POST", "/logout", "")
	c.cookie = old
	c.want(c.do("GET", "/state", ""), 401, "")
}

func TestLoginLimit(t *testing.T) {
	c, _ := newClient(t)
	for range maxLogins {
		c.login("wrong")
	}
	if loc := c.login("correct horse").Header().Get("Location"); loc != "/login?wait" {
		t.Fatal(loc)
	}
}

func TestOtherSitesCannotChangeAnything(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", ""), "Sec-Fetch-Site", "cross-site"), 403, "")
	c.want(c.do("GET", "/state", ""), 200, `"posts":[]`)
}

func TestPosts(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "</script><b>hi", "")), 200, `"status":"scheduled"`)
	if page := c.do("GET", "/", "").Body.String(); strings.Contains(page, "</script><b>") || !strings.Contains(page, `\u003c/script\u003e`) {
		t.Fatal("post text was not escaped inside the page")
	}
	c.want(c.do("POST", "/posts", postJSON(-time.Hour, "hi", "")), 400, "already passed")
	c.want(c.do("POST", "/posts", postJSON(-time.Second, "hi", "")), 400, "already passed")
	c.want(c.do("POST", "/posts/1/comment", `{"account":"fb","there":true}`), 409, "add it on the platform yourself")
	c.want(c.do("POST", "/posts", postJSON(-time.Hour, "hi", `,"now":true`)), 200, "")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, " ", "")), 400, "nothing to post")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", `,"media":[99]`)), 400, "missing")
	c.want(c.do("POST", "/posts", "{"), 400, "could not read")
	c.want(c.do("DELETE", "/posts/1", ""), 200, "")
	c.want(c.do("DELETE", "/posts/1", ""), 409, "no longer exists")
	c.want(c.do("POST", "/posts/2/resolve", "{}"), 400, "Say whether")
}

func TestAltTextLimit(t *testing.T) {
	c, _ := newClient(t)
	c.login("correct horse")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "x", `,"acc":["fb"],"alt":{"1":"`+strings.Repeat("é", 1000)+`"}`)), 200, "")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "x", `,"acc":["fb"],"alt":{"1":"`+strings.Repeat("é", 1001)+`"}`)), 400, "at most 1,000")
}

func TestMedia(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	png := string(pngFile(40, 40))
	rec := c.do("POST", "/media?name=..%2F..%2Fcat.png", png)
	c.want(rec, 200, `"name":"cat.png","kind":"image"`)
	var m Media
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	got := c.do("GET", m.URL, "")
	if got.Body.String() != png || got.Header().Get("Content-Type") != "image/png" {
		t.Fatal("the file came back changed")
	}
	c.want(c.do("POST", "/media?name=a.mov", "\x00\x00\x00\x14ftypqt  \x00\x00"), 200, `"video"`)
	c.want(c.do("POST", "/media?name=a.pdf", "%PDF-1.7"), 200, `"pdf"`)
	c.want(c.do("POST", "/media?name=fake.png", "<html><script>"), 400, "cannot be used")
	c.want(c.do("POST", "/media?name=a.svg", "<svg xmlns='http://www.w3.org/2000/svg'>"), 400, "cannot be used")
	c.want(c.do("POST", "/media?name=half.png", png[:len(png)/2]), 400, "half.png cannot be used")
	c.want(c.do("POST", "/media?name=empty.png", ""), 400, "empty")
	c.want(c.do("GET", "/media/nope.png", ""), 404, "")
	if files, _ := os.ReadDir(w.mediaDir); len(files) != 3 {
		t.Fatalf("%d files on disk, want 3", len(files))
	}
}

func TestLoadEnv(t *testing.T) {
	path := t.TempDir() + "/.env"
	os.WriteFile(path, []byte("# note\r\nTAPAL_T1 = a=b#c \nTAPAL_T2=\"x y\"\nTAPAL_T3=file\n\nnonsense\n"), 0o600)
	t.Setenv("TAPAL_T3", "already set")
	t.Cleanup(func() { os.Unsetenv("TAPAL_T1"); os.Unsetenv("TAPAL_T2") })
	if err := loadEnv(path); err != nil {
		t.Fatal(err)
	}
	if a, b, c := os.Getenv("TAPAL_T1"), os.Getenv("TAPAL_T2"), os.Getenv("TAPAL_T3"); a != "a=b#c" || b != "x y" || c != "already set" {
		t.Fatal(a, b, c)
	}
}

func TestImportAndIdeas(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"2027-01-15-soup/x/caption.md":"When: 10:30\n\n> Soup","2027-01-15-soup/x/a.png":"","notes/x/caption.md":"> no date"}}`), 200, `"at":"2027-01-15T10:30:00+05:30"`)
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"../x":"y"}}`), 400, "could not read")
	c.want(c.do("POST", "/import", `{"zone":"Nowhere","files":{}}`), 400, "time zone")

	past := `{"date":"2026-01-01T10:00:00Z","text":"old","acc":["x"],"options":{"topic":"Food"}}`
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["fb"],"media":[99]}]}`), 400, "missing")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["nobody"]}]}`), 500, "")
	if posts, _ := w.store.Posts(); len(posts) != 0 {
		t.Fatal("half an idea was saved", posts)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[]}`), 400, "no posts")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`]}`), 200, `"source":"2027-01-15-soup"`)
	posts, err := w.store.Posts()
	if err != nil || len(posts) != 1 || posts[0].Status != draft || posts[0].Idea == 0 || posts[0].Options.Topic != "Food" {
		t.Fatalf("%+v %v", posts, err)
	}
	c.want(c.do("DELETE", "/posts/"+strconv.FormatInt(posts[0].ID, 10), ""), 200, `"ideas":[]`)
}

func TestSettings(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata"}`), 401, "")
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("GET", "/state", ""), 200, `"zone":""`)
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata","usual":{"ig":"19:30","nobody":"10:00"}}`), 200, `"name":"@me","usual":"19:30"`)
	c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"fb":"13:35"}}`), 200, `"usual":"19:30"`)
	c.want(c.do("GET", "/state", ""), 200, `"zone":"Europe/London"`)
	for _, zone := range []string{"", "Local", "Nowhere", "../etc/passwd"} {
		c.want(c.do("POST", "/settings", `{"zone":"`+zone+`"}`), 400, "time zone")
	}
	for _, at := range []string{"25:00", "9:00", "noon", "19:30:00"} {
		c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"ig":"`+at+`"}}`), 400, "19:30")
	}
	if err := addMockAccounts(w.store); err != nil { // as at every start
		t.Fatal(err)
	}
	c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"fb":""}}`), 200, `"usual":"19:30"`)
}

func TestEditIdea(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/ideas/1", `{"name":"x"}`), 401, "")
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"folder","posts":[{"date":"2027-01-15T10:00:00Z","text":"a","acc":["fb"]}]}`), 200, `"name":"Soup"`)
	c.want(c.do("POST", "/ideas/1", `{"name":" Winter soup ","notes":"Reply fast\n","source":"other"}`), 200, `"name":"Winter soup","notes":"Reply fast","source":"folder"`)
	c.want(c.do("POST", "/ideas/1", `{"name":"  ","notes":"x"}`), 400, "name")
	c.want(c.do("POST", "/ideas/1", `{"name":"a","notes":"`+strings.Repeat("x", maxTextBytes)+`"}`), 400, "")
	c.want(c.do("POST", "/ideas/99", `{"name":"a"}`), 409, "changed")
	c.want(c.do("GET", "/state", ""), 200, `"name":"Winter soup","notes":"Reply fast"`)
}
