// Package facebook posts to the user's own Facebook Page, and to the Instagram account connected to it.
package facebook

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Meta ends a version after about two years, and then posting fails until this is raised.
const version = "v27.0"

// App is the user's own Meta app, with the token of a system user in their business. See docs/api/meta.md.
type App struct {
	id, token string
	name      string // Facebook or Instagram, for messages
	API       string // address, so tests can use their own
	http      *http.Client
}

func New(id, token string) *App {
	return &App{id: id, token: token, name: "Facebook", API: "https://graph.facebook.com/" + version, http: post.NewClient()}
}

var needed = []string{"pages_show_list", "pages_read_engagement", "pages_manage_posts", "pages_manage_engagement", "pages_read_user_content"}

// Pages lists the Pages that the token may post to, each with its own login.
// shortcut: only the first 100 Pages; follow paging.next if someone has more
func (a *App) Pages(ctx context.Context) ([]post.Login, error) {
	ends, err := a.ends(ctx, needed)
	if err != nil {
		return nil, err
	}
	var got struct {
		Data []struct {
			ID, Name string
			Token    string `json:"access_token"`
			Tasks    []string
		}
	}
	if err := a.call(ctx, a.token, "GET", "/me/accounts", url.Values{"fields": {"id,name,access_token,tasks"}, "limit": {"100"}}, &got); err != nil {
		return nil, err
	}
	var pages []post.Login
	for _, p := range got.Data {
		if numeric.MatchString(p.ID) && p.Token != "" && slices.Contains(p.Tasks, "CREATE_CONTENT") {
			pages = append(pages, post.Login{Token: p.Token, Expires: ends, ID: p.ID, Name: p.Name})
		}
	}
	if len(pages) == 0 {
		return nil, post.Rejected{Reason: "This token cannot post to any Page. In Meta's Business settings, assign your Page to the system user with full control, then make a new token."}
	}
	return pages, nil
}

// Check asks for the Page itself, which works as long as the login does.
func (a *App) Check(ctx context.Context, login post.Login) error {
	var got struct{ ID string }
	return a.call(ctx, login.Token, "GET", "/"+login.ID, url.Values{"fields": {"id"}}, &got)
}

// ends asks when the token ends and what it may do. Meta does not say whether a system user may ask this
// about itself, so a refusal is not a problem: a token that has ended is noticed when it is used.
func (a *App) ends(ctx context.Context, needed []string) (time.Time, error) {
	var got struct {
		Data struct {
			Expires int64 `json:"expires_at"`
			Scopes  []string
		}
	}
	err := a.call(ctx, a.token, "GET", "/debug_token", url.Values{"input_token": {a.token}}, &got)
	var no refused
	if errors.As(err, &no) && !no.ended() {
		log.Printf("Facebook does not say when the token ends: %v", err)
		return post.Never, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var missing []string
	for _, s := range needed {
		if len(got.Data.Scopes) > 0 && !slices.Contains(got.Data.Scopes, s) {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		return time.Time{}, post.Rejected{Reason: "The token is missing permissions: " + strings.Join(missing, ", ") + ". Make a new one with all of them, put it in .env and restart Tapal."}
	}
	if got.Data.Expires == 0 {
		return post.Never, nil
	}
	return time.Unix(got.Data.Expires, 0), nil
}
