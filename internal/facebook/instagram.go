package facebook

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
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
type InstagramPublisher struct {
	Publisher
	links *public.Links // nil without a public address
	now   func() time.Time
}

func NewInstagram(app *App, store *store.Store, vault cipher.AEAD, links *public.Links) InstagramPublisher {
	return InstagramPublisher{NewPublisher(app.Instagram(), store, vault), links, time.Now}
}

// container is what Prepare keeps: a finished post that is not public yet. Instagram drops it after a day.
type container struct {
	Account string `json:"account"`
	ID      string `json:"id"`
}

func readContainer(j post.Job) (have container, err error) {
	if j.Prepared != "" {
		err = json.Unmarshal([]byte(j.Prepared), &have)
	}
	return have, err
}

// Prepare keeps nothing until the container is finished, because Instagram may still need the public
// links, and those end with Prepare.
func (p InstagramPublisher) Prepare(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	have, err := readContainer(j)
	if err != nil {
		return err
	}
	if have.ID != "" && have.Account == login.ID {
		return nil
	}
	if len(j.Files) == 0 {
		return post.Rejected{Reason: "Instagram needs a photo or video."}
	}
	var hide []func()
	defer func() {
		for _, f := range hide {
			f()
		}
	}()
	share := func(path string) (string, error) {
		if p.links == nil {
			return "", post.Rejected{Reason: "Instagram has to fetch this from a public address, and TAPAL_MEDIA_URL in .env is empty. The guide shows how to set it up."}
		}
		address, remove := p.links.Share(path)
		hide = append(hide, remove)
		return address, nil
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
					return err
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
						return err
					}
					q.Set("cover_url", address)
				}
			}
		} else {
			address, err := share(path)
			if err != nil {
				return err
			}
			q.Set("image_url", address)
			if alt := j.Alt[j.Media[i]]; alt != "" && j.Options.Kind != "story" {
				q.Set("alt_text", alt)
			}
		}
		id, err := p.make(ctx, login, q, path)
		if err != nil {
			return err
		}
		items = append(items, id)
	}
	for _, id := range items {
		if err := p.finished(ctx, login, id); err != nil {
			return err
		}
	}
	id := items[0]
	if !single {
		q := url.Values{"media_type": {"CAROUSEL"}, "children": {strings.Join(items, ",")}, "caption": {j.Text}}
		label(q)
		if id, err = p.make(ctx, login, q, ""); err != nil {
			return err
		}
		if err := p.finished(ctx, login, id); err != nil {
			return err
		}
	}
	state, err := json.Marshal(container{login.ID, id})
	if err != nil {
		return err
	}
	return j.Keep(string(state))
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

type containerStatus struct {
	Code   string `json:"status_code"`
	Status string // says why, after an ERROR
}

func (p InstagramPublisher) look(ctx context.Context, login post.Login, id string) (got containerStatus, err error) {
	err = p.call(ctx, login, "GET", "/"+id, url.Values{"fields": {"status_code,status"}}, &got)
	return got, err
}

var subcode = regexp.MustCompile(`\b2207\d{3}\b`)

// finished waits until Instagram has fetched and processed a file.
func (p InstagramPublisher) finished(ctx context.Context, login post.Login, id string) error {
	pause := 3 * time.Second
	for range 40 { // over half an hour, for a long Reel
		s, err := p.look(ctx, login, id)
		if err != nil {
			return err
		}
		switch s.Code {
		case "FINISHED":
			return nil
		case "ERROR", "EXPIRED":
			log.Printf("Instagram could not use a file: %s %q", s.Code, s.Status)
			sub, _ := strconv.Atoi(subcode.FindString(s.Status))
			if err := instagramSays(sub, "error "+strconv.Itoa(sub)); err != nil {
				return err
			}
			return post.Rejected{Reason: "Instagram could not use this photo or video. Save a video as an MP4 with H.264, then try again."}
		}
		if err := p.wait(ctx, pause); err != nil {
			return err
		}
		pause = min(2*pause, time.Minute)
	}
	return post.RetryLater{Reason: "Instagram is taking long to process this.", After: 5 * time.Minute}
}

// instagramSays sorts the errors that only Instagram has. Nil leaves it open.
func instagramSays(sub int, reason string) error {
	switch sub {
	case 2207051:
		return post.Rejected{Reason: "Instagram took this for spam and refused it. Open Instagram to see whether something is wrong with your account."}
	case 2207050:
		return post.Rejected{Reason: "Instagram has restricted this account. Open Instagram to see why."}
	case 2207042:
		return post.RetryLater{Reason: "Instagram takes no more posts from you today.", After: 3 * time.Hour}
	case 2207027:
		return post.RetryLater{Reason: "Instagram is not finished with the file.", After: 2 * time.Minute}
	case 2207052, 2207003:
		return post.RetryLater{Reason: "Instagram could not fetch your file from TAPAL_MEDIA_URL. Choose Check setup in Settings.", After: 5 * time.Minute}
	case 2207001, 2207032, 2207053:
		return errors.New("Instagram had trouble of its own: " + reason) // when publishing, it may be out all the same
	case 2207004, 2207005, 2207009, 2207010, 2207023, 2207026, 2207028, 2207040, 2207057:
		return post.Rejected{Reason: "Instagram refused this: " + reason}
	}
	return nil
}

