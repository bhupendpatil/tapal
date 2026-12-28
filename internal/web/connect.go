package web

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const connectPath = "/connect/linkedin" // registered in the user's LinkedIn apps, so it cannot change

var noKey = userError{"Run \"tapal key\", copy the line it prints into .env, then restart Tapal. Your logins are locked with this key."}

// loginTry is a platform login that was started and has not come back yet.
type loginTry struct {
	account, state, session string
	until                   time.Time
}

func (w *Web) session(r *http.Request) string {
	c, err := r.Cookie("tapal")
	if err != nil {
		return ""
	}
	return w.sessionHash(c.Value)
}

// door is one way to log in on a platform's own page: on LinkedIn for the profile, or for a Page through the second app, or on Threads, X or Google.
type door struct {
	account, name, path string
	result              string // how the page is told how it went
	keys                string
	app                 loginApp // nil without its keys
}

type loginApp interface {
	LoginURL(back, state string) string
	Finish(ctx context.Context, back, code string) ([]post.Login, error)
	Check(context.Context, post.Login) error
}

func (w *Web) profile() door {
	d := door{account: "li", name: "LinkedIn", path: connectPath, result: "linkedin", keys: "LINKEDIN_CLIENT_ID and LINKEDIN_CLIENT_SECRET"}
	if w.LinkedIn != nil {
		d.app = w.LinkedIn
	}
	return d
}

func (w *Web) page() door {
	d := door{account: "lp", name: "LinkedIn", path: connectPath + "-page", result: "linkedinPage", keys: "LINKEDIN_PAGE_CLIENT_ID and LINKEDIN_PAGE_CLIENT_SECRET"}
	if w.LinkedInPage != nil {
		d.app = w.LinkedInPage
	}
	return d
}

func (w *Web) threads() door {
	d := door{account: "th", name: "Threads", path: "/connect/threads", result: "threads", keys: "THREADS_APP_ID and THREADS_APP_SECRET"}
	if w.Threads != nil {
		d.app = w.Threads
	}
	return d
}

func (w *Web) x() door {
	return door{account: "x", name: "X", path: "/connect/x", result: "x", keys: "X_CLIENT_ID and X_CLIENT_SECRET", app: w.X}
}

func (w *Web) youtube() door {
	return door{account: "yt", name: "YouTube", path: "/connect/youtube", result: "youtube", keys: "YOUTUBE_CLIENT_ID and YOUTUBE_CLIENT_SECRET", app: w.YouTube}
}

func needsHTTPS(d door) userError {
	if d.account == "yt" {
		return userError{"Google needs an https:// address. Give Tapal one in TAPAL_BASE_URL. Or leave TAPAL_BASE_URL empty and open Tapal at localhost through an SSH tunnel. The guide shows both."}
	}
	return notForX
}

var notForX = userError{"X needs an https:// address. Give Tapal one in TAPAL_BASE_URL, for example with Tailscale Serve. Or leave TAPAL_BASE_URL empty and open Tapal at 127.0.0.1 through an SSH tunnel. The guide shows both."}

