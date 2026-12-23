package main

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
)

// LinkedIn is the user's own developer app, for their profile. See docs/api/linkedin.md.
type LinkedIn struct {
	id, secret string
	www, api   string // addresses, so tests can use their own
	http       *http.Client
}

func newLinkedIn(id, secret string) *LinkedIn {
	return &LinkedIn{id: id, secret: secret, www: "https://www.linkedin.com", api: "https://api.linkedin.com",
		// Never follow a redirect: the request holds the secret or the login.
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Login is a user's permission to post, as a platform gave it.
type Login struct {
	Token   string
	Expires time.Time
	ID      string // the platform's id of the person or Page
	Name    string
}

// loginURL is where the user gives permission. Always ask for the same scopes: LinkedIn ends earlier logins when they change.
func (l *LinkedIn) loginURL(back, state string) string {
	return l.www + "/oauth/v2/authorization?" + url.Values{"response_type": {"code"}, "client_id": {l.id},
		"redirect_uri": {back}, "state": {state}, "scope": {"openid profile w_member_social"}}.Encode()
}

// finish swaps the code LinkedIn sent back for a login, and asks whose it is.
func (l *LinkedIn) finish(ctx context.Context, back, code string) (Login, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {l.id}, "client_secret": {l.secret}, "redirect_uri": {back}}
	req, err := http.NewRequestWithContext(ctx, "POST", l.www+"/oauth/v2/accessToken", strings.NewReader(form.Encode()))
	if err != nil {
		return Login{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Token   string `json:"access_token"`
		Seconds int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	if err := l.do(req, &token); err != nil {
		return Login{}, err
	}
	if token.Token == "" || token.Seconds <= 0 {
		return Login{}, errors.New("LinkedIn sent no login")
	}
	if !strings.Contains(token.Scope, "w_member_social") {
		return Login{}, fmt.Errorf("LinkedIn gave no permission to post, only %q", token.Scope)
	}
	until := time.Now().Add(time.Duration(token.Seconds) * time.Second)

	if req, err = http.NewRequestWithContext(ctx, "GET", l.api+"/v2/userinfo", nil); err != nil {
		return Login{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	var who struct{ Sub, Name string }
	if err := l.do(req, &who); err != nil {
		return Login{}, err
	}
	if who.Sub == "" || who.Name == "" {
		return Login{}, errors.New("LinkedIn did not say whose login this is")
	}
	return Login{Token: token.Token, Expires: until, ID: "urn:li:person:" + who.Sub, Name: who.Name}, nil
}

// do sends a request and reads the answer into v. Its errors never contain a secret.
func (l *LinkedIn) do(req *http.Request, v any) error {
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
		return fmt.Errorf("LinkedIn answered %s to %s: %q", res.Status, req.URL.Path, why.Description+why.Message)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("reading LinkedIn's answer to %s: %w", req.URL.Path, err)
	}
	return nil
}