func (p InstagramPublisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	have, err := readContainer(j)
	if err != nil || have.ID == "" {
		return post.Receipt{}, post.Rejected{Reason: "The files of this post were not uploaded. Open it and schedule it again."}
	}
	if have.Account != login.ID {
		return post.Receipt{}, post.Rejected{Reason: "The files were uploaded for another account. Open this post and schedule it again."}
	}
	// Meta does not say what happens to a container that is published twice, so Tapal looks first.
	s, err := p.look(ctx, login, have.ID)
	var no post.Rejected
	switch {
	case errors.As(err, &no):
		return post.Receipt{}, err
	case err != nil:
		return post.Receipt{}, post.RetryLater{Reason: "Instagram did not answer. Nothing was posted yet.", After: 2 * time.Minute}
	case s.Code == "PUBLISHED":
		return p.find(ctx, login, j), nil
	case s.Code == "EXPIRED", s.Code == "ERROR":
		return post.Receipt{}, post.Rejected{Reason: "Instagram dropped the files of this post, so it was not sent. Open it and schedule it again."}
	}
	var got struct {
		ID    string
		Issue json.RawMessage `json:"config_issue"`
	}
	if err := p.call(ctx, login, "POST", "/"+login.ID+"/media_publish", url.Values{"creation_id": {have.ID}}, &got); err != nil {
		return post.Receipt{}, post.SendError("Instagram", err)
	}
	if !numeric.MatchString(got.ID) {
		log.Printf("Instagram took the post, but named it %q", got.ID)
		return post.Receipt{}, nil
	}
	out := post.Receipt{ID: got.ID}
	if strings.Contains(string(got.Issue), "CAPTION_NOT_ATTACHED") {
		out.Warning = "This is out, but Instagram left out the text. Add it in the Instagram app."
	}
	var link struct{ Permalink string }
	if err := p.call(ctx, login, "GET", "/"+got.ID, url.Values{"fields": {"permalink"}}, &link); err != nil {
		log.Printf("the Instagram post is out, but its link is missing: %v", err)
	}
	out.URL = instagramLink(link.Permalink)
	return out, nil
}

func instagramLink(s string) string {
	if u, err := url.Parse(s); err != nil || u.Scheme != "https" || !strings.HasSuffix("."+u.Hostname(), ".instagram.com") {
		return ""
	}
	return s
}

// find looks up a post that is known to be out, for its link and first comment. Finding none, or several, leaves those out.
func (p InstagramPublisher) find(ctx context.Context, login post.Login, j post.Job) post.Receipt {
	list, text := "/media", strings.TrimSpace(j.Text)
	if j.Options.Kind == "story" {
		list, text = "/stories", ""
	}
	var got struct {
		Data []struct{ ID, Caption, Permalink, Timestamp string }
	}
	if err := p.call(ctx, login, "GET", "/"+login.ID+list, url.Values{"fields": {"id,caption,permalink,timestamp"}, "limit": {"25"}}, &got); err != nil {
		log.Printf("the Instagram post is out, but could not be looked up: %v", err)
		return post.Receipt{}
	}
	var found []post.Receipt
	for _, m := range got.Data {
		at, err := time.Parse("2006-01-02T15:04:05-0700", m.Timestamp)
		// Two minutes, because clocks differ.
		if err == nil && at.After(j.Attempt.Add(-2*time.Minute)) && (list == "/stories" || strings.TrimSpace(m.Caption) == text) && numeric.MatchString(m.ID) {
			found = append(found, post.Receipt{ID: m.ID, URL: instagramLink(m.Permalink)})
		}
	}
	if len(found) != 1 {
		return post.Receipt{}
	}
	return found[0]
}

// Check knows for certain, because the container says whether it was published.
func (p InstagramPublisher) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	have, err := readContainer(j)
	if err != nil {
		return post.Receipt{}, err
	}
	if have.ID == "" || have.Account != login.ID {
		return post.Receipt{}, post.ErrCannotCheck
	}
	s, err := p.look(ctx, login, have.ID)
	switch {
	case err != nil:
		return post.Receipt{}, err
	case s.Code == "PUBLISHED":
		return p.find(ctx, login, j), nil
	// A few minutes, because Instagram may still be working on it. Then the same container is published
	// again, never a new one.
	case s.Code == "FINISHED" && p.now().Sub(j.Attempt) > 4*time.Minute, s.Code == "EXPIRED", s.Code == "ERROR":
		return post.Receipt{}, post.NotThere{}
	}
	return post.Receipt{}, fmt.Errorf("the post is not out yet: %s", s.Code)
}
