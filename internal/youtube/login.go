// Package youtube puts videos on the user's own YouTube channel.
package youtube

import (
	"cmp"
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// scope is the only one that also allows comments. It covers everything else that Tapal does.
const scope = "https://www.googleapis.com/auth/youtube.force-ssl"

const (
	account    = "yt" // in the store
	renewEarly = 5 * time.Minute
)

// App is the user's own app at Google. See docs/api/youtube.md.
type App struct {
	id, secret      string
	WWW, Token, API string // addresses, so tests can use their own
	http            *http.Client
	store           *store.Store
	vault           cipher.AEAD

	mu     sync.Mutex
	access map[string]pass // by refresh token
}

// pass is an access token. It lasts an hour, so it is only kept in memory.
type pass struct {
	token string
	ends  time.Time
}

func New(id, secret string, st *store.Store, vault cipher.AEAD) *App {
	return &App{id: id, secret: secret, WWW: "https://accounts.google.com", Token: "https://oauth2.googleapis.com", API: "https://www.googleapis.com",
		http: post.NewClient(), store: st, vault: vault, access: map[string]pass{}}
}

// LoginURL is where the user gives permission. Without "consent", Google gives a lasting login only the first time.
func (a *App) LoginURL(back, state string) string {
	return a.WWW + "/o/oauth2/v2/auth?" + url.Values{"response_type": {"code"}, "client_id": {a.id}, "redirect_uri": {back}, "state": {state},
		"scope": {scope}, "access_type": {"offline"}, "prompt": {"select_account consent"}}.Encode()
}

type granted struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Seconds int64  `json:"expires_in"`
	Ends    int64  `json:"refresh_token_expires_in"` // only if the login itself ends
	Scope   string `json:"scope"`
}

func (a *App) token(ctx context.Context, form url.Values) (granted, error) {
	form.Set("client_id", a.id)
	form.Set("client_secret", a.secret)
	var got granted
	err := a.do(ctx, "POST", a.Token+"/token", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, strings.NewReader(form.Encode()), &got)
	var no answered
	switch {
	case errors.As(err, &no) && (no.kind == "invalid_client" || no.kind == "deleted_client" || no.kind == "unauthorized_client"):
		err = post.Rejected{Reason: "Google did not accept your app. Check YOUTUBE_CLIENT_ID and YOUTUBE_CLIENT_SECRET in .env, then restart Tapal."}
	case err == nil && got.Access == "":
		err = errors.New("Google sent no login")
	}
	return got, err
}

func (a *App) keep(refresh string, got granted) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.access = map[string]pass{refresh: {got.Access, time.Now().Add(time.Duration(got.Seconds) * time.Second)}} // there is one channel, so older ones are of no use
}

// Finish swaps the code that Google sent back for a login, and asks which channel it is for.
// Only a missing permission is a Rejected, because the page says so then. The rest goes to the log.
func (a *App) Finish(ctx context.Context, back, code string) ([]post.Login, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	got, err := a.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {back}})
	if err != nil {
		return nil, errors.New(err.Error())
	}
	if !slices.Contains(strings.Fields(got.Scope), scope) {
		return nil, post.Rejected{Reason: "Google did not give the permission to manage YouTube."}
	}
	if got.Refresh == "" {
		return nil, errors.New("Google gave a login that lasts only an hour")
	}
	a.keep(got.Refresh, got)
	id, name, err := a.channel(ctx, got.Access)
	if err != nil {
		return nil, errors.New(err.Error())
	}
	ends := post.Never
	if got.Ends > 0 {
		ends = time.Now().Add(time.Duration(got.Ends) * time.Second)
	}
	return []post.Login{{Token: got.Refresh, Expires: ends, ID: id, Name: name}}, nil
}

func (a *App) channel(ctx context.Context, access string) (id, name string, err error) {
	var got struct {
		Items []struct {
			ID      string
			Snippet struct{ Title string }
		}
	}
	if err := a.do(ctx, "GET", a.API+"/youtube/v3/channels?part=snippet&mine=true", bearer(access), nil, &got); err != nil {
		return "", "", err
	}
	if len(got.Items) == 0 || got.Items[0].ID == "" {
		return "", "", post.Rejected{Reason: "This Google account has no YouTube channel. Make one on YouTube first."}
	}
	return got.Items[0].ID, cmp.Or(got.Items[0].Snippet.Title, "Your channel"), nil
}

// Check proves that the login works. Asking for it also keeps it alive: Google ends one that is not used for 6 months.
func (a *App) Check(ctx context.Context, login post.Login) error {
	a.forget()
	access, err := a.pass(ctx, login)
	if err != nil {
		return err
	}
	id, _, err := a.channel(ctx, access)
	if err == nil && id != login.ID {
		err = post.Rejected{Reason: "This login is now for another YouTube channel. Disconnect YouTube, then connect it again."}
	}
	return err
}

// Revoke tells Google that the login is over, which its rules ask for when the user disconnects.
func (a *App) Revoke(ctx context.Context, login post.Login) error {
	a.forget()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err := a.do(ctx, "POST", a.Token+"/revoke", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, strings.NewReader(url.Values{"token": {login.Token}}.Encode()), nil)
	var no answered
	if errors.As(err, &no) && no.kind == "invalid_token" { // it is over already
		return nil
	}
	return err
}

func (a *App) forget() {
	a.mu.Lock()
	a.access = map[string]pass{}
	a.mu.Unlock()
}

