// Package web is the page and everything it can ask for.
package web

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bhupendpatil/tapal/internal/linkedin"
	"github.com/bhupendpatil/tapal/internal/meta"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

//go:embed static
var embedded embed.FS

const (
	sessionFor   = 30 * 24 * time.Hour
	maxLogins    = 10 // wrong passwords allowed per minute
	maxUpload    = 1 << 30
	undoTime     = 6 * time.Second
	maxTextBytes = 256 << 10
	maxComment   = 1250 // LinkedIn's limit; Facebook allows more
	maxAlt       = 1000
)

type Web struct {
	Store        *store.Store
	Password     string
	MediaDir     string
	Secure       bool
	Live         bool                                // posts for real
	Guide        string                              // GUIDE.md
	Base         string                              // the address that platforms send the user back to
	LinkedIn     *linkedin.App                       // nil without its keys
	LinkedInPage *linkedin.App                       // the second app; nil without its keys
	Facebook     *meta.App                           // nil without its keys
	Threads      *meta.Threads                       // nil without its keys
	X            loginApp                            // nil without its keys
	YouTube      loginApp                            // nil without its keys
	Links        *public.Links                       // nil without a public address
	Vault        cipher.AEAD                         // nil without TAPAL_SECRET_KEY
	Alert        func(context.Context, string) error // nil without an address

	Measures func(platform string) bool         // whether it tells how posts did
	AskNow   func(context.Context, int64) error // asks how a post did

	mu     sync.Mutex
	wrong  int
	window time.Time
	try    loginTry
	choice pageChoice

	aiFiles map[string]time.Time // addresses that take one file from an AI app, and until when
	aiHour  aiHour
}

type Account struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Usual    string `json:"usual"`   // usual time to post, in the user's time zone
	Expires  int64  `json:"expires"` // when its login ends, 0 if not connected
	Hand     bool   `json:"hand"`    // the user posts there themselves
	// Whether the platform tells Tapal how posts did, and what the user has to do if it refuses.
	Measured     bool   `json:"measured"`
	MeasureError string `json:"measureError"`
}

type Media struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
	Gone bool   `json:"gone"` // deleted, as its posts are out
}

type State struct {
	Live     bool            `json:"live"`
	Zone     string          `json:"zone"`
	Accounts []Account       `json:"accounts"`
	Media    []Media         `json:"media"`
	Ideas    []store.IdeaRow `json:"ideas"`
	Posts    []*post.Post    `json:"posts"`
	Snippets []store.Snippet `json:"snippets"`
	X        XCosts          `json:"x"`
	Alerts   bool            `json:"alerts"` // there is an address to send to
	Remind   Remind          `json:"remind"`
	AI       AI              `json:"ai"`
}

// AI is what the user's AI app may do.
type AI struct {
	On     bool  `json:"on"` // it has a key
	Drafts bool  `json:"drafts"`
	Used   int64 `json:"used"`
}

// Remind says which reminders are on.
type Remind struct {
	Comments bool `json:"comments"`
	Notes    bool `json:"notes"`
}

// XCosts is in millionths of a dollar.
type XCosts struct {
	Spent int64 `json:"spent"` // this month
	Cap   int64 `json:"cap"`
}

var fileTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".json": "application/json",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

