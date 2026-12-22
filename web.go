package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing/fstest"
	"time"
	"unicode/utf8"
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
	store    *Store
	password string
	mediaDir string
	secure   bool

	mu     sync.Mutex
	wrong  int
	window time.Time
}

type Account struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Usual    string `json:"usual"` // usual time to post, in the user's time zone
}

type Media struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

type State struct {
	Zone     string    `json:"zone"`
	Accounts []Account `json:"accounts"`
	Media    []Media   `json:"media"`
	Ideas    []IdeaRow `json:"ideas"`
	Posts    []*Post   `json:"posts"`
}

func (w *Web) Handler() http.Handler {
	files, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}
	file := func(name string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) { http.ServeFileFS(rw, r, files, name) }
	}
	page, err := fs.ReadFile(files, "guide.html")
	if err != nil {
		panic(err)
	}
	guide := strings.Replace(string(page), "{{GUIDE}}", guideHTML(guideText), 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /style.css", file("style.css"))
	mux.HandleFunc("GET /app.js", file("app.js"))
	mux.HandleFunc("GET /login", file("login.html"))
	mux.HandleFunc("GET /guide", func(rw http.ResponseWriter, r *http.Request) {
		http.ServeContent(rw, r, "guide.html", time.Time{}, strings.NewReader(guide))
	})
	mux.HandleFunc("POST /login", w.login)
	mux.HandleFunc("POST /logout", w.logout)
	mux.HandleFunc("GET /{$}", w.private(w.home))
	mux.HandleFunc("GET /state", w.private(func(rw http.ResponseWriter, r *http.Request) error { return w.reply(rw, 0) }))
	mux.HandleFunc("POST /posts", w.private(w.savePost))
	mux.HandleFunc("POST /import", w.private(w.readFolder))
	mux.HandleFunc("POST /ideas", w.private(w.addIdea))
	mux.HandleFunc("DELETE /posts/{id}", w.private(w.deletePost))
	mux.HandleFunc("POST /posts/{id}/split", w.private(w.splitPost))
	mux.HandleFunc("POST /ideas/{id}", w.private(w.editIdea))
	mux.HandleFunc("POST /ideas/{id}/move", w.private(w.moveIdea))
	mux.HandleFunc("POST /posts/{id}/resolve", w.private(w.resolvePost))
	mux.HandleFunc("POST /posts/{id}/comment", w.private(w.resolveComment))
	mux.HandleFunc("POST /settings", w.private(w.saveSettings))
	mux.HandleFunc("POST /media", w.private(w.upload))
	mux.HandleFunc("GET /media/{file}", w.private(w.serveMedia))

	// Refuses changes sent by other websites.
	safe := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		h := rw.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		safe.ServeHTTP(rw, r)
	})
}

/* Login */

// The password is part of the hash, so changing it logs every device out.
func (w *Web) sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token + "\x00" + w.password))
	return hex.EncodeToString(sum[:])
}

func (w *Web) loggedIn(r *http.Request) (bool, error) {
	c, err := r.Cookie("tapal")
	if err != nil {
		return false, nil
	}
	var n int
	err = w.store.db.QueryRow(`SELECT count(*) FROM sessions WHERE hash = ? AND expires_at > ?`, w.sessionHash(c.Value), time.Now().UnixMilli()).Scan(&n)
	return n == 1, err
}

// shortcut: one limit for everyone, so an attacker can delay the owner's login; count per address if that happens
func (w *Web) tryPassword(password string) (why string) {
	w.mu.Lock() // counted and compared in one step, so many tries at once do not get past the limit
	defer w.mu.Unlock()
	if time.Since(w.window) > time.Minute {
		w.window, w.wrong = time.Now(), 0
	}
	if w.wrong >= maxLogins {
		return "wait"
	}
	got, want := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(w.password))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		w.wrong++
		return "wrong"
	}
	return ""
}

