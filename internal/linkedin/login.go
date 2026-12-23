// Package linkedin posts to the user's own LinkedIn profile and Page.
package linkedin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// App is one of the user's own developer apps: one for their profile, or a second one, approved by LinkedIn, for their Page. See docs/api/linkedin.md.
type App struct {
	scope      string // what it asks permission for
	needs      string // the one it cannot do without
	page       bool
	id, secret string
	WWW, API   string // addresses, so tests can use their own
	http       *http.Client
}

func New(id, secret string) *App {
	return &App{scope: "openid profile w_member_social", needs: "w_member_social", id: id, secret: secret, WWW: "https://www.linkedin.com", API: "https://api.linkedin.com", http: post.NewClient()}
}

func NewPage(id, secret string) *App {
	l := New(id, secret)
	l.page, l.needs, l.scope = true, "w_organization_social", "w_organization_social w_organization_social_feed r_organization_social rw_organization_admin"
	return l
}

// LoginURL is where the user gives permission. Always ask for the same scopes: LinkedIn ends earlier logins when they change.
func (l *App) LoginURL(back, state string) string {
	return l.WWW + "/oauth/v2/authorization?" + url.Values{"response_type": {"code"}, "client_id": {l.id},
		"redirect_uri": {back}, "state": {state}, "scope": {l.scope}}.Encode()
}

// Finish swaps the code LinkedIn sent back for a login, and asks whose it is. For Pages it gives one for each.
func (l *App) Finish(ctx context.Context, back, code string) ([]post.Login, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {l.id}, "client_secret": {l.secret}, "redirect_uri": {back}}
	req, err := http.NewRequestWithContext(ctx, "POST", l.WWW+"/oauth/v2/accessToken", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Token   string `json:"access_token"`
		Seconds int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	if err := l.do(req, &token); err != nil {
		return nil, err
	}
	if token.Token == "" || token.Seconds <= 0 {
		return nil, errors.New("LinkedIn sent no login")
	}
	if !slices.Contains(strings.FieldsFunc(token.Scope, func(r rune) bool { return r == ' ' || r == ',' }), l.needs) {
		return nil, fmt.Errorf("LinkedIn gave no permission to post, only %q", token.Scope)
	}
	until := time.Now().Add(time.Duration(token.Seconds) * time.Second)

	if l.page {
		return l.pageLogins(ctx, token.Token, until)
	}
	var who struct{ Sub, Name string }
	if err := l.get(ctx, token.Token, "/v2/userinfo", &who); err != nil {
		return nil, err
	}
	if who.Sub == "" || who.Name == "" {
		return nil, errors.New("LinkedIn did not say whose login this is")
	}
	return []post.Login{{Token: token.Token, Expires: until, ID: "urn:li:person:" + who.Sub, Name: who.Name}}, nil
}

// Check asks whether a login still works, and for a Page whether its owner may still post there.
func (l *App) Check(ctx context.Context, login post.Login) error {
	var pages []string
	var err error
	if l.page {
		pages, err = l.pages(ctx, login.Token)
	} else {
		var who struct{ Sub string }
		err = l.get(ctx, login.Token, "/v2/userinfo", &who)
	}
	var no answered
	switch {
	case errors.As(err, &no) && no.status == http.StatusUnauthorized:
		return store.LoginEnded("LinkedIn")
	case err != nil:
		return err
	case l.page && !slices.Contains(pages, login.ID):
		return post.Rejected{Reason: "Your LinkedIn account may not post to " + login.Name + " any more. Ask an admin of the Page."}
	}
	return nil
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