func isLocal(host string) bool {
	u, err := url.Parse("http://" + host)
	return err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// back is the address that the platform sends the user back to. Threads takes only https, and never localhost.
// Without such an address it gets one that leads nowhere, and the user copies it from the browser into Tapal.
// Names under .example belong to nobody, so the code in that address reaches no one.
// X's code lasts 30 seconds, too short for that. But X takes http on 127.0.0.1, though not on localhost. The address is empty if X takes none.
func (w *Web) back(d door) (address string, paste bool) {
	if d.account == "th" && !strings.HasPrefix(w.Base, "https://") {
		return "https://tapal.example" + d.path, true
	}
	if d.account == "x" && !strings.HasPrefix(w.Base, "https://") {
		u, err := url.Parse(w.Base)
		if err != nil || u.Scheme != "http" || !isLocal(u.Host) {
			return "", false
		}
		u.Host = strings.TrimSuffix("127.0.0.1:"+u.Port(), ":")
		return u.String() + d.path, false
	}
	if d.account == "yt" && !strings.HasPrefix(w.Base, "https://") { // Google takes http only on the user's own computer
		if u, err := url.Parse(w.Base); err != nil || !isLocal(u.Host) {
			return "", false
		}
	}
	return w.Base + d.path, false
}

// connect answers with the platform's address where the user gives permission.
func (w *Web) connect(to func() door) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		d := to()
		if d.app == nil {
			return userError{"Add " + d.keys + " to .env, then restart Tapal. The guide shows how to get them."}
		}
		if w.Vault == nil {
			return noKey
		}
		back, paste := w.back(d)
		if back == "" || d.account == "x" && strings.HasPrefix(back, "http://") && !isLocal(r.Host) {
			return needsHTTPS(d)
		}
		// The platform sends the user back to this address, and the browser is logged in to Tapal only where it started.
		if to, err := url.Parse(back); !paste && (err != nil || r.Host != to.Host) {
			return userError{"Open Tapal at " + strings.TrimSuffix(back, d.path) + " to connect " + d.name + ". " + d.name + " sends you back there."}
		}
		if d.account == "x" { // asked now, because X's code is used up by the time it charges
			if err := w.Store.Afford(media.XLogin, time.Now()); errors.As(err, new(post.Rejected)) {
				return userError{"X charges about " + media.Dollars(media.XLogin) + " for connecting, and that is over your monthly limit. Raise the limit under X costs first."}
			} else if err != nil {
				return err
			}
		}
		try := loginTry{account: d.account, state: rand.Text(), session: w.session(r), until: time.Now().Add(10 * time.Minute)}
		w.mu.Lock()
		w.try = try
		w.mu.Unlock()
		return writeJSON(rw, map[string]any{"url": d.app.LoginURL(back, try.state), "paste": paste})
	}
}

// connected is where the platform sends the user back to.
func (w *Web) connected(to func() door) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		d := to()
		http.Redirect(rw, r, "/?"+d.result+"="+w.finish(r, d, r.URL.Query()), http.StatusSeeOther)
		return nil
	}
}

// pasted takes the address that the user copied from the browser. It is read, never opened.
func (w *Web) pasted(to func() door) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		var in struct{ Address string }
		if err := readJSON(rw, r, &in); err != nil {
			return err
		}
		d := to()
		back, _ := w.back(d)
		u, err := url.Parse(strings.TrimSpace(in.Address))
		if err != nil || strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/") != back || u.RawQuery == "" {
			return userError{"That is not the right address. It starts with " + back + "?"}
		}
		result := w.finish(r, d, u.Query())
		st, err := w.state()
		if err != nil {
			return err
		}
		return writeJSON(rw, map[string]any{"result": result, "state": st})
	}
}

// finish ends a login that was started here, and says how it went.
func (w *Web) finish(r *http.Request, d door, q url.Values) string {
	w.mu.Lock()
	try := w.try
	ok := d.app != nil && try.state != "" && try.account == d.account && q.Get("state") == try.state && w.session(r) == try.session && time.Now().Before(try.until)
	if ok {
		w.try = loginTry{} // works once
	}
	w.mu.Unlock()
	switch why := q.Get("error"); {
	case !ok:
		return "expired"
	case why == "user_cancelled_login" || why == "user_cancelled_authorize" || why == "access_denied":
		return "cancelled"
	case why != "":
		log.Printf("connecting %s: %q %q", d.name, why, q.Get("error_description"))
		return "failed"
	}
	back, _ := w.back(d)
	result := "failed"
	logins, err := d.app.Finish(r.Context(), back, q.Get("code"))
	if err == nil {
		result, err = w.keepLogin(d.account, try.session, logins)
	}
	var none post.Rejected
	switch {
	case errors.Is(err, store.ErrOtherLogin):
		return "other"
	case err != nil:
		log.Printf("connecting %s: %v", d.name, err)
		if errors.As(err, &none) && d.account != "li" {
			return "none"
		}
		return "failed"
	}
	return result
}

// keepLogin saves the only login there is, or the one that is connected already. Otherwise the user chooses.
func (w *Web) keepLogin(account, session string, logins []post.Login) (string, error) {
	var have string
	if err := w.Store.DB.QueryRow(`SELECT remote_id FROM accounts WHERE id = ?`, account).Scan(&have); err != nil {
		return "", err
	}
	for _, l := range logins {
		if len(logins) == 1 || l.ID == have {
			return "connected", w.Store.SaveLogin(account, l, w.Vault)
		}
	}
	w.mu.Lock()
	w.choice = pageChoice{session, logins, time.Now().Add(10 * time.Minute)}
	w.mu.Unlock()
	return "choose", nil
}