func (w *Web) login(rw http.ResponseWriter, r *http.Request) {
	http.NewResponseController(rw).SetReadDeadline(time.Now().Add(10 * time.Second)) // nobody can hold a connection open here
	r.Body = http.MaxBytesReader(rw, r.Body, 4<<10)
	if why := w.tryPassword(r.PostFormValue("password")); why != "" {
		http.Redirect(rw, r, "/login?"+why, http.StatusSeeOther)
		return
	}
	token, now := rand.Text(), time.Now()
	_, err := w.store.db.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, now.UnixMilli())
	if err == nil {
		_, err = w.store.db.Exec(`INSERT INTO sessions (hash, expires_at) VALUES (?, ?)`, w.sessionHash(token), now.Add(sessionFor).UnixMilli())
	}
	if err != nil {
		w.fail(rw, err)
		return
	}
	http.SetCookie(rw, &http.Cookie{Name: "tapal", Value: token, Path: "/", MaxAge: int(sessionFor.Seconds()), HttpOnly: true, Secure: w.secure, SameSite: http.SameSiteLaxMode})
	http.Redirect(rw, r, "/", http.StatusSeeOther)
}

func (w *Web) logout(rw http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("tapal"); err == nil {
		if _, err := w.store.db.Exec(`DELETE FROM sessions WHERE hash = ?`, w.sessionHash(c.Value)); err != nil {
			w.fail(rw, err)
			return
		}
	}
	http.SetCookie(rw, &http.Cookie{Name: "tapal", Path: "/", MaxAge: -1})
	http.Redirect(rw, r, "/login", http.StatusSeeOther)
}

// userError is safe to show in the browser. Anything else is logged and hidden.
type userError struct{ msg string }

func (e userError) Error() string { return e.msg }

func (w *Web) private(f func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		ok, err := w.loggedIn(r)
		if err != nil {
			w.fail(rw, err)
			return
		}
		if !ok && r.URL.Path == "/" {
			http.Redirect(rw, r, "/login", http.StatusSeeOther)
			return
		}
		if !ok {
			http.Error(rw, "Please log in again.", http.StatusUnauthorized)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		if err := f(rw, r); err != nil {
			w.fail(rw, err)
		}
	}
}

func (w *Web) fail(rw http.ResponseWriter, err error) {
	var u userError
	if errors.As(err, &u) {
		http.Error(rw, u.msg, http.StatusBadRequest)
		return
	}
	for _, known := range []error{errBusy, errCheck, errNoTarget, errNotFound, errSettled, errPosted, errNoComment, errOnly, errPast, errStale, errEdited} {
		if errors.Is(err, known) {
			msg := known.Error()
			http.Error(rw, strings.ToUpper(msg[:1])+msg[1:]+".", http.StatusConflict)
			return
		}
	}
	log.Printf("web: %v", err)
	http.Error(rw, "Something went wrong inside Tapal. Its log has the details.", http.StatusInternalServerError)
}

/* Pages and posts */