func (w *Web) Handler() http.Handler {
	files, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}
	// Go asks Windows for these, where any program can have changed them. Browsers refuse a page with wrong ones.
	for ext, kind := range fileTypes {
		mime.AddExtensionType(ext, kind)
	}
	file := func(name string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) { http.ServeFileFS(rw, r, files, name) }
	}
	page, err := fs.ReadFile(files, "guide.html")
	if err != nil {
		panic(err)
	}
	text := guideHTML(w.Guide)
	v, err := version()
	if err != nil {
		panic(err)
	}
	guide := strings.NewReplacer("{{GUIDE}}", text, "{{CONTENTS}}", contents(text)).Replace(string(page))
	mux := http.NewServeMux()
	mux.Handle("GET /style.css", known(v, file("style.css")))
	mux.Handle("GET /js/", known(v, http.FileServerFS(files)))
	mux.Handle("GET /app/", known(v, http.FileServerFS(files))) // open without a login: browsers fetch the manifest without cookies
	mux.HandleFunc("GET /login", func(rw http.ResponseWriter, r *http.Request) {
		if ok, _ := w.loggedIn(r); ok { // the Back button leads here
			http.Redirect(rw, r, "/", http.StatusSeeOther)
			return
		}
		known(v, file("login.html")).ServeHTTP(rw, r)
	})
	mux.Handle("GET /guide", known(fmt.Sprintf("%x", sha256.Sum256([]byte(guide))), http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		http.ServeContent(rw, r, "guide.html", time.Time{}, strings.NewReader(guide))
	})))
	mux.HandleFunc("POST /login", w.login)
	mux.HandleFunc("POST /logout", w.logout)
	mux.HandleFunc("GET /{$}", w.private(w.home))
	mux.HandleFunc("GET /state", w.private(w.serveState))
	mux.HandleFunc("GET /log.csv", w.private(w.postedLog))
	mux.HandleFunc("POST /posts", w.private(w.savePost))
	mux.HandleFunc("POST /import", w.private(w.readFolder))
	mux.HandleFunc("POST /ideas", w.private(w.addIdea))
	mux.HandleFunc("DELETE /posts/{id}", w.private(w.deletePost))
	mux.HandleFunc("POST /posts/{id}/split", w.private(w.splitPost))
	mux.HandleFunc("POST /ideas/{id}", w.private(w.editIdea))
	mux.HandleFunc("POST /ideas/{id}/move", w.private(w.moveIdea))
	mux.HandleFunc("POST /posts/{id}/resolve", w.private(w.resolvePost))
	mux.HandleFunc("POST /posts/{id}/comment", w.private(w.resolveComment))
	mux.HandleFunc("POST /posts/{id}/stats", w.private(w.askStats))
	mux.HandleFunc("GET /youtube/playlists", w.private(w.playlists))
	mux.HandleFunc("POST /snippets", w.private(w.saveSnippet))
	mux.HandleFunc("DELETE /snippets/{id}", w.private(w.deleteSnippet))
	mux.HandleFunc("POST /settings", w.private(w.saveSettings))
	mux.HandleFunc("POST /settings/x-limit", w.private(w.saveXLimit))
	mux.HandleFunc("POST /settings/x-by-hand", w.private(w.saveByHand))
	mux.HandleFunc("POST /settings/reminder", w.private(w.saveReminder))
	mux.HandleFunc("POST /settings/ai", w.private(w.saveAI))
	mux.HandleFunc("POST /settings/ai/drafts", w.private(w.saveAIDrafts))
	mux.HandleFunc("POST /mcp", w.forAI(w.mcp)) // these two have a key of their own
	mux.HandleFunc("PUT /mcp/files/{key}", w.aiUpload)
	mux.HandleFunc("POST /check", w.private(w.checkSetup))
	mux.HandleFunc("POST "+connectPath, w.private(w.connect(w.profile)))
	mux.HandleFunc("GET "+connectPath, w.private(w.connected(w.profile)))
	mux.HandleFunc("DELETE "+connectPath, w.private(w.disconnect("li")))
	mux.HandleFunc("POST "+connectPath+"-page", w.private(w.connect(w.page)))
	mux.HandleFunc("GET "+connectPath+"-page", w.private(w.connected(w.page)))
	mux.HandleFunc("DELETE "+connectPath+"-page", w.private(w.disconnect("lp")))
	mux.HandleFunc("POST "+connectPath+"-page/choose", w.private(w.choosePage))
	mux.HandleFunc("POST /connect/facebook", w.private(w.connectMeta("fb")))
	mux.HandleFunc("DELETE /connect/facebook", w.private(w.disconnect("fb")))
	mux.HandleFunc("POST /connect/instagram", w.private(w.connectMeta("ig")))
	mux.HandleFunc("DELETE /connect/instagram", w.private(w.disconnect("ig")))
	mux.HandleFunc("POST /connect/threads", w.private(w.connect(w.threads)))
	mux.HandleFunc("GET /connect/threads", w.private(w.connected(w.threads)))
	mux.HandleFunc("POST /connect/threads/paste", w.private(w.pasted(w.threads)))
	mux.HandleFunc("DELETE /connect/threads", w.private(w.disconnect("th")))
	mux.HandleFunc("POST /connect/x", w.private(w.connect(w.x)))
	mux.HandleFunc("GET /connect/x", w.private(w.connected(w.x)))
	mux.HandleFunc("DELETE /connect/x", w.private(w.disconnect("x")))
	mux.HandleFunc("POST /connect/youtube", w.private(w.connect(w.youtube)))
	mux.HandleFunc("GET /connect/youtube", w.private(w.connected(w.youtube)))
	mux.HandleFunc("DELETE /connect/youtube", w.private(w.disconnectYouTube))
	mux.HandleFunc("POST /media", w.private(w.upload))
	mux.HandleFunc("GET /media/{file}", w.private(w.serveMedia))
	mux.HandleFunc("GET /small/{file}", w.private(w.serveSmall))
	if w.Links != nil { // open without a login, for a Tapal with a public address of its own
		mux.Handle("GET /files/", http.StripPrefix("/files", w.Links))
	}

	// Refuses changes sent by other websites.
	safe := packed(http.NewCrossOriginProtection().Handler(mux))
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		h := rw.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "private, no-cache") // or a browser, or Cloudflare in between, mixes the old and the new page after an update
		safe.ServeHTTP(rw, r)
	})
}

// userError is safe to show in the browser. Anything else is logged and hidden.
type userError struct{ msg string }

func (e userError) Error() string { return e.msg }

func (w *Web) fail(rw http.ResponseWriter, err error) {
	msg, status := said(err)
	http.Error(rw, msg, status)
}