// pass returns an access token that works for a while. Its errors are always Rejected or RetryLater, because nothing was posted.
func (a *App) pass(ctx context.Context, login post.Login) (string, error) {
	a.mu.Lock()
	have := a.access[login.Token]
	a.mu.Unlock()
	if time.Until(have.ends) > renewEarly {
		return have.token, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	got, err := a.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {login.Token}})
	var no answered
	switch {
	case errors.As(err, &no) && no.kind == "invalid_grant":
		// The end of a login cannot tell two of them apart here, as it is mostly the same: never.
		if now, err := a.store.Login(account, a.vault); err == nil && now.Token != login.Token {
			return "", post.RetryLater{Reason: "You connected YouTube again meanwhile.", After: time.Minute}
		}
		if err := a.store.EndLogin(login); err != nil {
			log.Printf("marking the YouTube login as ended: %v", err)
		}
		return "", store.LoginEnded("YouTube")
	case err != nil:
		return "", unsent(err)
	}
	a.keep(login.Token, got)
	return got.Access, nil
}

func (a *App) login(ctx context.Context) (post.Login, string, error) {
	login, err := a.store.Login(account, a.vault)
	if err != nil {
		return login, "", unsent(err)
	}
	access, err := a.pass(ctx, login)
	return login, access, err
}

func bearer(access string) http.Header { return http.Header{"Authorization": {"Bearer " + access}} }

// unsent is for a problem before YouTube was asked to do anything, so trying again is safe.
func unsent(err error) error {
	if errors.As(err, new(post.Rejected)) || errors.As(err, new(post.RetryLater)) {
		return err
	}
	log.Printf("YouTube: %v", err)
	return post.RetryLater{Reason: "Tapal could not get this ready for YouTube. Nothing was posted yet.", After: 2 * time.Minute}
}

// answered is an answer from Google other than success.
type answered struct {
	status       int
	kind, reason string
}

func (e answered) Error() string {
	return "YouTube answered " + http.StatusText(e.status) + ": " + e.kind + " " + e.reason
}

// Unwrap sorts the answers where nothing was posted from the ones that leave it open.
func (e answered) Unwrap() error {
	switch e.kind {
	case "quotaExceeded", "dailyLimitExceeded":
		if wait := untilReset(time.Now()); wait < time.Hour {
			return post.RetryLater{Reason: "Your app has used up what YouTube allows in a day. Tapal tries again when the next day starts there, at midnight Pacific Time.", After: wait}
		}
		return post.Rejected{Reason: "Your app has used up what YouTube allows in a day. It starts again at midnight Pacific Time. Schedule this for after that."}
	case "rateLimitExceeded", "userRateLimitExceeded", "uploadRateLimitExceeded", "RATE_LIMIT_EXCEEDED":
		return post.RetryLater{Reason: "YouTube takes no more from you right now.", After: 15 * time.Minute}
	case "uploadLimitExceeded":
		return post.Rejected{Reason: "Your channel has reached YouTube's limit for uploads in a day. Try again tomorrow."}
	case "accessNotConfigured", "SERVICE_DISABLED":
		return post.Rejected{Reason: "YouTube Data API v3 is not turned on in your Google Cloud project. Turn it on, wait a few minutes, then try again."}
	case "youtubeSignupRequired":
		return post.Rejected{Reason: "This Google account has no YouTube channel. Make one on YouTube first."}
	case "insufficientPermissions", "ACCESS_TOKEN_SCOPE_INSUFFICIENT":
		return post.Rejected{Reason: "Google did not give Tapal every permission. Connect YouTube again in Accounts, and allow everything it asks for."}
	case "processingFailure":
		return post.RetryLater{Reason: "YouTube had trouble of its own.", After: 2 * time.Minute}
	case "commentsDisabled":
		return post.Rejected{Reason: "Comments are turned off for this video."}
	case "forbiddenPrivacySetting":
		return errPrivate
	}
	switch s := e.status; {
	case s == http.StatusUnauthorized: // the next try gets a new access token
		return post.RetryLater{Reason: "YouTube did not accept the login this time.", After: time.Minute}
	case s == http.StatusTooManyRequests:
		return post.RetryLater{Reason: "YouTube takes no more from you right now.", After: 15 * time.Minute}
	case s >= 400 && s < 500 && s != http.StatusRequestTimeout && s != http.StatusConflict:
		return post.Rejected{Reason: "YouTube refused this: " + e.reason}
	}
	return nil
}

var errPrivate = post.LookFirst{Reason: "The video is on your channel, but YouTube keeps it private. Open it in YouTube Studio to see why, and make it visible there. Then say here that it is there."}

// untilReset is how long it takes until Google counts a new day, with a minute to spare.
func untilReset(now time.Time) time.Duration {
	there, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return 24 * time.Hour
	}
	y, m, d := now.In(there).Date()
	return time.Date(y, m, d+1, 0, 1, 0, 0, there).Sub(now)
}

// refusal reads why Google said no. Its login pages and its API write that in different ways.
func refusal(status int, answer []byte) answered {
	out := answered{status: status, reason: "no reason given"}
	var in struct {
		Error       json.RawMessage
		Description string `json:"error_description"`
	}
	if json.Unmarshal(answer, &in) != nil {
		return out
	}
	if json.Unmarshal(in.Error, &out.kind) == nil {
		out.reason = cmp.Or(in.Description, out.kind)
		return out
	}
	var why struct {
		Message string
		Errors  []struct{ Reason string }
		Details []struct{ Reason string }
	}
	if json.Unmarshal(in.Error, &why) != nil {
		return out
	}
	for _, r := range slices.Concat(why.Errors, why.Details) {
		out.kind = cmp.Or(out.kind, r.Reason)
	}
	if r := []rune(tags.ReplaceAllString(why.Message, "")); len(r) > 300 {
		out.reason = string(r[:300]) + "…"
	} else {
		out.reason = cmp.Or(string(r), out.kind, out.reason)
	}
	return out
}
