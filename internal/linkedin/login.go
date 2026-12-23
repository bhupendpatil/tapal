// Package linkedin posts to the user's own LinkedIn profile.
package linkedin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// App is the user's own developer app, for their profile. See docs/api/linkedin.md.
type App struct {
	id, secret string
	WWW, API   string // addresses, so tests can use their own
	http       *http.Client
}

func New(id, secret string) *App {
	return &App{id: id, secret: secret, WWW: "https://www.linkedin.com", API: "https://api.linkedin.com", http: post.NewClient()}
}

// LoginURL is where the user gives permission. Always ask for the same scopes: LinkedIn ends earlier logins when they change.
func (l *App) LoginURL(back, state string) string {
	return l.WWW + "/oauth/v2/authorization?" + url.Values{"response_type": {"code"}, "client_id": {l.id},
		"redirect_uri": {back}, "state": {state}, "scope": {"openid profile w_member_social"}}.Encode()
}

// Finish swaps the code LinkedIn sent back for a login, and asks whose it is.
func (l *App) Finish(ctx context.Context, back, code string) (post.Login, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {l.id}, "client_secret": {l.secret}, "redirect_uri": {back}}
	req, err := http.NewRequestWithContext(ctx, "POST", l.WWW+"/oauth/v2/accessToken", strings.NewReader(form.Encode()))
	if err != nil {
		return post.Login{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Token   string `json:"access_token"`
		Seconds int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	if err := l.do(req, &token); err != nil {
		return post.Login{}, err
	}
	if token.Token == "" || token.Seconds <= 0 {
		return post.Login{}, errors.New("LinkedIn sent no login")
	}
	if !strings.Contains(token.Scope, "w_member_social") {
		return post.Login{}, fmt.Errorf("LinkedIn gave no permission to post, only %q", token.Scope)
	}
	until := time.Now().Add(time.Duration(token.Seconds) * time.Second)

	if req, err = http.NewRequestWithContext(ctx, "GET", l.API+"/v2/userinfo", nil); err != nil {
		return post.Login{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	var who struct{ Sub, Name string }
	if err := l.do(req, &who); err != nil {
		return post.Login{}, err
	}
	if who.Sub == "" || who.Name == "" {
		return post.Login{}, errors.New("LinkedIn did not say whose login this is")
	}
	return post.Login{Token: token.Token, Expires: until, ID: "urn:li:person:" + who.Sub, Name: who.Name}, nil
}

// Check asks whose login this is, which works as long as the login does.
func (l *App) Check(ctx context.Context, login post.Login) error {
	req, err := http.NewRequestWithContext(ctx, "GET", l.API+"/v2/userinfo", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+login.Token)
	var who struct{ Sub string }
	err = l.do(req, &who)
	var no answered
	if errors.As(err, &no) && no.status == http.StatusUnauthorized {
		return store.LoginEnded("LinkedIn")
	}
	return err
}

// answered is an answer other than success while logging in or checking a login.
type answered struct {
	status int
	text   string
}

func (e answered) Error() string { return e.text }

// do sends a request and reads the answer into v. Its errors never contain a secret.
func (l *App) do(req *http.Request, v any) error {
	res, err := l.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var why struct {
			Description string `json:"error_description"`
			Message     string `json:"message"`
		}
		json.Unmarshal(body, &why) // without a reason, the status has to do
		return answered{res.StatusCode, fmt.Sprintf("LinkedIn answered %s to %s: %q", res.Status, req.URL.Path, why.Description+why.Message)}
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("reading LinkedIn's answer to %s: %w", req.URL.Path, err)
	}
	return nil
}
