// Package public hands files to platforms that fetch them from an internet address instead of taking them directly.
package public

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Links is a web server of its own, the only part of Tapal that the internet may reach.
// It knows nothing but the files that are being fetched right now, each under a name nobody can guess.
type Links struct {
	base  string
	mu    sync.Mutex
	files map[string]string // path by name; an empty path is a test that answers with its own name
}

// Not every computer knows these.
var videos = map[string]string{".mp4": "video/mp4", ".mov": "video/quicktime"}

// New takes the address under which the internet reaches this server.
func New(base string) (*Links, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("TAPAL_MEDIA_URL in .env has to look like https://tapal.example.ts.net:8443")
	}
	return &Links{base: strings.TrimRight(base, "/"), files: map[string]string{}}, nil
}

// Share makes a file public until remove is called.
func (l *Links) Share(path string) (address string, remove func()) {
	name := rand.Text() + strings.ToLower(filepath.Ext(path))
	l.mu.Lock()
	defer l.mu.Unlock()
	l.files[name] = path
	return l.base + "/" + name, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.files, name)
	}
}

func (l *Links) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	l.mu.Lock()
	path, ok := l.files[name]
	l.mu.Unlock()
	rw.Header().Set("X-Content-Type-Options", "nosniff")
	switch {
	case r.Method != "GET" && r.Method != "HEAD":
		http.Error(rw, "not allowed", http.StatusMethodNotAllowed)
	case name == "":
		fmt.Fprintln(rw, "This address works.") // for the user to try from outside
	case !ok:
		http.NotFound(rw, r)
	case path == "":
		fmt.Fprint(rw, name)
	default:
		if kind := videos[filepath.Ext(name)]; kind != "" {
			rw.Header().Set("Content-Type", kind)
		}
		http.ServeFile(rw, r, path)
	}
}

// Check asks for a test file through the public address, and makes sure that the rest of Tapal is not there.
// It cannot tell whether strangers get through: this computer may know a shorter way.
func (l *Links) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	get := func(address string) (int, string, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
		if err != nil {
			return 0, "", err
		}
		res, err := post.NewClient().Do(req)
		if err != nil {
			return 0, "", post.WithoutURL(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return res.StatusCode, string(body), err
	}
	status, _, err := get(l.base + "/login")
	if err != nil {
		return post.Rejected{Reason: "Tapal could not open its public address. (" + err.Error() + ")"}
	}
	if status == http.StatusOK {
		return post.Rejected{Reason: "Danger: the public address opens the whole of Tapal, not only its files. Turn it off now, and point it at the port in TAPAL_MEDIA_ADDR instead."}
	}
	address, remove := l.Share("")
	defer remove()
	if status, body, err := get(address); err != nil || status != http.StatusOK || !strings.HasSuffix(address, "/"+body) || body == "" {
		return post.Rejected{Reason: "The public address answers, but it does not lead to Tapal's files. Point it at the port in TAPAL_MEDIA_ADDR."}
	}
	return nil
}
