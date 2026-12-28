package meta

import (
	"cmp"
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
	"github.com/bhupendpatil/tapal/internal/store"
)

// Publisher posts to the user's own Page.
type Publisher struct {
	app   *App
	store *store.Store
	vault cipher.AEAD
	wait  func(context.Context, time.Duration) error
}

func NewPublisher(app *App, store *store.Store, vault cipher.AEAD) Publisher {
	return Publisher{app, store, vault, post.Sleep}
}

// uploaded is what Prepare keeps: the files that Facebook already has, none of them public.
type uploaded struct {
	Page   string   `json:"page"`             // files belong to one Page
	Photos []string `json:"photos,omitempty"` // Facebook deletes them after a day
	Video  string   `json:"video,omitempty"`  // of a Reel or Story, which has its id before it is out
	Handle string   `json:"handle,omitempty"` // of any other video, which has no id yet
}

var numeric = regexp.MustCompile(`^[0-9]+(_[0-9]+)?$`)

// noticed marks the login as ended once Facebook no longer accepts it.
func (p Publisher) noticed(login post.Login, err error) error {
	var no refused
	if errors.As(err, &no) && no.ended() {
		if err := p.store.EndLogin(login); err != nil {
			log.Printf("marking the %s login as ended: %v", p.app.name, err)
		}
	}
	return err
}

func (p Publisher) call(ctx context.Context, login post.Login, method, path string, q url.Values, got any) error {
	return p.noticed(login, p.app.call(ctx, login.Token, method, path, q, got))
}

func isVideo(path string) bool {
	return strings.HasSuffix(path, ".mp4") || strings.HasSuffix(path, ".mov")
}

func (p Publisher) Prepare(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	if len(j.Files) == 0 {
		return nil
	}
	var have uploaded
	if j.Prepared != "" {
		if err := json.Unmarshal([]byte(j.Prepared), &have); err != nil {
			return err
		}
	}
	if have.Page != login.ID {
		have = uploaded{Page: login.ID}
	}
	keep := func() error {
		state, err := json.Marshal(have)
		if err != nil {
			return err
		}
		return j.Keep(string(state))
	}
	if isVideo(j.Files[0]) {
		switch {
		case have.Video != "" || have.Handle != "":
			return nil
		case j.Options.Kind != "":
			have.Video, err = p.early(ctx, login, edge(j), j.Files[0])
		default:
			have.Handle, err = p.handle(ctx, j.Files[0])
		}
		if err != nil {
			return p.noticed(login, err)
		}
		return keep()
	}
	for i, path := range j.Files {
		if i < len(have.Photos) {
			continue
		}
		q := map[string]string{"published": "false"}
		if alt := j.Alt[j.Media[i]]; alt != "" {
			q["alt_text_custom"] = alt
		}
		var got struct{ ID string }
		if err := p.app.attach(ctx, login.Token, "/"+login.ID+"/photos", q, "source", path, &got); err != nil {
			return p.noticed(login, err)
		}
		if !numeric.MatchString(got.ID) {
			return errors.New("Facebook gave the picture no id")
		}
		have.Photos = append(have.Photos, got.ID)
		if err := keep(); err != nil {
			return err
		}
	}
	return nil
}

func edge(j post.Job) string {
	if j.Options.Kind == "story" {
		return "/video_stories"
	}
	return "/video_reels"
}