func (w *Web) state() (*State, error) {
	st := &State{Live: w.Live, Alerts: w.Alert != nil, Accounts: []Account{}, Media: []Media{}}
	rows, err := w.Store.DB.Query(`SELECT id, platform, name, usual, expires_at, stats_error FROM accounts ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Platform, &a.Name, &a.Usual, &a.Expires, &a.MeasureError); err != nil {
			return nil, err
		}
		a.Measured = w.Live && a.Expires != 0 && w.Measures != nil && w.Measures(a.Platform)
		if !a.Measured {
			a.MeasureError = ""
		}
		st.Accounts = append(st.Accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hand, err := w.Store.ByHand()
	if err != nil {
		return nil, err
	}
	for i := range st.Accounts {
		st.Accounts[i].Hand = hand && st.Accounts[i].ID == "x"
	}
	media, err := w.Store.DB.Query(`SELECT id, name, kind, file, gone FROM media ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer media.Close()
	for media.Next() {
		var m Media
		if err := media.Scan(&m.ID, &m.Name, &m.Kind, &m.URL, &m.Gone); err != nil {
			return nil, err
		}
		m.URL = "/media/" + m.URL
		st.Media = append(st.Media, m)
	}
	if err := media.Err(); err != nil {
		return nil, err
	}
	if st.Zone, err = w.Store.Zone(); err != nil {
		return nil, err
	}
	if st.Ideas, err = w.Store.Ideas(); err != nil {
		return nil, err
	}
	if st.Snippets, err = w.Store.Snippets(); err != nil {
		return nil, err
	}
	if st.X.Spent, st.X.Cap, err = w.Store.Costs(time.Now()); err != nil {
		return nil, err
	}
	comments, notes, err := w.Store.Reminders()
	if err != nil {
		return nil, err
	}
	st.Remind = Remind{comments > 0, notes > 0}
	ai, err := w.Store.AI()
	if err != nil {
		return nil, err
	}
	st.AI = AI{ai.Hash != "", ai.Drafts, ai.Used}
	st.Posts, err = w.Store.Posts()
	return st, err
}

// home sends the page with its posts already inside, so there is no loading screen.
func (w *Web) home(rw http.ResponseWriter, r *http.Request) error {
	st, err := w.state()
	if err != nil {
		return err
	}
	page, err := homePage()
	if err != nil {
		return err
	}
	data, err := json.Marshal(st) // escapes <, > and &, so post text cannot close the script tag
	if err != nil {
		return err
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = rw.Write(bytes.Replace(page, []byte("{{STATE}}"), data, 1))
	return ignoreClosed(err)
}

func (w *Web) reply(rw http.ResponseWriter, id int64) error {
	st, err := w.state()
	if err != nil {
		return err
	}
	return writeJSON(rw, map[string]any{"id": id, "state": st})
}

func writeJSON(rw http.ResponseWriter, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	rw.Header().Set("Content-Type", "application/json")
	_, err = rw.Write(data)
	return ignoreClosed(err)
}

// A browser that went away is not a fault, and it is too late to send an error page.
func ignoreClosed(err error) error {
	if err != nil {
		log.Printf("web: sending reply: %v", err)
	}
	return nil
}

func readJSON(rw http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16<<20)).Decode(v); err != nil {
		return userError{"Tapal could not read that request."}
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func (w *Web) saveSettings(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		Zone  string            `json:"zone"`
		Usual map[string]string `json:"usual"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	// "" and "Local" would mean the server's own zone.
	if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" || in.Zone == "Local" {
		return userError{"Pick a time zone from the list."}
	}
	for _, t := range in.Usual {
		if _, err := time.Parse("15:04", t); t != "" && (err != nil || len(t) != 5) {
			return userError{"A usual time looks like 19:30."}
		}
	}
	if err := w.Store.SaveSettings(in.Zone, in.Usual); err != nil {
		return err
	}
	return w.reply(rw, 0)
}

func (w *Web) saveXLimit(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		Limit *float64 `json:"limit"` // in dollars
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.Limit == nil || *in.Limit < 0 || *in.Limit > 10_000 || math.Round(*in.Limit*100)/100 != *in.Limit {
		return userError{"The limit for X is an amount in dollars from 0 to 10000, such as 5 or 7.50."}
	}
	if err := w.Store.SetCap(int64(math.Round(*in.Limit*100)) * 10_000); err != nil {
		return err
	}
	return w.reply(rw, 0)
}

func (w *Web) saveByHand(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		On bool `json:"on"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if err := w.Store.SetByHand(in.On); err != nil {
		return err
	}
	return w.reply(rw, 0)
}

func (w *Web) saveReminder(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		What string `json:"what"`
		On   bool   `json:"on"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	switch {
	case in.What != "comments" && in.What != "notes":
		return userError{"Tapal does not know that reminder."}
	case in.On && w.Alert == nil:
		return userError{"Tapal has no address to send reminders to. Put one in .env after TAPAL_ALERT_URL, and restart Tapal."}
	}
	if err := w.Store.SetReminder(in.What, in.On, time.Now()); err != nil {
		return err
	}
	return w.reply(rw, 0)
}
