package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakePub struct {
	mu           sync.Mutex
	sent         []Job
	reply        func(Job) error
	comments     []Job
	commentReply func(Job) error
	prepared     []Job
	prepare      func(context.Context, Job) error
	checked      []Job
	check        func(Job) (Receipt, error)
}

func (f *fakePub) Prepare(ctx context.Context, j Job) error {
	f.mu.Lock()
	f.prepared = append(f.prepared, j)
	f.mu.Unlock()
	if f.prepare != nil {
		return f.prepare(ctx, j)
	}
	return nil
}

func (f *fakePub) Check(_ context.Context, j Job) (Receipt, error) {
	f.mu.Lock()
	f.checked = append(f.checked, j)
	f.mu.Unlock()
	if f.check != nil {
		return f.check(j)
	}
	return Receipt{}, errCannotCheck
}

func (f *fakePub) Publish(_ context.Context, j Job) (Receipt, error) {
	f.mu.Lock()
	f.sent = append(f.sent, j)
	f.mu.Unlock()
	if f.reply != nil {
		if err := f.reply(j); err != nil {
			return Receipt{}, err
		}
	}
	return Receipt{"id-" + j.Account, "https://example.com/" + j.Account}, nil
}

func (f *fakePub) Comment(_ context.Context, j Job) error {
	f.mu.Lock()
	f.comments = append(f.comments, j)
	f.mu.Unlock()
	if f.commentReply != nil {
		return f.commentReply(j)
	}
	return nil
}

type rig struct {
	*testing.T
	path  string
	store *Store
	pub   *fakePub
	s     *Scheduler
	clock time.Time
}

func newRig(t *testing.T) *rig {
	r := &rig{T: t, path: filepath.Join(t.TempDir(), "a folder #1", "..", "tapal test.db"), pub: &fakePub{}, clock: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	r.path = filepath.Clean(r.path)
	r.open()
	for _, a := range []string{"fb", "x"} {
		if _, err := r.store.db.Exec(`INSERT INTO accounts (id, platform, name) VALUES (?, ?, ?)`, a, a, a); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { r.store.Close() })
	return r
}

func (r *rig) must(err error) {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
}

func (r *rig) open() {
	st, err := OpenStore(r.path)
	r.must(err)
	r.store = st
	r.s = &Scheduler{store: st, pub: r.pub, now: func() time.Time { return r.clock }}
}

func (r *rig) add(in time.Duration, asDraft bool, acc ...string) *Post {
	r.Helper()
	p := &Post{Date: r.clock.Add(in), Text: "hello", Acc: acc}
	r.must(r.store.SavePost(p, asDraft))
	return p
}

func (r *rig) tick() {
	r.Helper()
	r.must(r.s.Tick())
	r.s.wg.Wait()
}

func (r *rig) want(id int64, status string, sent int) *Post {
	r.Helper()
	posts, err := r.store.Posts()
	r.must(err)
	for _, p := range posts {
		if p.ID == id {
			if p.Status != status || sent >= 0 && len(r.pub.sent) != sent {
				r.Fatalf("got status %q after %d sends, want %q after %d", p.Status, len(r.pub.sent), status, sent)
			}
			return p
		}
	}
	r.Fatalf("post %d not found", id)
	return nil
}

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

// inDir moves the rig's store into a data folder like the real one.
func dataDir(t *testing.T) (*rig, string) {
	r := newRig(t)
	dir := filepath.Dir(r.path)
	r.must(r.store.Close())
	r.must(os.Rename(r.path, filepath.Join(dir, "tapal.db")))
	r.path = filepath.Join(dir, "tapal.db")
	r.open()
	r.must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	return r, dir
}

func (r *rig) file(dir, name string) int64 {
	r.Helper()
	r.must(os.WriteFile(filepath.Join(dir, "media", name), []byte("data of "+name), 0o600))
	var id int64
	r.must(r.store.db.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1) RETURNING id`, name, name).Scan(&id))
	return id
}

func testPicture(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	for y := range h / 2 { // the top left quarter is red
		for x := range w / 2 {
			m.Set(x, y, color.RGBA{220, 30, 30, 255})
		}
	}
	return m
}

func pngFile(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, testPicture(w, h))
	return b.Bytes()
}

// jpegFile has the note that a phone adds for a photo taken sideways.
func jpegFile(w, h, turn int) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, testPicture(w, h), nil)
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(turn)) + "\x00\x00\x00\x00\x00\x00"
	return []byte("\xff\xd8\xff\xe1\x00" + string(rune(len(exif)+2)) + exif + b.String()[2:])
}

func writeFiles(t *testing.T, all ...[]byte) (paths []string) {
	t.Helper()
	dir := t.TempDir()
	for i, b := range all {
		paths = append(paths, filepath.Join(dir, strconv.Itoa(i)))
		if err := os.WriteFile(paths[i], b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}