// early uploads a Reel or video Story. It stays hidden until its finish call.
func (p Publisher) early(ctx context.Context, login post.Login, edge, path string) (string, error) {
	var got struct {
		Video string `json:"video_id"`
		URL   string `json:"upload_url"`
	}
	if err := p.app.call(ctx, login.Token, "POST", "/"+login.ID+edge, url.Values{"upload_phase": {"start"}}, &got); err != nil {
		return "", err
	}
	if !numeric.MatchString(got.Video) {
		return "", errors.New("Facebook gave the video no id")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	var done struct{ Success bool }
	// These names are sent in small letters, as Facebook documents them.
	head := http.Header{"offset": {"0"}, "file_size": {strconv.FormatInt(info.Size(), 10)}}
	if err := p.app.upload(ctx, login.Token, got.URL, head, path, &done); err != nil {
		return "", err
	}
	if !done.Success {
		return "", errors.New("Facebook did not confirm the video")
	}
	return got.Video, nil
}

// handle uploads any other video. This needs the app and the system user, not the Page.
func (p Publisher) handle(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	var session struct{ ID string }
	if err := p.app.call(ctx, p.app.token, "POST", "/"+url.PathEscape(p.app.id)+"/uploads", url.Values{
		"file_name": {"video.mp4"}, "file_length": {strconv.FormatInt(info.Size(), 10)}, "file_type": {"video/mp4"}}, &session); err != nil {
		return "", err
	}
	if !strings.HasPrefix(session.ID, "upload:") {
		return "", errors.New("Facebook did not start the upload")
	}
	var got struct{ H string }
	if err := p.app.upload(ctx, p.app.token, p.app.API+"/"+session.ID, http.Header{"file_offset": {"0"}}, path, &got); err != nil {
		return "", err
	}
	if got.H == "" {
		return "", errors.New("Facebook did not confirm the video")
	}
	return got.H, nil
}

func (p Publisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	var have uploaded
	if len(j.Media) > 0 {
		if err := json.Unmarshal([]byte(j.Prepared), &have); err != nil || have.Video == "" && have.Handle == "" && len(have.Photos) != len(j.Media) {
			return post.Receipt{}, post.Rejected{Reason: "The files of this post were not uploaded. Open it and schedule it again."}
		}
		if have.Page != login.ID {
			return post.Receipt{}, post.Rejected{Reason: "The files were uploaded for another Page. Open this post and schedule it again."}
		}
	}
	page, story, label := "/"+login.ID, j.Options.Kind == "story", false
	var got struct {
		ID      string
		Post    json.RawMessage `json:"post_id"` // a number for Stories, though ids are text elsewhere
		Success *bool
	}
	switch {
	case have.Video != "":
		q := url.Values{"upload_phase": {"finish"}, "video_id": {have.Video}}
		if !story {
			q.Set("video_state", "PUBLISHED")
			q.Set("description", j.Text)
		}
		if j.Options.AI {
			q.Set("is_ai_generated", "true") // Facebook has this for Reels and video Stories only
		}
		err = p.call(ctx, login, "POST", page+edge(j), q, &got)
	case have.Handle != "":
		q := map[string]string{"description": j.Text, "fbuploader_video_file_chunk": have.Handle}
		if j.CoverFile != "" {
			err = p.noticed(login, p.app.attach(ctx, login.Token, page+"/videos", q, "thumb", j.CoverFile, &got))
		} else {
			err = p.call(ctx, login, "POST", page+"/videos", url.Values{"description": {j.Text}, "fbuploader_video_file_chunk": {have.Handle}}, &got)
		}
	case story:
		err = p.call(ctx, login, "POST", page+"/photo_stories", url.Values{"photo_id": have.Photos}, &got)
	default:
		q := url.Values{"message": {j.Text}}
		if j.Options.Link != "" && len(have.Photos) == 0 {
			q.Set("link", j.Options.Link)
		}
		for i, id := range have.Photos {
			q.Set(fmt.Sprintf("attached_media[%d]", i), `{"media_fbid":"`+id+`"}`)
		}
		err = p.call(ctx, login, "POST", page+"/feed", q, &got)
		label = j.Options.AI
	}
	if err != nil {
		return post.Receipt{}, post.SendError("Facebook", err)
	}
	if got.Success != nil && !*got.Success {
		return post.Receipt{}, errors.New("Facebook did not confirm the post")
	}
	id := got.ID
	if have.Video != "" {
		id = have.Video
	}
	if story {
		return receipt(j, strings.Trim(string(got.Post), `"`)), nil
	}
	if have.Video != "" || have.Handle != "" {
		if err := p.settle(ctx, login, id); err != nil {
			return post.Receipt{}, err
		}
	}
	out := receipt(j, id)
	if label { // Facebook takes it only on a post that is there already
		var done struct{}
		err := errors.New("the post has no id")
		if out.ID != "" {
			err = p.call(ctx, login, "POST", "/"+id, url.Values{"is_ai_generated": {"true"}}, &done)
		}
		if err != nil {
			log.Printf("the post is out, but without its AI label: %v", err)
			out.Warning = "Facebook did not take the AI label. You can add it to the post on Facebook."
		}
	}
	if have.Video != "" && j.CoverFile != "" {
		// The Reel is out, so a cover that fails must not make it look unsent.
		var done struct{}
		if err := p.noticed(login, p.app.attach(ctx, login.Token, "/"+id+"/thumbnails", map[string]string{"is_preferred": "true"}, "source", j.CoverFile, &done)); err != nil {
			log.Printf("the Reel is out, but without its cover: %v", err)
			out.Warning = "Facebook did not take your cover, so it picked one. You can change it on Facebook."
		}
	}
	return out, nil
}

// receipt links to what is out. Without a proper id there is nothing to link to or comment on.
func receipt(j post.Job, id string) post.Receipt {
	switch {
	case !numeric.MatchString(id):
		log.Printf("Facebook took the post, but named it %q", id)
		return post.Receipt{}
	case j.Options.Kind == "reel":
		return post.Receipt{ID: id, URL: "https://www.facebook.com/reel/" + id}
	}
	return post.Receipt{ID: id, URL: "https://www.facebook.com/" + id}
}

type videoStatus struct {
	Video      string `json:"video_status"`
	Uploading  phase  `json:"uploading_phase"`
	Processing phase  `json:"processing_phase"`
	Publishing struct {
		phase
		Publish string `json:"publish_status"`
	} `json:"publishing_phase"`
}

type phase struct {
	Status string
	Error  struct{ Message string }
}

// broken: Facebook can give a reason while the status still says that it is working on it.
func (s phase) broken() bool { return s.Status == "error" || s.Error.Message != "" }

func (s videoStatus) out() bool {
	return s.Publishing.Status == "published" || s.Publishing.Publish == "published" && s.Publishing.Status != "not_started"
}
func (s videoStatus) failed() bool {
	return slices.Contains([]string{"error", "upload_failed", "expired"}, s.Video) || s.Uploading.broken() || s.Processing.broken() || s.Publishing.broken()
}

func (s videoStatus) refused() post.Rejected {
	why := cmp.Or(s.Processing.Error.Message, s.Publishing.Error.Message, s.Uploading.Error.Message)
	if why == "" {
		why = "Save it as an MP4 with H.264 and try again."
	}
	return post.Rejected{Reason: "Facebook could not use this video. " + why}
}

func (p Publisher) status(ctx context.Context, login post.Login, id string) (videoStatus, error) {
	var got struct{ Status videoStatus }
	err := p.call(ctx, login, "GET", "/"+id, url.Values{"fields": {"status"}}, &got)
	return got.Status, err
}

// settle waits a few minutes for a video that Facebook has accepted, because it can still turn it down.
func (p Publisher) settle(ctx context.Context, login post.Login, id string) error {
	if !numeric.MatchString(id) {
		return nil
	}
	pause := 5 * time.Second
	for range 9 {
		if p.wait(ctx, pause) != nil {
			return nil
		}
		pause = min(2*pause, 45*time.Second)
		s, err := p.status(ctx, login, id)
		switch {
		case err != nil: // it was accepted, so not being able to look changes nothing
			log.Printf("looking at a Facebook video: %v", err)
		case s.failed():
			return s.refused()
		case s.out(), s.Video == "ready":
			return nil
		}
	}
	return nil
}

// Check knows for certain with Reels and video Stories. Anything else had no id, so finding it proves that it is there, and not finding it proves nothing.
func (p Publisher) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	var have uploaded
	if j.Prepared != "" {
		if err := json.Unmarshal([]byte(j.Prepared), &have); err != nil {
			return post.Receipt{}, err
		}
	}
	if have.Page != "" && have.Page != login.ID {
		return post.Receipt{}, post.ErrCannotCheck
	}
	unseen := errors.New("the post is not on the Page yet")
	if have.Video != "" {
		s, err := p.status(ctx, login, have.Video)
		switch {
		case err != nil:
			return post.Receipt{}, err
		case s.out():
			return receipt(j, have.Video), nil
		case !s.failed() && slices.Contains([]string{"ready", "upload_complete"}, s.Video) && slices.Contains([]string{"not_started", "draft"}, s.Publishing.Status):
			return post.Receipt{}, post.NotThere{} // finishing the same video again can never make a second post
		}
		return post.Receipt{}, unseen
	}
	if j.Options.Kind == "story" {
		var got struct {
			Data []struct {
				Post  string `json:"post_id"`
				Media string `json:"media_id"`
			}
		}
		if err := p.call(ctx, login, "GET", "/"+login.ID+"/stories", nil, &got); err != nil {
			return post.Receipt{}, err
		}
		for _, s := range got.Data {
			if slices.Contains(have.Photos, s.Media) {
				return receipt(j, s.Post), nil
			}
		}
		return post.Receipt{}, unseen
	}
	if strings.TrimSpace(j.Text) == "" {
		return post.Receipt{}, post.ErrCannotCheck // nothing to know it by
	}
	list, words := "/feed", "message"
	if have.Handle != "" {
		list, words = "/videos", "description"
	}
	var got struct{ Data []map[string]any }
	look := func() error {
		return p.call(ctx, login, "GET", "/"+login.ID+list, url.Values{"fields": {"id,created_time," + words}, "limit": {"25"}}, &got)
	}
	err = look()
	if have.Handle != "" && errors.As(err, new(refused)) { // Meta's pages disagree on whether videos can be listed
		list, words = "/feed", "message"
		err = look()
	}
	if err != nil {
		return post.Receipt{}, err
	}
	for _, q := range got.Data {
		id, _ := q["id"].(string)
		text, _ := q[words].(string)
		made, _ := q["created_time"].(string)
		at, err := time.Parse("2006-01-02T15:04:05-0700", made)
		// Two minutes, because clocks differ. Much more could find an older post with the same words.
		if err == nil && at.After(j.Attempt.Add(-2*time.Minute)) && strings.TrimSpace(text) == strings.TrimSpace(j.Text) {
			return receipt(j, id), nil
		}
	}
	return post.Receipt{}, unseen
}

func (p Publisher) Comment(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	var got struct{ ID string }
	return post.SendError(p.app.name, p.call(ctx, login, "POST", "/"+j.RemoteID+"/comments", url.Values{"message": {j.Comment}}, &got))
}
