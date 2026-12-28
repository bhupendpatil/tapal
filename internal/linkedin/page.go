package linkedin

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// The roles that may post. LinkedIn's pages spell the second one in two ways.
var posters = []string{"ADMINISTRATOR", "CONTENT_ADMINISTRATOR", "CONTENT_ADMIN", "DIRECT_SPONSORED_CONTENT_POSTER"}

// pages lists the Pages that the owner of this login may post to.
// shortcut: only the first 100 roles; follow paging if someone has more
func (l *App) pages(ctx context.Context, token string) (ids []string, err error) {
	var got struct {
		Elements []struct{ Role, Organization, OrganizationTarget string } // the field has two names in LinkedIn's own samples
	}
	if err := l.get(ctx, token, "/rest/organizationAcls?q=roleAssignee&state=APPROVED&count=100", &got); err != nil {
		return nil, err
	}
	for _, e := range got.Elements {
		id := e.Organization + e.OrganizationTarget
		if slices.Contains(posters, e.Role) && organization.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

var organization = regexp.MustCompile(`^urn:li:organization:[0-9]+$`)

// pageLogins makes a login for each Page.
func (l *App) pageLogins(ctx context.Context, token string, until time.Time) ([]post.Login, error) {
	ids, err := l.pages(ctx, token)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, post.Rejected{Reason: "This LinkedIn account may not post to any Page."}
	}
	var out []post.Login
	for _, id := range ids {
		number := strings.TrimPrefix(id, "urn:li:organization:")
		var page struct{ LocalizedName string }
		if err := l.get(ctx, token, "/rest/organizations/"+number, &page); err != nil {
			log.Printf("LinkedIn does not say what Page %s is called: %v", number, err) // only administrators may ask
		}
		if page.LocalizedName == "" {
			page.LocalizedName = "Page " + number
		}
		out = append(out, post.Login{Token: token, Expires: until, ID: id, Name: page.LocalizedName})
	}
	return out, nil
}

// find looks for a post among the newest ones of a Page. Finding it proves that it is there, and not
// finding it proves nothing, because LinkedIn does not say how soon a new post is listed.
func (p Publisher) find(ctx context.Context, login post.Login, j post.Job) (post.Receipt, error) {
	var files uploaded
	if j.Prepared != "" {
		if err := json.Unmarshal([]byte(j.Prepared), &files); err != nil {
			return post.Receipt{}, err
		}
	}
	if files.Owner != "" && files.Owner != login.ID || len(files.IDs) == 0 && strings.TrimSpace(j.Text) == "" && j.Options.Poll == nil && j.Options.Link == "" {
		return post.Receipt{}, post.ErrCannotCheck
	}
	var got struct {
		Elements []struct {
			ID, Commentary, LifecycleState string
			CreatedAt                      int64
			Content                        json.RawMessage
		}
	}
	if _, err := p.call(ctx, login, "GET", "/rest/posts?q=author&author="+url.QueryEscape(login.ID)+"&count=25&sortBy=CREATED", nil, &got); err != nil {
		return post.Receipt{}, err
	}
	for _, q := range got.Elements {
		// Two minutes, because clocks differ. Much more could find an older post with the same words.
		if q.LifecycleState != "PUBLISHED" || time.UnixMilli(q.CreatedAt).Before(j.Attempt.Add(-2*time.Minute)) {
			continue
		}
		var has struct {
			Poll    struct{ Question string }
			Article struct{ Source, Title string }
		}
		json.Unmarshal(q.Content, &has) // most posts have neither
		same := words(q.Commentary) == words(littleText(j.Text))
		switch {
		case len(j.Media) == 0 && j.Options.Poll != nil:
			same = same && strings.TrimSpace(has.Poll.Question) == strings.TrimSpace(j.Options.Poll.Question)
		case len(j.Media) == 0 && j.Options.Link != "": // LinkedIn's own samples leave out the picture here
			same = same && has.Article.Title != "" && (has.Article.Source == j.Options.Link || has.Article.Title == strings.TrimSpace(j.Options.Title))
		case len(files.IDs) > 0: // each file was uploaded for this post only
			same = strings.Contains(string(q.Content), `"`+files.IDs[0]+`"`)
		}
		if same {
			return receipt(q.ID), nil
		}
	}
	return post.Receipt{}, errors.New("the post is not on the Page yet")
}

var (
	hashtag = regexp.MustCompile(`\{hashtag\|\\?([#＃])\|([^}]*)\}`)
	escaped = regexp.MustCompile(`\\(.)`)
)

// words turns LinkedIn's own format back into what people read, because it may come back written differently.
func words(little string) string {
	return strings.TrimSpace(escaped.ReplaceAllString(hashtag.ReplaceAllString(little, "$1$2"), "$1"))
}

// get asks one question outside of a post: about a login, or a Page.
func (l *App) get(ctx context.Context, token, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", l.API+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if strings.HasPrefix(path, "/rest/") {
		req.Header.Set("LinkedIn-Version", version)
		req.Header.Set("X-Restli-Protocol-Version", "2.0.0")
	}
	return l.do(req, v)
}
