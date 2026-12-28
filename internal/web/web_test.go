package web

import (
	"context"
	"errors"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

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

func TestSettings(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata"}`), 401, "")
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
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
	if err := store.AddAccounts(w.Store); err != nil { // as at every start
		t.Fatal(err)
	}
	c.want(c.do("POST", "/settings", `{"zone":"Europe/London","usual":{"fb":""}}`), 200, `"usual":"19:30"`)
}

func TestLiveModeNeedsAConnection(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	vault, err := store.NewVault(store.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	connect := func(expires time.Time) {
		t.Helper()
		if err := w.Store.SaveLogin("li", post.Login{Token: "TOKEN", Expires: expires, ID: "urn:li:person:me", Name: "Maya"}, vault); err != nil {
			t.Fatal(err)
		}
	}
	w.Live = true
	c.login("correct horse")
	connect(time.Now().Add(time.Hour))
	body := strings.Replace(postJSON(time.Hour, "hi", ""), `"fb"`, `"li"`, 1)
	c.want(c.do("GET", "/state", ""), 200, `"live":true`)
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", "")), 400, "Facebook is not connected")
	c.want(c.do("POST", "/posts", postJSON(time.Hour, "hi", `,"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", body), 200, "")
	connect(time.Now().Add(-time.Minute))
	c.want(c.do("POST", "/posts", body), 400, "login has ended")
}

func TestNeedsAddress(t *testing.T) {
	image, video := post.File{Kind: "image"}, post.File{Kind: "video"}
	for _, x := range []struct {
		platform string
		o        post.Options
		files    []post.File
		want     bool
	}{
		{"ig", post.Options{}, []post.File{image}, true},
		{"ig", post.Options{Kind: "story"}, []post.File{image}, true},
		{"ig", post.Options{}, []post.File{video, image}, true},
		{"ig", post.Options{}, []post.File{video}, false},
		{"ig", post.Options{}, []post.File{video, video}, false},
		{"ig", post.Options{Cover: 3}, []post.File{video}, true},
		{"ig", post.Options{ReelsOnly: true}, []post.File{video}, true},
		{"ig", post.Options{Kind: "reel", Paid: true}, []post.File{video}, true},
		{"ig", post.Options{Kind: "story", Cover: 3}, []post.File{video}, false},
		{"th", post.Options{}, []post.File{video}, true},
		{"th", post.Options{}, nil, false},
		{"fb", post.Options{}, []post.File{image}, false},
	} {
		if got := needsAddress(x.platform, x.o, x.files); got != x.want {
			t.Errorf("%s %+v %v: got %v", x.platform, x.o, x.files, got)
		}
	}

	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Store.DB.Exec(`UPDATE accounts SET expires_at = ? WHERE id = 'th'`, time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Store.DB.Exec(`INSERT INTO media (id, name, kind, file, size) VALUES (1, 'a', 'video', 'a.mp4', 1)`); err != nil {
		t.Fatal(err)
	}
	c.login("correct horse")
	body := func(rest string) string {
		return strings.Replace(postJSON(time.Hour, "hi", rest), `"fb"`, `"th"`, 1)
	}
	c.want(c.do("POST", "/posts", body(`,"media":[1]`)), 200, "") // practising needs none
	w.Live = true
	c.want(c.do("POST", "/posts", body(`,"media":[1]`)), 400, "Threads fetches these files from a public address")
	c.want(c.do("POST", "/posts", body(`,"media":[1],"draft":true`)), 200, "")
	c.want(c.do("POST", "/posts", body("")), 200, "")
	links, err := public.New("https://files.example")
	if err != nil {
		t.Fatal(err)
	}
	w.Links = links
	c.want(c.do("POST", "/posts", body(`,"media":[1]`)), 200, "")
}

func TestXLimit(t *testing.T) {
	c, w := newClient(t)
	const path = "/settings/x-limit"
	c.want(c.do("POST", path, `{"limit":1}`), 401, "")
	c.login("correct horse")
	c.want(c.do("GET", "/state", ""), 200, `"x":{"spent":0,"cap":5000000}`)
	if _, err := w.Store.Spend("post", 1, 15_000, time.Now()); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[string]string{"7.5": "7500000", "0.29": "290000", "1.15": "1150000", "0": "0", "10000": "10000000000", "9999.99": "9999990000"} {
		c.want(c.do("POST", path, `{"limit":`+limit+`}`), 200, `"x":{"spent":15000,"cap":`+want+`}`)
		c.want(c.do("GET", "/state", ""), 200, `"cap":`+want+`}`)
	}
	c.want(c.do("POST", path, `{"limit":2}`), 200, "")
	for _, bad := range []string{`{"limit":-1}`, `{"limit":-0.001}`, `{"limit":10000.01}`, `{"limit":0.015}`, `{"limit":1e-9}`, `{"limit":null}`, `{}`} {
		c.want(c.do("POST", path, bad), 400, "from 0 to 10000")
	}
	for _, bad := range []string{`{"limit":"5"}`, `{"limit":1e999}`, `{"limit":NaN}`, ""} {
		c.want(c.do("POST", path, bad), 400, "")
	}
	c.want(c.do("GET", "/state", ""), 200, `"cap":2000000}`)
}

func TestXPostOverTheWholeLimit(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	vault, err := store.NewVault(store.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Store.SaveLogin("x", post.Login{Token: "TOKEN", Expires: time.Now().Add(time.Hour), ID: "1", Name: "@me"}, vault); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Store.DB.Exec(`INSERT INTO media (id, name, kind, file, size) VALUES (1, 'a', 'image', 'a.gif', 1), (2, 'b', 'video', 'b.mp4', 1)`); err != nil {
		t.Fatal(err)
	}
	limit := func(n int64) {
		t.Helper()
		if err := w.Store.SetCap(n); err != nil {
			t.Fatal(err)
		}
	}
	x := func(text, rest string) string {
		return strings.Replace(postJSON(time.Hour, text, rest), `"fb"`, `"x"`, 1)
	}
	c.login("correct horse")
	limit(0)
	c.want(c.do("POST", "/posts", x("hi", "")), 200, "") // practising costs nothing
	w.Live = true
	c.want(c.do("POST", "/posts", x("hi", "")), 400, "X would charge about $0.015 for this, and your limit is $0.00 for a whole month")
	c.want(c.do("POST", "/posts", x("hi", `,"draft":true`)), 200, "")
	limit(20_000)
	if _, err := w.Store.Spend("post", 1, 20_000, time.Now()); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/posts", x("hi", "")), 200, "") // next month there is money again
	c.want(c.do("POST", "/posts", x("hi", `,"comment":" "`)), 200, "")
	c.want(c.do("POST", "/posts", x("hi", `,"comment":"more"`)), 400, "$0.03 ")
	c.want(c.do("POST", "/posts", x("see example.com", "")), 400, "$0.20 ")
	c.want(c.do("POST", "/posts", x("see example.com", `,"per":{"x":"hi"}`)), 200, "")
	c.want(c.do("POST", "/posts", x("$AAPL and $TSLA", "")), 400, "at most one cashtag")
	c.want(c.do("POST", "/posts", x("hi", `,"comment":"$AAPL and $TSLA"`)), 400, "at most one cashtag")
	limit(35_000)
	c.want(c.do("POST", "/posts", x("hi", `,"media":[1],"alt":{"1":"A cat"}`)), 200, "") // exactly the limit
	limit(34_999)
	c.want(c.do("POST", "/posts", x("hi", `,"media":[1],"alt":{"1":"A cat"}`)), 400, "$0.035 ")
	c.want(c.do("POST", "/posts", x("hi", `,"media":[1],"alt":{"1":" "}`)), 200, "")
	c.want(c.do("POST", "/posts", x("hi", `,"media":[2],"alt":{"2":"A film"}`)), 200, "")
	if err := errors.Join(w.Store.ForgetLogin("x"), w.Store.SetByHand(true)); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/posts", x("$AAPL and $TSLA", "")), 200, "") // only apps may not
}

func TestReminderSettings(t *testing.T) {
	c, w := newClient(t)
	const path = "/settings/reminder"
	c.want(c.do("POST", path, `{"what":"notes","on":true}`), 401, "")
	c.login("correct horse")
	c.want(c.do("GET", "/state", ""), 200, `"alerts":false,"remind":{"comments":false,"notes":false}`)
	c.want(c.do("POST", path, `{"what":"notes","on":true}`), 400, "TAPAL_ALERT_URL")
	w.Alert = func(context.Context, string) error { return nil }
	c.want(c.do("POST", path, `{"what":"notes","on":true}`), 200, `"alerts":true,"remind":{"comments":false,"notes":true}`)
	c.want(c.do("POST", path, `{"what":"comments","on":true}`), 200, `"remind":{"comments":true,"notes":true}`)
	c.want(c.do("POST", path, `{"what":"mode","on":false}`), 400, "does not know")
	w.Alert = nil // off still works without an address
	c.want(c.do("POST", path, `{"what":"notes","on":false}`), 200, `"alerts":false,"remind":{"comments":true,"notes":false}`)
}

// Without this, Cloudflare keeps scripts and pictures of the page for hours after an update.
func TestNothingOldAfterAnUpdate(t *testing.T) {
	h := (&Web{}).Handler()
	for _, path := range []string{"/login", "/style.css", "/js/main.js", "/app/icon.svg"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("Cache-Control"); rec.Code != 200 || got != "private, no-cache" {
			t.Errorf("%s: %d, %q", path, rec.Code, got)
		}
	}
	// Some browsers still keep files from before that header, so each version has its own addresses.
	page, err := homePage()
	if err != nil {
		t.Fatal(err)
	}
	all := regexp.MustCompile(`/(style\.css|js/\w+\.js)[^"]*"`).FindAllString(string(page), -1)
	if len(all) < 10 {
		t.Fatal("found only", all)
	}
	for _, link := range all {
		if !regexp.MustCompile(`\?v=[0-9a-f]{12}"$`).MatchString(link) {
			t.Error("no version:", link)
		}
	}
}

func TestXByHand(t *testing.T) {
	c, w := newClient(t)
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	w.Live = true
	if err := w.Store.SetCap(0); err != nil { // costs do not matter by hand
		t.Fatal(err)
	}
	c.want(c.do("POST", "/settings/x-by-hand", `{"on":true}`), 401, "")
	c.login("correct horse")
	body := strings.Replace(postJSON(time.Hour, "hi", ""), `"fb"`, `"x"`, 1)
	c.want(c.do("POST", "/posts", body), 400, "X is not connected")
	c.want(c.do("POST", "/settings/x-by-hand", `{"on":true}`), 200, `"hand":true`)
	c.want(c.do("POST", "/posts", body), 200, "")
	thread := func(second string) string {
		return strings.Replace(body, `{`, `{"more":[{"text":"`+second+`","media":[]}],`, 1)
	}
	c.want(c.do("POST", "/posts", thread("two")), 200, `"text":"two"`)
	c.want(c.do("POST", "/posts", thread(strings.Repeat("a", 281))), 400, "Part 2: ")
	c.want(c.do("POST", "/settings/x-by-hand", `{"on":false}`), 200, "disconnected before")
	c.want(c.do("POST", "/posts", body), 400, "X is not connected")
}
