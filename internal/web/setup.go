package web

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/bhupendpatil/tapal/internal/linkedin"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// finding is one line of the setup check.
type finding struct {
	Name  string `json:"name"`
	State string `json:"state"` // ok, fix or off
	Say   string `json:"say"`
}

// platform is what the setup check asks about each platform that Tapal can post to.
type platform struct {
	account, name, title, keys string
	check                      func(context.Context, post.Login) error // nil without its keys
	connect                    string
	renew                      func(context.Context, post.Login) (post.Login, error) // nil if the user has to log in again
}

func (w *Web) platforms() []platform {
	fb := platform{account: "fb", name: "Facebook", title: "Facebook Page", keys: "META_APP_ID and META_SYSTEM_USER_TOKEN", connect: "Your keys are there. Go back and choose Connect Facebook."}
	ig := platform{account: "ig", name: "Instagram", title: "Instagram", keys: fb.keys, connect: "Your keys are there. Go back and choose Connect Instagram."}
	if w.Facebook != nil {
		fb.check, ig.check = w.Facebook.Check, w.Facebook.Instagram().Check
	}
	all := []platform{fb, ig}
	for i, d := range []door{w.threads(), w.x(), w.profile(), w.page(), w.youtube()} {
		title := []string{"Threads", "X", "LinkedIn profile", "LinkedIn Page", "YouTube"}[i]
		back, _ := w.back(d)
		p := platform{account: d.account, name: d.name, title: title, keys: d.keys,
			connect: "Your keys are there. Go back to connect it. Its app needs this redirect URL: " + back}
		if back == "" {
			p.connect = needsHTTPS(d).msg
		}
		if d.app != nil {
			p.check = d.app.Check
		}
		if d.account == "th" && w.Threads != nil {
			p.renew = w.Threads.Renew
		}
		all = append(all, p)
	}
	return all
}

// tryLogin asks the platform whether a login still works, and marks it as ended if not.
func (w *Web) tryLogin(ctx context.Context, p platform) (post.Login, error) {
	login, err := w.Store.Login(p.account, w.Vault)
	if err != nil {
		return login, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err = post.SendError(p.name, p.check(ctx, login))
	var no post.Rejected
	if errors.As(err, &no) && no == store.LoginEnded(p.name) {
		return login, errors.Join(err, w.Store.EndLogin(login))
	}
	return login, err
}

func (w *Web) isConnected(account string) (on bool, err error) {
	err = w.Store.DB.QueryRow(`SELECT token IS NOT NULL FROM accounts WHERE id = ?`, account).Scan(&on)
	return on, err
}

// CheckLogins notices a login that ended early before a post needs it. It also keeps the logins alive:
// Meta ends those of an app that makes no requests for 90 days.
func (w *Web) CheckLogins(ctx context.Context) {
	for _, p := range w.platforms() {
		on, err := w.isConnected(p.account)
		if err == nil && (!on || p.check == nil || w.Vault == nil) {
			continue
		}
		if err == nil {
			var login post.Login
			// Once a week is enough: a new login lasts 60 days.
			if login, err = w.tryLogin(ctx, p); err == nil && p.renew != nil && time.Until(login.Expires) < 53*24*time.Hour {
				var newer post.Login
				if newer, err = p.renew(ctx, login); err == nil {
					err = w.Store.RenewLogin(p.account, login, newer, w.Vault)
				}
			}
		}
		if err != nil {
			log.Printf("checking the login of the %s: %v", p.title, err)
		}
	}
}

func (w *Web) checkSetup(rw http.ResponseWriter, r *http.Request) error {
	var found []finding
	hand, err := w.Store.ByHand()
	if err != nil {
		return err
	}
	for _, p := range w.platforms() {
		if p.account == "x" && hand {
			found = append(found, finding{p.title, "ok", "You post there by hand, for free. Tapal opens X with the text filled in."})
			continue
		}
		state, say, err := w.checkPlatform(r.Context(), p)
		if err != nil {
			return err
		}
		found = append(found, finding{p.title, state, say})
	}
	public := finding{"Public address", "off", "Instagram and Threads fetch files from the internet, so they need an address for them. Put it in .env after TAPAL_MEDIA_URL. The guide shows how."}
	if w.Links != nil {
		public.State, public.Say = "ok", "It leads to Tapal's files and to nothing else. To be sure that it is open to everyone, open it on your phone with Wi-Fi and any VPN off: it should say that it works."
		if err := w.Links.Check(r.Context()); err != nil {
			public.State, public.Say = "fix", err.Error()
		}
	}
	found = append(found, public)
	if (w.LinkedIn != nil || w.LinkedInPage != nil) && time.Now().After(linkedin.Ends.AddDate(0, 0, -60)) {
		found = append(found, finding{"Tapal's version", "fix", "LinkedIn stops taking posts from this version of Tapal on " + linkedin.Ends.Format("2 January 2006") + ". Update Tapal."})
	}
	alerts := finding{"Alerts", "off", "Tapal can send a message to your phone when a post fails. Put an address in .env after TAPAL_ALERT_URL. The guide shows how."}
	if w.Alert != nil {
		alerts.State, alerts.Say = "ok", "A test message was sent. Check that it arrived."
		if err := w.Alert(r.Context(), "This is a test from Tapal. Alerts work."); err != nil {
			log.Printf("sending a test alert: %v", err)
			alerts.State, alerts.Say = "fix", "The test message could not be sent. Check TAPAL_ALERT_URL in .env. ("+err.Error()+")"
		}
	}
	st, err := w.state() // a login may have turned out to be over
	if err != nil {
		return err
	}
	return writeJSON(rw, map[string]any{"found": append(found, alerts), "state": st})
}

func (w *Web) checkPlatform(ctx context.Context, p platform) (state, say string, err error) {
	on, err := w.isConnected(p.account)
	switch {
	case err != nil:
		return "", "", err
	case p.check == nil && on:
		return "fix", "It is connected, but " + p.keys + " are missing in .env.", nil
	case p.check == nil:
		return "off", "The guide shows how to get " + p.keys + ".", nil
	case w.Vault == nil:
		return "fix", noKey.msg, nil
	case !on:
		return "fix", p.connect, nil
	}
	login, err := w.tryLogin(ctx, p)
	var no post.Rejected
	var later post.RetryLater
	switch {
	case errors.As(err, &no):
		return "fix", no.Reason, nil
	case errors.As(err, &later):
		return "fix", later.Reason, nil
	case err != nil:
		log.Printf("checking %s: %v", p.name, err)
		return "fix", p.name + " gave no clear answer. Try again later. Tapal's log has the details.", nil
	}
	say = "Connected as " + login.Name + ", and the login works."
	if login.Expires.Before(post.Never) {
		say += " It ends on " + login.Expires.Format("2 January 2006") + "."
	}
	return "ok", say, nil
}
