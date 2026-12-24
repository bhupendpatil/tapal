package web

import (
	"bytes"
	"encoding/json"
	"image/png"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Browsers fetch these without the login cookie, so they have to be open.
func TestCanBeInstalledWithoutLogin(t *testing.T) {
	c, _ := newClient(t)
	get := func(path, kind string) []byte {
		t.Helper()
		rec := c.do("GET", path, "")
		if got := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || !strings.HasPrefix(got, kind) {
			t.Fatalf("%s: got %d %s, want %s", path, rec.Code, got, kind)
		}
		return rec.Body.Bytes()
	}
	size := func(path string) int {
		t.Helper()
		pic, err := png.DecodeConfig(bytes.NewReader(get(path, "image/png")))
		if err != nil || pic.Width != pic.Height {
			t.Fatalf("%s: %v, %d x %d", path, err, pic.Width, pic.Height)
		}
		return pic.Width
	}

	var app struct {
		Name    string `json:"name"`
		Start   string `json:"start_url"`
		Display string `json:"display"`
		Icons   []struct{ Src, Sizes, Purpose string }
	}
	if err := json.Unmarshal(get("/app/manifest.json", "application/json"), &app); err != nil {
		t.Fatal(err)
	}
	if app.Name != "Tapal" || app.Start != "/" || app.Display != "standalone" {
		t.Errorf("got %+v", app)
	}
	have := map[string]bool{}
	for _, i := range app.Icons {
		have[i.Sizes+i.Purpose] = true
		if want := map[int]string{192: "192x192", 512: "512x512"}[size("/app/"+i.Src)]; i.Sizes != want {
			t.Errorf("%s says it is %s, but it is %s", i.Src, i.Sizes, want)
		}
	}
	if !have["192x192"] || !have["512x512"] || !have["512x512maskable"] {
		t.Errorf("an icon is missing: %v", have)
	}
	if size("/app/icon-apple-180.png") != 180 {
		t.Error("the icon for Apple is not 180 wide")
	}
	if icon := string(get("/app/icon.svg", "image/svg+xml")); strings.Contains(icon, "<text") {
		t.Error("the icon needs a font")
	}

	pages := map[string]string{}
	for _, path := range []string{"/login", "/guide"} {
		pages[path] = string(get(path, "text/html"))
	}
	c.login("correct horse")
	pages["/"] = string(get("/", "text/html"))
	for path, page := range pages {
		for _, tag := range []string{`rel="icon" href="/app/icon.svg"`, `rel="apple-touch-icon" href="/app/icon-apple-180.png"`, `rel="manifest" href="/app/manifest.json"`, `name="theme-color"`} {
			if !strings.Contains(page, tag) {
				t.Errorf("%s does not have %s", path, tag)
			}
		}
		// Without "cover", the phone itself keeps the page clear of the notch and the home bar.
		if regexp.MustCompile(`viewport-fit\s*=\s*cover`).MatchString(page) {
			t.Errorf("%s goes under the notch", path)
		}
	}
}

func TestFileTypesDoNotDependOnTheComputer(t *testing.T) {
	for _, ext := range []string{".css", ".js", ".svg", ".json", ".png"} {
		mime.AddExtensionType(ext, "text/plain")
	}
	c, _ := newClient(t)
	for path, want := range map[string]string{"/style.css": "text/css", "/app/icon.svg": "image/svg+xml", "/app/manifest.json": "application/json", "/app/icon-apple-180.png": "image/png"} {
		if got := c.do("GET", path, "").Header().Get("Content-Type"); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := mime.TypeByExtension(".js"); !strings.HasPrefix(got, "text/javascript") {
		t.Error(got)
	}
}
