package meta

import (
	"context"
	"crypto/cipher"
	"encoding/json"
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
	return nameTrouble(p.ready(ctx, j, p.build), j.Options)
}

// nameTrouble explains an answer about the people in a post. Meta documents the numbers, but not for this use.
func nameTrouble(err error, o post.Options) error {
	names := slices.Concat(o.Collaborators, o.People)
	var no refused
	if len(names) == 0 || !errors.As(err, &no) || no.code != 110 && no.code != 210 && no.sub != 2207066 {
		return err
	}
	return post.Rejected{Reason: "Instagram cannot tag or invite someone in this post. Check the names: @" + strings.Join(names, ", @") +
		". Each account has to exist, be public, have no age limit and allow tags. (" + no.reason + ")"}
}

// tags is who is in a picture or video. A picture needs a place for each name, so they are spread over it in rows.
// A Story mentions people without a place, and a video has none.
func tags(people []string, places bool) string {
	across := 1
	if len(people) > 6 {
		across = 3
	} else if len(people) > 1 {
		across = 2
	}
	down := (len(people) + across - 1) / across
	var all []map[string]any
	for i, who := range people {
		tag := map[string]any{"username": who}
		if places {
			tag["x"] = (float64(i%across) + 0.5) / float64(across)
			tag["y"] = (float64(i/across) + 0.5) / float64(down)
		}
		all = append(all, tag)
	}
	list, _ := json.Marshal(all) // plain names and numbers cannot fail
	return string(list)
}

// build makes the containers of a post, and returns the one to publish.
func (p InstagramPublisher) build(ctx context.Context, login post.Login, j post.Job, share func(string) (string, error)) (string, error) {
	if len(j.Files) == 0 {
		return "", post.Rejected{Reason: "Instagram needs a photo or video."}
	}
	// The post as a whole has the labels and collaborators. On a file of a carousel they are an error.
	label := func(q url.Values) {
		if j.Options.AI {
			q.Set("is_ai_generated", "true")
		}
		if j.Options.Paid {
			q.Set("is_paid_partnership", "true")
		}
		if len(j.Options.Collaborators) > 0 {
			names, _ := json.Marshal(j.Options.Collaborators) // names cannot fail
			q.Set("collaborators", string(names))
		}
	}
	single := len(j.Files) == 1
	// In a carousel, people are tagged once: in the first picture, or in the first video if there is none.
	tagged := max(0, slices.IndexFunc(j.Files, func(path string) bool { return !isVideo(path) }))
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
		tag := i == tagged && len(j.Options.People) > 0
		if tag {
			q.Set("user_tags", tags(j.Options.People, !isVideo(path) && j.Options.Kind != "story"))
		}
		if isVideo(path) {
			reel := single && j.Options.Kind != "story" // Instagram makes every lone video a Reel
			if reel && (j.Options.ReelsOnly || j.Options.Paid) || !reel && tag {
				// A direct upload does not take these two, nor tags unless it is a Reel, so Instagram fetches the video like a picture.
				address, err := share(path)
				if err != nil {
					return "", err
				}
				q.Set("video_url", address)
				if reel {
					q.Set("share_to_feed", strconv.FormatBool(!j.Options.ReelsOnly))
				}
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

// Publish also looks whether everyone was invited, because Instagram says nothing about an account that does not allow it.
func (p InstagramPublisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	out, err := p.containers.Publish(ctx, j)
	if err != nil || out.ID == "" || len(j.Options.Collaborators) == 0 {
		return out, err
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return out, nil // the post is out
	}
	var got struct{ Data []struct{ Username string } }
	if err := p.call(ctx, login, "GET", "/"+out.ID+"/collaborators", nil, &got); err != nil {
		log.Printf("the Instagram post is out, but its collaborators could not be looked up: %v", err)
		return out, nil
	}
	var missing []string
	for _, who := range j.Options.Collaborators {
		if !slices.ContainsFunc(got.Data, func(c struct{ Username string }) bool { return strings.EqualFold(c.Username, who) }) {
			missing = append(missing, "@"+who)
		}
	}
	if len(missing) > 0 {
		out.Warning = strings.TrimSpace(out.Warning + " This is out, but Instagram shows no invitation for " + strings.Join(missing, ", ") + ". Look at the post in the Instagram app.")
	}
	return out, nil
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