func (w *Web) state() (*State, error) {
	st := &State{Accounts: []Account{}, Media: []Media{}}
	rows, err := w.store.db.Query(`SELECT id, platform, name, usual FROM accounts ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Platform, &a.Name, &a.Usual); err != nil {
			return nil, err
		}
		st.Accounts = append(st.Accounts, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	media, err := w.store.db.Query(`SELECT id, name, kind, file FROM media ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer media.Close()
	for media.Next() {
		var m Media
		if err := media.Scan(&m.ID, &m.Name, &m.Kind, &m.URL); err != nil {
			return nil, err
		}
		m.URL = "/media/" + m.URL
		st.Media = append(st.Media, m)
	}
	if err := media.Err(); err != nil {
		return nil, err
	}
	if st.Zone, err = w.store.Zone(); err != nil {
		return nil, err
	}
	if st.Ideas, err = w.store.Ideas(); err != nil {
		return nil, err
	}
	st.Posts, err = w.store.Posts()
	return st, err
}

// home sends the page with its posts already inside, so there is no loading screen.
func (w *Web) home(rw http.ResponseWriter, r *http.Request) error {
	st, err := w.state()
	if err != nil {
		return err
	}
	page, err := embedded.ReadFile("static/index.html")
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

// check refuses anything that must not be saved, whichever way it arrived.
func (w *Web) check(p *Post, asDraft bool) error {
	size := len(p.Text)
	for _, t := range p.Per {
		size += len(t)
	}
	for _, t := range p.Alt {
		if utf8.RuneCountInString(t) > maxAlt {
			return userError{"An image description can have at most 1,000 characters."}
		}
	}
	if utf8.RuneCountInString(p.Comment) > maxComment {
		return userError{"A first comment can have at most 1,250 characters."}
	}
	now := time.Now()
	switch {
	case size > maxTextBytes:
		return userError{"This text is too long."}
	case !realDate(p.Date):
		return userError{"Pick a date and time."}
	case !asDraft && p.Date.Before(now):
		return userError{"That time has already passed. Pick a later one."}
	}
	if !asDraft {
		for _, acc := range p.Acc {
			text, own := p.Per[acc]
			if !own {
				text = p.Text
			}
			if strings.TrimSpace(text) == "" && len(p.Media) == 0 {
				return userError{"There is nothing to post yet."}
			}
		}
	}
	switch {
	case !slices.Contains([]string{"", "reel", "story"}, p.Options.Kind):
		return userError{"Pick a post, a Reel or a Story."}
	case utf8.RuneCountInString(p.Options.Title) > 400:
		return userError{"A title can have at most 400 characters."}
	case utf8.RuneCountInString(p.Options.Topic) > 50:
		return userError{"A Threads topic can have at most 50 characters."}
	}
	files := p.Media
	if p.Options.Cover != 0 {
		files = append(slices.Clone(files), p.Options.Cover)
	}
	for _, id := range files {
		var n int
		if err := w.store.db.QueryRow(`SELECT count(*) FROM media WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return userError{"One of the files is missing. Remove it and add it again."}
		}
	}
	if asDraft {
		return nil
	}
	return w.checkLimits(p)
}

// readFolder says what an idea's folder holds. The browser sends the names of all files,
// and the words of the .md files. Nothing is saved.
func (w *Web) readFolder(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		Zone  string            `json:"zone"`
		Files map[string]string `json:"files"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	loc, err := time.LoadLocation(in.Zone)
	if err != nil {
		return userError{"Tapal does not know this computer's time zone."}
	}
	fsys, folders := fstest.MapFS{}, map[string]bool{}
	for name, words := range in.Files {
		folder, _, ok := strings.Cut(name, "/")
		if !ok || !fs.ValidPath(name) {
			return userError{"Tapal could not read that folder."}
		}
		fsys[name], folders[folder] = &fstest.MapFile{Data: []byte(words)}, true
	}
	out := struct {
		Ideas    []*Idea  `json:"ideas"`
		Problems []string `json:"problems"`
	}{[]*Idea{}, []string{}}
	for _, f := range slices.Sorted(maps.Keys(folders)) {
		if idea, err := ReadIdea(fsys, f, loc); err != nil {
			out.Problems = append(out.Problems, err.Error())
		} else {
			out.Ideas = append(out.Ideas, idea)
		}
	}
	return writeJSON(rw, out)
}

func (w *Web) addIdea(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		IdeaRow
		Posts []*Post `json:"posts"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" || len(in.Name)+len(in.Notes) > maxTextBytes || len(in.Posts) == 0 {
		return userError{"This idea has no name or no posts, or its notes are too long."}
	}
	for _, p := range in.Posts {
		if p == nil {
			return userError{"Tapal could not read that request."}
		}
		if err := w.check(p, true); err != nil {
			return err
		}
	}
	id, err := w.store.AddIdea(in.IdeaRow, in.Posts)
	if err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) savePost(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		Post
		Draft bool `json:"draft"`
		Now   bool `json:"now"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	p := &in.Post
	if in.Now {
		p.Date = time.Now().Add(undoTime) // the server's clock, as the browser's may be wrong
	}
	if err := w.check(p, in.Draft); err != nil {
		return err
	}
	if err := w.store.SavePost(p, in.Draft); err != nil {
		return err
	}
	return w.reply(rw, p.ID)
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errNotFound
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
	if err := w.store.SaveSettings(in.Zone, in.Usual); err != nil {
		return err
	}
	return w.reply(rw, 0)
}

func (w *Web) splitPost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if id, err = w.store.SplitPost(id, in.Account); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) editIdea(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in IdeaRow
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return userError{"Give this idea a name."}
	case len(in.Name)+len(in.Notes) > maxTextBytes:
		return userError{"These notes are too long."}
	}
	if err := w.store.EditIdea(id, in.Name, strings.TrimSpace(in.Notes)); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) moveIdea(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	// The browser works out the times, because it knows the user's time zone.
	var in struct {
		Dates map[int64]time.Time `json:"dates"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	for _, d := range in.Dates {
		if !realDate(d) {
			return userError{"Pick a date and time."}
		}
	}
	if err := w.store.MoveIdea(id, in.Dates, time.Now()); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func realDate(d time.Time) bool { return d.Year() >= 2000 && d.Year() <= 2200 }

func (w *Web) deletePost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := w.store.DeletePost(id); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) resolveComment(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
		There   *bool  `json:"there"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.There == nil {
		return userError{"Say whether the comment is there."}
	}
	if err := w.store.ResolveComment(id, in.Account, *in.There); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) resolvePost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
		Posted  *bool  `json:"posted"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.Posted == nil {
		return userError{"Say whether the post is there."}
	}
	if err := w.store.Resolve(id, in.Account, *in.Posted); err != nil {
		return err
	}
	return w.reply(rw, id)
}

/* Media */

var mediaTypes = map[string]string{
	".jpg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".pdf": "application/pdf",
}

// sniff goes by the file's content, never its name.
func sniff(head []byte) (ext, kind string) {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		switch brand := string(head[8:12]); {
		case brand == "qt  ":
			return ".mov", "video"
		case strings.HasPrefix(brand, "iso"), strings.HasPrefix(brand, "mp4"), strings.HasPrefix(brand, "avc"), strings.HasPrefix(brand, "M4V"), brand == "MSNV", brand == "dash":
			return ".mp4", "video"
		}
		return "", "" // HEIC, AVIF and others
	}
	found := http.DetectContentType(head)
	for ext, t := range mediaTypes {
		if t == found {
			kind, _, _ := strings.Cut(t, "/")
			if ext == ".pdf" {
				kind = "pdf"
			}
			return ext, kind
		}
	}
	return "", ""
}

func (w *Web) upload(rw http.ResponseWriter, r *http.Request) error {
	name := filepath.Base(r.URL.Query().Get("name"))
	if !utf8.ValidString(name) || len(name) > 255 {
		name = "file"
	}
	body := http.MaxBytesReader(rw, r.Body, maxUpload)
	head := make([]byte, 512)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return userError{"That file is empty or could not be read."}
	}
	ext, kind := sniff(head[:n])
	if kind == "" {
		return userError{name + " cannot be used. Tapal takes JPEG, PNG, GIF, WebP, MP4, MOV, WebM and PDF files."}
	}

	file := strings.ToLower(rand.Text()) + ext
	path := filepath.Join(w.mediaDir, file)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	size, err := io.Copy(f, io.MultiReader(bytes.NewReader(head[:n]), body))
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil && kind == "image" {
		if why := openPicture(path); why != nil {
			err = userError{fmt.Sprintf("%s cannot be used: %v.", name, why)}
		}
	}
	var id int64
	if err == nil {
		err = w.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, ?, ?) RETURNING id`, file, name, kind, size).Scan(&id)
	}
	if err != nil {
		os.Remove(path)
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return userError{name + " is too big. The limit is 1 GB."}
		}
		return err
	}
	return writeJSON(rw, Media{id, name, kind, "/media/" + file})
}

func (w *Web) serveMedia(rw http.ResponseWriter, r *http.Request) error {
	file := r.PathValue("file")
	var n int
	if err := w.store.db.QueryRow(`SELECT count(*) FROM media WHERE file = ?`, file).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		http.NotFound(rw, r)
		return nil
	}
	rw.Header().Set("Content-Type", mediaTypes[filepath.Ext(file)])
	rw.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	rw.Header().Set("Content-Security-Policy", "frame-ancestors 'self'") // lets the preview show PDFs
	http.ServeFile(rw, r, filepath.Join(w.mediaDir, file))
	return nil
}
