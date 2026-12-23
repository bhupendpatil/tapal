package web

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/bhupendpatil/tapal/internal/store"
)

const connectPath = "/connect/linkedin" // registered in the user's LinkedIn app, so it cannot change

// loginTry is a platform login that was started and has not come back yet.
type loginTry struct {
	state, session string
	until          time.Time
}

func (w *Web) session(r *http.Request) string {
	c, err := r.Cookie("tapal")
	if err != nil {
		return ""
	}
	return w.sessionHash(c.Value)
}

// connect answers with the address on LinkedIn where the user gives permission.
func (w *Web) connect(rw http.ResponseWriter, r *http.Request) error {
	if w.Linkedin == nil {
		return userError{"Add LINKEDIN_CLIENT_ID and LINKEDIN_CLIENT_SECRET to .env, then restart Tapal. The guide shows how to get them."}
	}
	if w.Vault == nil {
		return userError{"Run \"tapal key\", copy the line it prints into .env, then restart Tapal. Your logins are locked with this key."}
	}
	// LinkedIn sends the user back to this address, and the browser is logged in to Tapal only where it started.
	if base, err := url.Parse(w.Base); err != nil || r.Host != base.Host {
		return userError{"Open Tapal at " + w.Base + " to connect LinkedIn. LinkedIn sends you back there."}
	}
	try := loginTry{state: rand.Text(), session: w.session(r), until: time.Now().Add(10 * time.Minute)}
	w.mu.Lock()
	w.try = try
	w.mu.Unlock()
	return writeJSON(rw, map[string]string{"url": w.Linkedin.LoginURL(w.Base+connectPath, try.state)})
}

// connected is where LinkedIn sends the user back to.
func (w *Web) connected(rw http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	w.mu.Lock()
	try := w.try
	ok := try.state != "" && q.Get("state") == try.state && w.session(r) == try.session && time.Now().Before(try.until)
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
		login, err := w.Linkedin.Finish(r.Context(), w.Base+connectPath, q.Get("code"))
		if err == nil {
			err = w.Store.SaveLogin("li", login, w.Vault)
		}
		if errors.Is(err, store.ErrOtherLogin) {
			result = "other"
		} else if err != nil {
			log.Printf("connecting LinkedIn: %v", err)
			result = "failed"
		}
	}
	http.Redirect(rw, r, "/?linkedin="+result, http.StatusSeeOther)
	return nil
}

func (w *Web) disconnect(rw http.ResponseWriter, r *http.Request) error {
	if err := w.Store.ForgetLogin("li"); err != nil {
		return err
	}
	return w.reply(rw, 0)
}
