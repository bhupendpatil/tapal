package web

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const connectPath = "/connect/linkedin" // registered in the user's LinkedIn app, so it cannot change

var noKey = userError{"Run \"tapal key\", copy the line it prints into .env, then restart Tapal. Your logins are locked with this key."}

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
	if w.LinkedIn == nil {
		return userError{"Add LINKEDIN_CLIENT_ID and LINKEDIN_CLIENT_SECRET to .env, then restart Tapal. The guide shows how to get them."}
	}
	if w.Vault == nil {
		return noKey
	}
	// LinkedIn sends the user back to this address, and the browser is logged in to Tapal only where it started.
	if base, err := url.Parse(w.Base); err != nil || r.Host != base.Host {
		return userError{"Open Tapal at " + w.Base + " to connect LinkedIn. LinkedIn sends you back there."}
	}
	try := loginTry{state: rand.Text(), session: w.session(r), until: time.Now().Add(10 * time.Minute)}
	w.mu.Lock()
	w.try = try
	w.mu.Unlock()
	return writeJSON(rw, map[string]string{"url": w.LinkedIn.LoginURL(w.Base+connectPath, try.state)})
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
		login, err := w.LinkedIn.Finish(r.Context(), w.Base+connectPath, q.Get("code"))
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

func (w *Web) disconnect(account string) func(http.ResponseWriter, *http.Request) error {
	return func(rw http.ResponseWriter, r *http.Request) error {
		if err := w.Store.ForgetLogin(account); err != nil {
			return err
		}
		return w.reply(rw, 0)
	}
}

// connectPage connects the only Facebook Page there is, or the chosen one, or answers with the ones to choose from.
func (w *Web) connectPage(rw http.ResponseWriter, r *http.Request) error {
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
	pages, err := w.Facebook.Pages(r.Context())
	if err != nil {
		log.Printf("connecting Facebook: %v", err)
		var no post.Rejected
		var later post.RetryLater
		switch err := post.SendError("Facebook", err); {
		case errors.As(err, &no) && no == store.LoginEnded("Facebook"):
			return userError{"Facebook does not accept the token in .env any more. Make a new one, put it in .env and restart Tapal."}
		case errors.As(err, &no):
			return userError{no.Reason}
		case errors.As(err, &later):
			return userError{later.Reason}
		}
		return userError{"Facebook could not be connected. Try again. Tapal's log has the details."}
	}
	type page struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var choice []page
	for _, p := range pages {
		if p.ID == in.Page || in.Page == "" && len(pages) == 1 {
			if err := w.Store.SaveLogin("fb", p, w.Vault); errors.Is(err, store.ErrOtherLogin) {
				return userError{"Another Page is connected. Disconnect it first, so nothing goes out under the wrong name."}
			} else if err != nil {
				return err
			}
			return w.reply(rw, 0)
		}
		choice = append(choice, page{p.ID, p.Name})
	}
	return writeJSON(rw, map[string]any{"pages": choice})
}
