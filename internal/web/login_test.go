package web

import (
	"net/http"
	"sync"
	"testing"
)

func TestLogin(t *testing.T) {
	c, w := newClient(t)
	for _, p := range [][2]string{{"GET", "/state"}, {"GET", "/log.csv"}, {"POST", "/posts"}, {"DELETE", "/posts/1"}, {"POST", "/posts/1/resolve"}, {"POST", "/media"}, {"GET", "/media/x.jpg"}} {
		c.want(c.do(p[0], p[1], "{}"), 401, "log in")
	}
	if loc := c.login("wrong").Header().Get("Location"); loc != "/login?wrong" || c.cookie != nil {
		t.Fatal(loc, c.cookie)
	}
	c.login("correct horse")
	c.want(c.do("GET", "/state", ""), 200, `"posts":[]`)
	if rec := c.do("GET", "/login", ""); rec.Code != 303 || rec.Header().Get("Location") != "/" {
		t.Fatal("someone who is logged in is asked for the password", rec.Code)
	}
	if !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal(c.cookie)
	}
	w.Password = "a new password"
	c.want(c.do("GET", "/state", ""), 401, "")
	w.Password = "correct horse"
	old := c.cookie
	c.do("POST", "/logout", "")
	c.cookie = old
	c.want(c.do("GET", "/state", ""), 401, "")
}

func TestLoginLimit(t *testing.T) {
	c, _ := newClient(t)
	for range maxLogins {
		c.login("wrong")
	}
	if loc := c.login("correct horse").Header().Get("Location"); loc != "/login?wait" {
		t.Fatal(loc)
	}
}

func TestManyPasswordsAtOnce(t *testing.T) {
	c, w := newClient(t)
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() { w.tryPassword("wrong") })
	}
	wg.Wait()
	if w.wrong != maxLogins {
		t.Error(w.wrong, "were compared")
	}
	c.login("correct horse")
	if c.cookie != nil {
		t.Error("logged in during the wait")
	}
}
