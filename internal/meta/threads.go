package meta

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

// Threads is the Threads side of the user's own Meta app, which has keys and a login of its own. See docs/api/threads.md.
type Threads struct {
	*App
	secret string
	WWW    string // address, so tests can use their own
	Tokens *App   // where logins are made and renewed
	// Results asks for the permission to see how posts did. The user has to add it to the app first: Threads may
	// refuse the whole login over a permission that the app does not have.
	Results bool
}

func NewThreads(id, secret string) *Threads {
	app := New(id, "")
	app.name, app.API = "Threads", "https://graph.threads.com/v1.0"
	tokens := *app
	tokens.API = "https://graph.threads.com"
	return &Threads{App: app, secret: secret, WWW: "https://threads.com", Tokens: &tokens}
}

var neededThreads = []string{"threads_basic", "threads_content_publish", "threads_manage_replies", "threads_read_replies"}

// LoginURL is where the user gives permission.
func (t *Threads) LoginURL(back, state string) string {
	scope := strings.Join(neededThreads, ",")
	if t.Results {
		scope += "," + seeThreads // not in neededThreads, because posting works without it
	}
	return t.WWW + "/oauth/authorize?" + url.Values{"response_type": {"code"}, "client_id": {t.id}, "redirect_uri": {back},
		"state": {state}, "scope": {scope}}.Encode()
}

type threadsToken struct {
	Token   string `json:"access_token"`
	Seconds int64  `json:"expires_in"`
}

// Finish swaps the code that Threads sent back for a login of about 60 days, and asks whose it is.
func (t *Threads) Finish(ctx context.Context, back, code string) ([]post.Login, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var short, long threadsToken
	if err := t.Tokens.call(ctx, "", "POST", "/oauth/access_token", url.Values{"client_id": {t.id}, "client_secret": {t.secret},
		"grant_type": {"authorization_code"}, "redirect_uri": {back}, "code": {code}}, &short); err != nil {
		return nil, err
	}
	if short.Token == "" {
		return nil, errors.New("Threads sent no login")
	}
	if err := t.Tokens.call(ctx, short.Token, "GET", "/access_token", url.Values{"grant_type": {"th_exchange_token"}, "client_secret": {t.secret}}, &long); err != nil {
		return nil, err
	}
	// The first answer has an id too, but others found that only this one can post.
	var who struct{ ID, Username string }
	if err := t.call(ctx, long.Token, "GET", "/me", url.Values{"fields": {"id,username"}}, &who); err != nil {
		return nil, err
	}
	if !numeric.MatchString(who.ID) || who.Username == "" {
		return nil, errors.New("Threads did not say whose login this is")
	}
	ends, err := t.ends(ctx, long)
	if err != nil {
		return nil, err
	}
	return []post.Login{{Token: long.Token, Expires: ends, ID: who.ID, Name: "@" + who.Username}}, nil
}

// ends says when a login stops working. The permission can end before the token does: renewing the token
// of a private profile does not extend it.
func (t *Threads) ends(ctx context.Context, got threadsToken) (time.Time, error) {
	if got.Token == "" || got.Seconds <= 0 {
		return time.Time{}, errors.New("Threads sent no login")
	}
	until := time.Now().Add(time.Duration(got.Seconds) * time.Second)
	var about struct {
		Data struct {
			Permission int64 `json:"data_access_expires_at"`
			Scopes     []string
		}
	}
	if err := t.call(ctx, "TH|"+t.id+"|"+t.secret, "GET", "/debug_token", url.Values{"input_token": {got.Token}}, &about); err != nil {
		log.Printf("Threads does not say what the login may do: %v", err) // a problem shows when it is used
		return until, nil
	}
	for _, s := range neededThreads {
		if len(about.Data.Scopes) > 0 && !slices.Contains(about.Data.Scopes, s) {
			return time.Time{}, post.Rejected{Reason: "Threads did not give the permission " + s + "."}
		}
	}
	if end := time.Unix(about.Data.Permission, 0); about.Data.Permission > 0 && end.Before(until) {
		until = end
	}
	return until, nil
}

// Renew swaps a login for one that lasts another 60 days. It has to be a day old, and must not have ended.
func (t *Threads) Renew(ctx context.Context, login post.Login) (post.Login, error) {
	var got threadsToken
	if err := t.Tokens.call(ctx, login.Token, "GET", "/refresh_access_token", url.Values{"grant_type": {"th_refresh_token"}}, &got); err != nil {
		return login, err
	}
	ends, err := t.ends(ctx, got)
	if err != nil {
		return login, err
	}
	login.Token, login.Expires = got.Token, ends
	return login, nil
}

// Check asks whose login it is, which works as long as the login does.
func (t *Threads) Check(ctx context.Context, login post.Login) error {
	var who struct{ ID string }
	return t.call(ctx, login.Token, "GET", "/me", url.Values{"fields": {"id"}}, &who)
}

// ThreadsPublisher posts to the user's own Threads profile.
type ThreadsPublisher struct{ containers }

func NewThreadsPublisher(t *Threads, store *store.Store, vault cipher.AEAD, links *public.Links) ThreadsPublisher {
	p := ThreadsPublisher{newContainers(t.App, store, vault, links)}
	p.publish, p.look, p.why = "/threads_publish", p.status, threadsReason
	// Threads promises that publishing a container again only returns the post it has become.
	p.already = func(ctx context.Context, login post.Login, _ post.Job, id string) (post.Receipt, error) {
		return p.send(ctx, login, id)
	}
	return p
}