// pageChoice holds the Pages of someone who just logged in, until they choose one.
type pageChoice struct {
	session string
	logins  []post.Login
	until   time.Time
}

type pageName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var otherPage = userError{"Another Page is connected. Disconnect it first, so nothing goes out under the wrong name."}

// choosePage answers with the LinkedIn Pages to choose from, or connects the chosen one.
func (w *Web) choosePage(rw http.ResponseWriter, r *http.Request) error {
	var in struct{ Page string }
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	w.mu.Lock()
	c := w.choice
	w.mu.Unlock()
	if len(c.logins) == 0 || c.session != w.session(r) || !time.Now().Before(c.until) {
		return userError{"That took too long. Connect your LinkedIn Page again."}
	}
	var names []pageName
	for _, l := range c.logins {
		if l.ID == in.Page {
			if err := w.Store.SaveLogin("lp", l, w.Vault); errors.Is(err, store.ErrOtherLogin) {
				return otherPage
			} else if err != nil {
				return err
			}
			w.mu.Lock()
			w.choice = pageChoice{}
			w.mu.Unlock()
			return w.reply(rw, 0)
		}
		names = append(names, pageName{l.ID, l.Name})
	}
	return writeJSON(rw, map[string]any{"pages": names})
}

func (w *Web) disconnect(account string) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		if err := w.Store.ForgetLogin(account); err != nil {
			return err
		}
		return w.reply(rw, 0)
	}
}

// disconnectYouTube also ends the login at Google, as Google's rules ask. If that does not work, Tapal has forgotten it all the same.
func (w *Web) disconnectYouTube(rw http.ResponseWriter, r *http.Request) error {
	ends, ok := w.YouTube.(interface {
		Revoke(context.Context, post.Login) error
	})
	var login post.Login
	if ok = ok && w.Vault != nil; ok {
		var err error
		login, err = w.Store.Login("yt", w.Vault)
		ok = err == nil
	}
	if err := w.Store.ForgetLogin("yt"); err != nil {
		return err
	}
	if ok {
		if err := ends.Revoke(context.WithoutCancel(r.Context()), login); err != nil {
			log.Printf("ending the login at Google: %v", err)
			return userError{"Tapal has forgotten your channel, but Google did not confirm it. Remove your app at myaccount.google.com/connections too."}
		}
	}
	return w.reply(rw, 0)
}

// connectMeta connects the only Facebook Page or Instagram account there is, or the chosen one, or answers with the ones to choose from.
func (w *Web) connectMeta(account string) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		var in struct{ Page string }
		if err := readJSON(rw, r, &in); err != nil {
			return err
		}
		if w.Facebook == nil {
			return userError{"Add META_APP_ID and META_SYSTEM_USER_TOKEN to .env, then restart Tapal. The guide shows how to get them."}
		}
		if w.Vault == nil {
			return noKey
		}
		name, list, other := "Facebook", w.Facebook.Pages, otherPage
		if account == "ig" {
			name, list, other = "Instagram", w.Facebook.Instagram().Accounts, userError{"Another account is connected. Disconnect it first, so nothing goes out under the wrong name."}
		}
		logins, err := list(r.Context())
		if err != nil {
			log.Printf("connecting %s: %v", name, err)
			var no post.Rejected
			var later post.RetryLater
			switch err := post.SendError(name, err); {
			case errors.As(err, &no) && no == store.LoginEnded(name):
				return userError{name + " does not accept the token in .env any more. Make a new one, put it in .env and restart Tapal."}
			case errors.As(err, &no):
				return userError{no.Reason}
			case errors.As(err, &later):
				return userError{later.Reason}
			}
			return userError{name + " could not be connected. Try again. Tapal's log has the details."}
		}
		var choice []pageName
		for _, l := range logins {
			if l.ID == in.Page || in.Page == "" && len(logins) == 1 {
				if err := w.Store.SaveLogin(account, l, w.Vault); errors.Is(err, store.ErrOtherLogin) {
					return other
				} else if err != nil {
					return err
				}
				return w.reply(rw, 0)
			}
			choice = append(choice, pageName{l.ID, l.Name})
		}
		return writeJSON(rw, map[string]any{"pages": choice})
	}
}
