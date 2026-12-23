package web

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/bhupendpatil/tapal/internal/linkedin"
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

// door is one way to log in on LinkedIn: for the profile, or for a Page through the second app.
type door struct {
	account, path, result, keys string // result is how the page is told how it went
	app                         *linkedin.App
}

func (w *Web) profile() door {
	return door{"li", connectPath, "linkedin", "LINKEDIN_CLIENT_ID and LINKEDIN_CLIENT_SECRET", w.LinkedIn}
}

func (w *Web) page() door {
	return door{"lp", connectPath + "-page", "linkedinPage", "LINKEDIN_PAGE_CLIENT_ID and LINKEDIN_PAGE_CLIENT_SECRET", w.LinkedInPage}
}

// connect answers with the address on LinkedIn where the user gives permission.
func (w *Web) connect(to func() door) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		d := to()
		if d.app == nil {
			return userError{"Add " + d.keys + " to .env, then restart Tapal. The guide shows how to get them."}
		}
		if w.Vault == nil {
			return noKey
		}
		// LinkedIn sends the user back to this address, and the browser is logged in to Tapal only where it started.
		if base, err := url.Parse(w.Base); err != nil || r.Host != base.Host {
			return userError{"Open Tapal at " + w.Base + " to connect LinkedIn. LinkedIn sends you back there."}
		}
		try := loginTry{account: d.account, state: rand.Text(), session: w.session(r), until: time.Now().Add(10 * time.Minute)}
		w.mu.Lock()
		w.try = try
		w.mu.Unlock()
		return writeJSON(rw, map[string]string{"url": d.app.LoginURL(w.Base+d.path, try.state)})
	}
}

// connected is where LinkedIn sends the user back to.
func (w *Web) connected(to func() door) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		d, q := to(), r.URL.Query()
		w.mu.Lock()
		try := w.try
		ok := try.state != "" && try.account == d.account && q.Get("state") == try.state && w.session(r) == try.session && time.Now().Before(try.until)
		if ok {
			w.try = loginTry{} // works once
		}
		w.mu.Unlock()
		result := "connected"
		switch why := q.Get("error"); {
		case !ok:
			result = "expired"
		case why == "user_cancelled_login" || why == "user_cancelled_authorize":
			result = "cancelled"
		case why != "":
			log.Printf("connecting LinkedIn: %q %q", why, q.Get("error_description"))
			result = "failed"
		default:
			logins, err := d.app.Finish(r.Context(), w.Base+d.path, q.Get("code"))
			if err == nil {
				result, err = w.keepLogin(d.account, try.session, logins)
			}
			var none post.Rejected
			if errors.Is(err, store.ErrOtherLogin) {
				result = "other"
			} else if errors.As(err, &none) {
				result = "none"
			} else if err != nil {
				log.Printf("connecting LinkedIn: %v", err)
				result = "failed"
			}
		}
		http.Redirect(rw, r, "/?"+d.result+"="+result, http.StatusSeeOther)
		return nil
	}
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

// connectMeta connects the only Facebook Page or Instagram account there is, or the chosen one, or answers with the ones to choose from.
func (w *Web) connectMeta(account string) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		var in struct{ Page string }
		if err := readJSON(rw, r, &in); err != nil {
			return err
		}
		if w.Facebook == nil {
			return userError{"Add FACEBOOK_APP_ID and META_SYSTEM_USER_TOKEN to .env, then restart Tapal. The guide shows how to get them."}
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
