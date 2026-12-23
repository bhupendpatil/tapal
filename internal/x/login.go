// Package x posts to the user's own X account.
package x

import (
	"cmp"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

const (
	account    = "x" // in the store
	renewEarly = 15 * time.Minute
	// X says a refresh token lasts about 6 months. It does not say whether that starts again at each refresh; Tapal assumes it does.
	loginLasts = 180 * 24 * time.Hour
)

// App is the user's own X app. See docs/api/x.md.
type App struct {
	id, secret string
	WWW, API   string // addresses, so tests can use their own
	http       *http.Client
	store      *store.Store
	vault      cipher.AEAD

	mu       sync.Mutex
	verifier string // of the login that was started last

	renewing sync.Mutex // a refresh token works once, so only one refresh may run
}

func New(id, secret string, st *store.Store, vault cipher.AEAD) *App {
	return &App{id: id, secret: secret, WWW: "https://x.com", API: "https://api.x.com", http: post.NewClient(), store: st, vault: vault}
}

var scopes = []string{"tweet.read", "tweet.write", "users.read", "media", "offline.access"}

// LoginURL is where the user gives permission.
func (a *App) LoginURL(back, state string) string {
	verifier := rand.Text() + rand.Text() // X wants 43 characters or more
	a.mu.Lock()
	a.verifier = verifier
	a.mu.Unlock()
	sum := sha256.Sum256([]byte(verifier))
	return a.WWW + "/i/oauth2/authorize?" + url.Values{"response_type": {"code"}, "client_id": {a.id}, "redirect_uri": {back}, "state": {state},
		"scope": {strings.Join(scopes, " ")}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}.Encode()
}

// tokens is what post.Login.Token holds.
type tokens struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Ends    time.Time `json:"ends"` // the access token; the login itself lasts as long as the refresh token
}

func (t tokens) login(id, name string) (post.Login, error) {
	text, err := json.Marshal(t)
	return post.Login{Token: string(text), Expires: time.Now().Add(loginLasts), ID: id, Name: name}, err
}

// token asks for new tokens.
func (a *App) token(ctx context.Context, form url.Values) (got tokens, scope string, err error) {
	req := http.Header{"Content-Type": {"application/x-www-form-urlencoded"},
		"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(a.id+":"+a.secret))}}
	var in struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Seconds int64  `json:"expires_in"`
		Scope   string
	}
	err = a.do(ctx, "POST", "/2/oauth2/token", req, []byte(form.Encode()), &in)
	var no answered
	switch {
	case errors.As(err, &no) && (no.status == http.StatusUnauthorized || no.kind == "invalid_client" || no.kind == "unauthorized_client"):
		err = post.Rejected{Reason: "X did not accept your app. Check X_CLIENT_ID and X_CLIENT_SECRET in .env, then restart Tapal."}
	case err == nil && in.Access == "":
		err = errors.New("X sent no login")
	}
	return tokens{in.Access, in.Refresh, time.Now().Add(time.Duration(in.Seconds) * time.Second)}, in.Scope, err
}

var (
	numeric  = regexp.MustCompile(`^[0-9]+$`)
	username = regexp.MustCompile(`^\w+$`)
)

// Finish swaps the code that X sent back for a login, and asks whose it is.
// Only a missing permission is a Rejected, because the page says so then. The rest goes to the log.
func (a *App) Finish(ctx context.Context, back, code string) ([]post.Login, error) {
	a.mu.Lock()
	verifier := a.verifier
	a.verifier = ""
	a.mu.Unlock()
	if verifier == "" {
		return nil, errors.New("Tapal was restarted during the login: connect X again")
	}
	got, scope, err := a.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {back}, "code_verifier": {verifier}})
	if err != nil {
		return nil, errors.New(err.Error())
	}
	given := strings.Fields(scope)
	for _, s := range scopes {
		if !slices.Contains(given, s) {
			return nil, post.Rejected{Reason: "X did not give the permission " + s + ". Connect again and allow everything."}
		}
	}
	if got.Refresh == "" {
		return nil, post.Rejected{Reason: "X gave a login that lasts only 2 hours. Connect again and allow everything."}
	}
	undo, err := a.store.Spend("login", 0, media.XLogin, time.Now())
	if err != nil {
		return nil, errors.New(err.Error())
	}
	var who struct{ Data struct{ ID, Username string } }
	if err := a.do(ctx, "GET", "/2/users/me", http.Header{"Authorization": {"Bearer " + got.Access}}, nil, &who); err != nil {
		settle(err, undo)
		return nil, errors.New(err.Error())
	}
	if !numeric.MatchString(who.Data.ID) || !username.MatchString(who.Data.Username) {
		return nil, errors.New("X did not say whose login this is")
	}
	login, err := got.login(who.Data.ID, "@"+who.Data.Username)
	return []post.Login{login}, err
}

// Check renews the login if its time is nearly over, which proves that it works. Otherwise there is nothing to ask:
// X renewed it less than 2 hours ago, and charges for most questions.
func (a *App) Check(ctx context.Context, _ post.Login) error {
	_, _, err := a.login(ctx, "")
	return err
}

func (a *App) stored() (post.Login, tokens, error) {
	var t tokens
	login, err := a.store.Login(account, a.vault)
	if err != nil {
		return login, t, unsent(err)
	}
	if json.Unmarshal([]byte(login.Token), &t) != nil || t.Refresh == "" {
		return login, t, store.LoginEnded("X")
	}
	return login, t, nil
}

// login returns the login and an access token that works for a while. X just refused the token refused, if there is one.
// Its errors are always Rejected or RetryLater, because nothing was posted.
func (a *App) login(ctx context.Context, refused string) (post.Login, string, error) {
	a.renewing.Lock()
	defer a.renewing.Unlock()
	old, have, err := a.stored() // in here, because another post may just have renewed it
	if err != nil {
		return old, "", err
	}
	if have.Access != refused && time.Until(have.Ends) >= renewEarly {
		return old, have.Access, nil
	}
	// Never cut off: the old refresh token is used up as soon as X reads this.
	alone, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	got, _, err := a.token(alone, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {have.Refresh}})
	var no answered
	switch {
	case errors.As(err, &no) && no.kind == "invalid_grant":
		a.end(old)
		return old, "", store.LoginEnded("X")
	case errors.As(err, &no) && errors.As(err, new(post.Rejected)):
		return old, "", post.Rejected{Reason: "X did not renew your login. Connect again in Settings, then try again. (" + no.reason + ")"}
	case err != nil:
		return old, "", unsent(err)
	}
	got.Refresh = cmp.Or(got.Refresh, have.Refresh)
	renewed, err := got.login(old.ID, old.Name)
	if err == nil {
		err = a.store.RenewLogin(account, old, renewed, a.vault)
	}
	if err != nil {
		return old, "", unsent(err)
	}
	now, have, err := a.stored() // the user may have disconnected or connected again meanwhile
	return now, have.Access, err
}

func (a *App) end(login post.Login) {
	if err := a.store.EndLogin(login); err != nil {
		log.Printf("marking the X login as ended: %v", err)
	}
}
