package meta

import (
	"context"
	"crypto/cipher"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

// Instagram is the same app and token, for the Instagram accounts that belong to the Pages.
func (a *App) Instagram() *App {
	b := *a
	b.name = "Instagram"
	return &b
}

var neededInstagram = []string{"pages_show_list", "pages_read_engagement", "instagram_basic", "instagram_content_publish", "instagram_manage_comments"}

// Accounts lists the Instagram accounts that the token may post to.
// shortcut: only those of the first 100 Pages; follow paging.next if someone has more
func (a *App) Accounts(ctx context.Context) ([]post.Login, error) {
	ends, err := a.ends(ctx, neededInstagram)
	if err != nil {
		return nil, err
	}
	var got struct {
		Data []struct {
			Tasks   []string
			Account struct{ ID, Username string } `json:"instagram_business_account"`
		}
	}
	if err := a.call(ctx, a.token, "GET", "/me/accounts", url.Values{"fields": {"tasks,instagram_business_account{id,username}"}, "limit": {"100"}}, &got); err != nil {
		return nil, err
	}
	var all []post.Login
	for _, p := range got.Data {
		if numeric.MatchString(p.Account.ID) && slices.Contains(p.Tasks, "CREATE_CONTENT") {
			all = append(all, post.Login{Token: a.token, Expires: ends, ID: p.Account.ID, Name: "@" + p.Account.Username})
		}
	}
	if len(all) == 0 {
		return nil, post.Rejected{Reason: "This token cannot post to any Instagram account. It has to be a Business or Creator account, connected to a Page that your system user has full control of."}
	}
	return all, nil
}

// InstagramPublisher posts to the user's own Instagram account.
type InstagramPublisher struct{ containers }

func NewInstagram(app *App, store *store.Store, vault cipher.AEAD, links *public.Links) InstagramPublisher {
	p := InstagramPublisher{newContainers(app.Instagram(), store, vault, links)}
	p.publish, p.look, p.why, p.already = "/media_publish", p.status, p.reason, p.find
	return p
}

func (p InstagramPublisher) Prepare(ctx context.Context, j post.Job) error {
	return p.ready(ctx, j, p.build)
}

// build makes the containers of a post, and returns the one to publish.
func (p InstagramPublisher) build(ctx context.Context, login post.Login, j post.Job, share func(string) (string, error)) (string, error) {
	if len(j.Files) == 0 {
		return "", post.Rejected{Reason: "Instagram needs a photo or video."}
	}
	// The post as a whole has the labels. On a file of a carousel they are an error.
	label := func(q url.Values) {
		if j.Options.AI {
			q.Set("is_ai_generated", "true")
		}
		if j.Options.Paid {
			q.Set("is_paid_partnership", "true")
		}
	}
	single := len(j.Files) == 1
	var items []string
	for i, path := range j.Files {
		q := url.Values{}
		switch {
		case j.Options.Kind == "story":
			q.Set("media_type", "STORIES")
		case single:
			q.Set("caption", j.Text)
			label(q)
		default:
			q.Set("is_carousel_item", "true")
		}
		if isVideo(path) {
			reel := single && j.Options.Kind != "story" // Instagram makes every lone video a Reel
			if reel && (j.Options.ReelsOnly || j.Options.Paid) {
				// A direct upload does not take these two, so Instagram fetches the video like a picture.
				address, err := share(path)
				if err != nil {
					return "", err
				}
				q.Set("video_url", address)
				q.Set("share_to_feed", strconv.FormatBool(!j.Options.ReelsOnly))
			} else {
				q.Set("upload_type", "resumable")
			}
			switch {
			case !single:
				q.Set("media_type", "VIDEO")
			case reel:
				q.Set("media_type", "REELS")
				if j.CoverFile != "" {
					address, err := share(j.CoverFile)
					if err != nil {
						return "", err
					}
					q.Set("cover_url", address)
				}
			}
		} else {
			address, err := share(path)
			if err != nil {
				return "", err
			}
			q.Set("image_url", address)
			if alt := j.Alt[j.Media[i]]; alt != "" && j.Options.Kind != "story" {
				q.Set("alt_text", alt)
			}
		}
		id, err := p.make(ctx, login, q, path)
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
	if single {
		return items[0], nil
	}
	q := url.Values{"media_type": {"CAROUSEL"}, "children": {strings.Join(items, ",")}, "caption": {j.Text}}
	label(q)
	return p.make(ctx, login, q, "")
}

// make creates a container, and uploads the video if it is for one.
func (p InstagramPublisher) make(ctx context.Context, login post.Login, q url.Values, path string) (string, error) {
	var got struct{ ID, URI string }
	if err := p.call(ctx, login, "POST", "/"+login.ID+"/media", q, &got); err != nil {
		return "", err
	}
	if !numeric.MatchString(got.ID) {
		return "", errors.New("Instagram gave the file no id")
	}
	if q.Get("upload_type") == "" {
		return got.ID, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	var done struct{ Success bool }
	// These names are sent in small letters, as Meta documents them.
	head := http.Header{"offset": {"0"}, "file_size": {strconv.FormatInt(info.Size(), 10)}}
	if err := p.noticed(login, p.app.upload(ctx, login.Token, got.URI, head, path, &done)); err != nil {
		return "", err
	}
	if !done.Success {
		return "", errors.New("Instagram did not confirm the video")
	}
	return got.ID, nil
}

func (p InstagramPublisher) status(ctx context.Context, login post.Login, id string) (code, why string, err error) {
	var got struct {
		Code   string `json:"status_code"`
		Status string // says why, after an ERROR
	}
	err = p.call(ctx, login, "GET", "/"+id, url.Values{"fields": {"status_code,status"}}, &got)
	return got.Code, got.Status, err
}

var subcode = regexp.MustCompile(`\b2207\d{3}\b`)

func (p InstagramPublisher) reason(why string) error {
	sub, _ := strconv.Atoi(subcode.FindString(why))
	return containerSays("Instagram", sub, "error "+strconv.Itoa(sub))
}

// find looks up a post that is known to be out, for its link and first comment. Finding none, or several, leaves those out.
func (p InstagramPublisher) find(ctx context.Context, login post.Login, j post.Job, _ string) (post.Receipt, error) {
	list, text := "/media", strings.TrimSpace(j.Text)
	if j.Options.Kind == "story" {
		list, text = "/stories", ""
	}
	var got struct {
		Data []struct{ ID, Caption, Permalink, Timestamp string }
	}
	if err := p.call(ctx, login, "GET", "/"+login.ID+list, url.Values{"fields": {"id,caption,permalink,timestamp"}, "limit": {"25"}}, &got); err != nil {
		log.Printf("the Instagram post is out, but could not be looked up: %v", err)
		return post.Receipt{}, nil
	}
	var found []post.Receipt
	for _, m := range got.Data {
		at, err := time.Parse("2006-01-02T15:04:05-0700", m.Timestamp)
		// Two minutes, because clocks differ.
		if err == nil && at.After(j.Attempt.Add(-2*time.Minute)) && (list == "/stories" || strings.TrimSpace(m.Caption) == text) && numeric.MatchString(m.ID) {
			found = append(found, post.Receipt{ID: m.ID, URL: link(m.Permalink)})
		}
	}
	if len(found) != 1 {
		return post.Receipt{}, nil
	}
	return found[0], nil
}
