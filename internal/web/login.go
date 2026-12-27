package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"
)

// The password is part of the hash, so changing it logs every device out.
func (w *Web) sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token + "\x00" + w.Password))
	return hex.EncodeToString(sum[:])
}

func (w *Web) loggedIn(r *http.Request) (bool, error) {
	c, err := r.Cookie("tapal")
	if err != nil {
		return false, nil
	}
	var n int
	err = w.Store.DB.QueryRow(`SELECT count(*) FROM sessions WHERE hash = ? AND expires_at > ?`, w.sessionHash(c.Value), time.Now().UnixMilli()).Scan(&n)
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
	got, want := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(w.Password))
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
	_, err := w.Store.DB.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, now.UnixMilli())
	if err == nil {
		_, err = w.Store.DB.Exec(`INSERT INTO sessions (hash, expires_at) VALUES (?, ?)`, w.sessionHash(token), now.Add(sessionFor).UnixMilli())
	}
	if err != nil {
		w.fail(rw, err)
		return
	}
	http.SetCookie(rw, &http.Cookie{Name: "tapal", Value: token, Path: "/", MaxAge: int(sessionFor.Seconds()), HttpOnly: true, Secure: w.Secure, SameSite: http.SameSiteLaxMode})
	http.Redirect(rw, r, "/", http.StatusSeeOther)
}

func (w *Web) logout(rw http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("tapal"); err == nil {
		if _, err := w.Store.DB.Exec(`DELETE FROM sessions WHERE hash = ?`, w.sessionHash(c.Value)); err != nil {
			w.fail(rw, err)
			return
		}
	}
	http.SetCookie(rw, &http.Cookie{Name: "tapal", Path: "/", MaxAge: -1})
	http.Redirect(rw, r, "/login", http.StatusSeeOther)
}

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
			http.NewResponseController(rw).SetReadDeadline(time.Now().Add(5 * time.Second)) // a stranger cannot keep the line open by never finishing
			http.Error(rw, "Please log in again.", http.StatusUnauthorized)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		if err := f(rw, r); err != nil {
			w.fail(rw, err)
		}
	}
}