func (p ThreadsPublisher) status(ctx context.Context, login post.Login, id string) (code, why string, err error) {
	var got struct {
		Status string
		Why    string `json:"error_message"`
	}
	err = p.call(ctx, login, "GET", "/"+id, url.Values{"fields": {"status,error_message"}}, &got)
	return got.Status, got.Why, err
}

func threadsReason(why string) error {
	fix := map[string]string{
		"INVALID_ASPEC_RATIO":          "Its shape is too long or too tall.", // spelt like this by Threads
		"INVALID_ASPECT_RATIO":         "Its shape is too long or too tall.",
		"INVALID_BIT_RATE":             "Its bit rate is too high.",
		"INVALID_DURATION":             "It can be 5 minutes long at most.",
		"INVALID_FRAME_RATE":           "It needs 23 to 60 frames a second.",
		"INVALID_AUDIO_CHANNELS":       "Its sound has to be mono or stereo.",
		"INVALID_AUDIO_CHANNEL_LAYOUT": "Its sound has to be mono or stereo.",
	}[why]
	switch {
	case fix != "":
		return post.Rejected{Reason: "Threads cannot use this file. " + fix}
	case why == "FAILED_DOWNLOADING_VIDEO":
		return containerSays("Threads", 2207052, why)
	case why == "UNKNOWN":
		return post.RetryLater{Reason: "Threads had trouble of its own with this post.", After: 5 * time.Minute}
	}
	return nil
}

// repliers are the choices of who can reply, by the name Tapal gives them. media.Problem allows no others.
var repliers = map[string]string{"following": "accounts_you_follow", "followers": "followers_only", "mentioned": "mentioned_only"}

func (p ThreadsPublisher) Prepare(ctx context.Context, j post.Job) error {
	return p.ready(ctx, j, p.build)
}

func (p ThreadsPublisher) make(ctx context.Context, login post.Login, q url.Values) (string, error) {
	var got struct{ ID string }
	if err := p.call(ctx, login, "POST", "/"+login.ID+"/threads", q, &got); err != nil {
		return "", err
	}
	if !numeric.MatchString(got.ID) {
		return "", errors.New("Threads gave the post no id")
	}
	return got.ID, nil
}

// build makes the containers of a post, and returns the one to publish.
func (p ThreadsPublisher) build(ctx context.Context, login post.Login, j post.Job, share func(string) (string, error)) (string, error) {
	whole := url.Values{"media_type": {"TEXT"}} // the post itself; the files of a carousel come before it
	if j.Text != "" {
		whole.Set("text", j.Text)
	}
	if j.RemoteID != "" {
		whole.Set("reply_to_id", j.RemoteID) // the part of the chain before this one
	}
	if topic := strings.TrimSpace(j.Options.Topic); topic != "" && j.Part == 0 {
		whole.Set("topic_tag", topic)
	}
	if who := repliers[j.Options.Replies]; who != "" && j.Part == 0 {
		whole.Set("reply_control", who)
	}
	if j.Options.AI {
		whole.Set("is_made_with_ai", "true")
	}
	if poll := j.Options.Poll; poll != nil && j.Part == 0 {
		options := map[string]string{}
		for i, c := range poll.Choices {
			options["option_"+string(rune('a'+i))] = strings.TrimSpace(c)
		}
		choices, err := json.Marshal(options)
		if err != nil {
			return "", err
		}
		whole.Set("poll_attachment", string(choices))
	}
	var items []string
	for i, path := range j.Files {
		q := whole
		if len(j.Files) > 1 {
			q = url.Values{"is_carousel_item": {"true"}}
		}
		address, err := share(path)
		if err != nil {
			return "", err
		}
		if isVideo(path) {
			q.Set("media_type", "VIDEO")
			q.Set("video_url", address)
		} else {
			q.Set("media_type", "IMAGE")
			q.Set("image_url", address)
		}
		if alt := j.Alt[j.Media[i]]; alt != "" {
			q.Set("alt_text", alt)
		}
		if len(j.Files) == 1 {
			break
		}
		id, err := p.make(ctx, login, q)
		if err != nil {
			return "", err
		}
		items = append(items, id)
	}
	for _, id := range items {
		if err := p.finished(ctx, login, id); err != nil {
			return "", err
		}
	}
	if len(items) > 0 {
		whole.Set("media_type", "CAROUSEL")
		whole.Set("children", strings.Join(items, ","))
	}
	return p.make(ctx, login, whole)
}

// Comment adds the first reply, which is a post of its own.
func (p ThreadsPublisher) Comment(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	id, err := p.make(ctx, login, url.Values{"media_type": {"TEXT"}, "text": {j.Comment}, "reply_to_id": {j.RemoteID}})
	if err == nil {
		err = p.finished(ctx, login, id)
	}
	if err != nil {
		return p.unsent(err)
	}
	_, err = p.send(ctx, login, id)
	var no post.Rejected
	var later post.RetryLater
	if err == nil || errors.As(err, &no) || errors.As(err, &later) {
		return err
	}
	// No clear answer. The container is not kept anywhere, so this is the time to find out.
	for range 3 {
		if p.wait(ctx, 20*time.Second) != nil {
			break
		}
		if code, _, looked := p.look(ctx, login, id); looked == nil && code == "PUBLISHED" {
			return nil
		}
	}
	return err
}
