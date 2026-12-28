package x

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
)

const (
	chunk    = 4 * media.Mb // X takes 8 MB at most
	margin   = time.Hour    // files have to last this long after the post is due
	mostRead = 5            // posts to look at in one check; X gives no fewer
)

// Publisher posts to the user's own account.
type Publisher struct {
	app  *App
	wait func(context.Context, time.Duration) error
	now  func() time.Time
}

func NewPublisher(a *App) Publisher { return Publisher{a, post.Sleep, time.Now} }

// prepared is what Prepare keeps.
type prepared struct {
	Account string `json:"account"` // files belong to one account, so they are useless after connecting another
	Key     string `json:"key"`     // the Idempotency-Key
	Files   []file `json:"files"`
	NoAlt   bool   `json:"noAlt,omitempty"` // X refused the description of a GIF
}

type file struct {
	ID    string    `json:"id"`
	Ends  time.Time `json:"ends"`
	Ready bool      `json:"ready"`
	Alt   bool      `json:"alt"` // its description is done, and paid for

	pause time.Duration // before the first look at whether it is ready
}

func readPrepared(j post.Job) (have prepared, err error) {
	if j.Prepared != "" {
		err = json.Unmarshal([]byte(j.Prepared), &have)
	}
	return have, err
}

// types are the kinds of file that X takes, each with X's name for it and what it is used for.
var types = map[string][2]string{
	".jpg": {"image/jpeg", "tweet_image"}, ".png": {"image/png", "tweet_image"}, ".webp": {"image/webp", "tweet_image"},
	".gif": {"image/gif", "tweet_gif"}, ".mp4": {"video/mp4", "tweet_video"}, ".mov": {"video/quicktime", "tweet_video"},
}

func (p Publisher) Prepare(ctx context.Context, j post.Job) error {
	have, err := readPrepared(j)
	if err != nil {
		return err
	}
	login, _, err := p.app.login(ctx, "")
	if err != nil {
		return err
	}
	if have.Account != login.ID {
		have = prepared{Account: login.ID, Key: rand.Text()}
	}
	needed := p.now()
	if j.Due.After(needed) {
		needed = j.Due
	}
	cost, files, alts := media.XPrice(j.Text), make([]file, len(j.Files)), make([]string, len(j.Files))
	for i, path := range j.Files {
		if i < len(have.Files) && have.Files[i].Ends.After(needed.Add(margin)) {
			files[i] = have.Files[i]
		}
		if files[i].ID == "" {
			cost += media.XFile
		}
		if types[filepath.Ext(path)][1] != "tweet_video" { // X has no descriptions for videos
			alts[i] = strings.TrimSpace(j.Alt[j.Media[i]])
		}
		if alts[i] != "" && !files[i].Alt {
			cost += media.XAltText
		}
	}
	if strings.TrimSpace(j.Comment) != "" {
		cost += media.XPrice(j.Comment)
	}
	have.Files = files
	if err := p.app.store.Afford(cost, needed); err != nil { // the limit of the month in which it is due
		return err
	}
	keep := func() error {
		state, err := json.Marshal(have)
		if err != nil {
			return err
		}
		return j.Keep(string(state))
	}
	for i, path := range j.Files {
		f := &files[i]
		if f.ID == "" {
			if *f, err = p.upload(ctx, login.ID, j, path); err != nil {
				return err
			}
			if err := keep(); err != nil {
				return err
			}
		}
		if !f.Ready {
			if err := p.ready(ctx, login.ID, f); err != nil {
				return err
			}
			if err := keep(); err != nil {
				return err
			}
		}
		if alts[i] == "" || f.Alt {
			continue
		}
		err := p.describe(ctx, login.ID, j, f.ID, alts[i])
		if err != nil && filepath.Ext(path) == ".gif" && unwanted(err) { // X does not say whether a GIF can have one
			have.NoAlt, err = true, nil
		}
		if err != nil {
			return err
		}
		f.Alt = true
		if err := keep(); err != nil {
			return err
		}
	}
	return keep()
}

// unwanted says whether X refused what was sent, and not the login, the credits or the moment.
func unwanted(err error) bool {
	var no answered
	if !errors.As(err, &no) {
		return false
	}
	switch no.status {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return false
	}
	return no.status/100 == 4
}

type uploaded struct {
	Data struct {
		ID         string
		Seconds    int64 `json:"expires_after_secs"`
		Processing *struct {
			State string
			After int64 `json:"check_after_secs"`
			Error any
		} `json:"processing_info"`
	}
}

func (u uploaded) ready() bool {
	return u.Data.Processing == nil || u.Data.Processing.State == "succeeded"
}

func (u uploaded) pause() time.Duration {
	if u.ready() {
		return 0
	}
	return time.Duration(min(max(u.Data.Processing.After, 1), 60)) * time.Second
}

var isJSON = http.Header{"Content-Type": {"application/json"}}

// upload sends one file, a chunk at a time.
// shortcut: a file that is cut off starts again from its first chunk; keep the finished chunks if large videos fail often
func (p Publisher) upload(ctx context.Context, id string, j post.Job, path string) (done file, err error) {
	kind, ok := types[filepath.Ext(path)]
	if !ok {
		return file{}, post.Rejected{Reason: "X does not take " + filepath.Ext(path) + " files."}
	}
	f, err := os.Open(path)
	if err != nil {
		return file{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return file{}, err
	}
	ask, err := json.Marshal(map[string]any{"media_type": kind[0], "media_category": kind[1], "total_bytes": info.Size()})
	if err != nil {
		return file{}, err
	}
	undo, err := p.spend("file", j, media.XFile)
	if err != nil {
		return file{}, err
	}
	defer func() {
		if err != nil {
			settle(err, undo)
		}
	}()
	started := p.now()
	var got uploaded
	if err := p.app.call(ctx, id, "POST", "/2/media/upload/initialize", isJSON, ask, &got); err != nil {
		return file{}, err
	}
	name := got.Data.ID
	if !numeric.MatchString(name) {
		return file{}, errors.New("X gave the file no id")
	}
	for i := int64(0); i*chunk < info.Size(); i++ {
		var body bytes.Buffer
		form := multipart.NewWriter(&body) // writing to memory cannot fail
		form.WriteField("segment_index", strconv.FormatInt(i, 10))
		part, err := form.CreateFormFile("media", "media")
		if err != nil {
			return file{}, err
		}
		if _, err := io.Copy(part, io.NewSectionReader(f, i*chunk, chunk)); err != nil {
			return file{}, err
		}
		form.Close()
		if err := p.app.call(ctx, id, "POST", "/2/media/upload/"+name+"/append", http.Header{"Content-Type": {form.FormDataContentType()}}, body.Bytes(), nil); err != nil {
			return file{}, err
		}
	}
	got = uploaded{}
	if err := p.app.call(ctx, id, "POST", "/2/media/upload/"+name+"/finalize", nil, nil, &got); err != nil {
		return file{}, err
	}
	lasts := 24 * time.Hour
	if got.Data.Seconds > 0 {
		lasts = time.Duration(got.Data.Seconds) * time.Second
	}
	return file{ID: name, Ends: started.Add(lasts), Ready: got.ready(), pause: got.pause()}, nil
}

// ready waits until X has processed a file.
func (p Publisher) ready(ctx context.Context, id string, f *file) error {
	for range 60 {
		if err := p.wait(ctx, f.pause); err != nil {
			return err
		}
		var got uploaded
		if err := p.app.call(ctx, id, "GET", "/2/media/upload?"+url.Values{"command": {"STATUS"}, "media_id": {f.ID}}.Encode(), nil, nil, &got); err != nil {
			return err
		}
		if f.Ready = got.ready(); f.Ready {
			return nil
		}
		if got.Data.Processing.State == "failed" {
			log.Printf("X could not process a file: %v", got.Data.Processing.Error)
			return post.Rejected{Reason: "X could not use a file of this post. Save a video as an MP4 with H.264, then try again."}
		}
		f.pause = got.pause()
	}
	return post.RetryLater{Reason: "X is taking long to process this.", After: 5 * time.Minute}
}

// spend writes down what getting a post ready costs.
func (p Publisher) spend(what string, j post.Job, amount int64) (undo func() error, err error) {
	undo, err = p.app.store.Spend(what, j.Post, amount, p.now())
	if wait := j.Due.Sub(p.now()); wait > 0 && errors.As(err, new(post.Rejected)) { // a new month may start before it is due
		err = post.RetryLater{Reason: "Your limit for X is used up for now. Tapal tries again when this is due.", After: wait}
	}
	return undo, err
}

// describe adds the alt text of a picture.
func (p Publisher) describe(ctx context.Context, id string, j post.Job, name, alt string) error {
	body, err := json.Marshal(map[string]any{"id": name, "metadata": map[string]any{"alt_text": map[string]string{"text": alt}}})
	if err != nil {
		return err
	}
	undo, err := p.spend("alt text", j, media.XAltText)
	if err != nil {
		return err
	}
	if err := p.app.call(ctx, id, "POST", "/2/media/metadata", isJSON, body, nil); err != nil {
		settle(err, undo)
		return err
	}
	return nil
}

// repliers are the choices of who can reply, by the name Tapal gives them.
var repliers = map[string]string{"following": "following", "mentioned": "mentionedUsers", "verified": "verified"}

func (p Publisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	have, err := readPrepared(j)
	if err != nil || have.Key == "" || len(have.Files) != len(j.Media) {
		return post.Receipt{}, post.Rejected{Reason: "The files of this post were not uploaded. Open it and schedule it again."}
	}
	login, _, err := p.app.login(ctx, "")
	if err != nil {
		return post.Receipt{}, err
	}
	if have.Account != login.ID {
		return post.Receipt{}, post.Rejected{Reason: "The files were uploaded for another X account. Open this post and schedule it again."}
	}
	body := map[string]any{}
	if strings.TrimSpace(j.Text) != "" {
		body["text"] = j.Text
	}
	var ids []string
	for _, f := range have.Files {
		// Not RetryLater: that would send the same files again. Only a post that is scheduled again gets new ones.
		if !f.Ready || !f.Ends.After(p.now()) {
			return post.Receipt{}, post.Rejected{Reason: "X keeps files for a day only, so this was not sent. Open it and schedule it again."}
		}
		ids = append(ids, f.ID)
	}
	if len(ids) > 0 {
		body["media"] = map[string]any{"media_ids": ids}
	}
	if j.RemoteID != "" {
		body["reply"] = map[string]string{"in_reply_to_tweet_id": j.RemoteID} // the part of the chain before this one
	}
	if who := repliers[j.Options.Replies]; who != "" && j.Part == 0 {
		body["reply_settings"] = who
	}
	if j.Options.AI {
		body["made_with_ai"] = true
	}
	if j.Options.Paid {
		body["paid_partnership"] = true
	}
	id, err := p.create(ctx, login.ID, "post", j.Post, j.Text, have.Key, body)
	if err != nil {
		return post.Receipt{}, err
	}
	return receipt(id, login, have), nil
}

func receipt(id string, login post.Login, have prepared) post.Receipt {
	out := post.Receipt{ID: id, URL: "https://x.com/" + strings.TrimPrefix(login.Name, "@") + "/status/" + id}
	if have.NoAlt {
		out.Warning = "This is out, but X did not take the description of the GIF."
	}
	return out
}

// create makes a post or a reply public. Any error that is not a Rejected or RetryLater means it may be out.
func (p Publisher) create(ctx context.Context, id, what string, about int64, text, key string, body map[string]any) (string, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return "", unsent(err)
	}
	head := isJSON.Clone()
	if key != "" {
		// In small letters, because Go sends a request with an "Idempotency-Key" again by itself after a lost answer,
		// and X does not promise to honour the key.
		head["idempotency-key"] = []string{key}
	}
	undo, err := p.app.store.Spend(what, about, media.XPrice(text), p.now())
	if err != nil {
		return "", unsent(err)
	}
	var got struct{ Data struct{ ID string } }
	if err := p.app.call(ctx, id, "POST", "/2/tweets", head, data, &got); err != nil {
		settle(err, undo)
		return "", err
	}
	if !numeric.MatchString(got.Data.ID) {
		return "", errors.New("X accepted this, but gave it no id")
	}
	return got.Data.ID, nil
}

// Comment adds the first reply, which is a post of its own.
func (p Publisher) Comment(ctx context.Context, j post.Job) error {
	login, _, err := p.app.login(ctx, "")
	if err != nil {
		return err
	}
	_, err = p.create(ctx, login.ID, "reply", j.Post, j.Comment, "", map[string]any{"text": j.Comment, "reply": map[string]string{"in_reply_to_tweet_id": j.RemoteID}})
	var no post.Rejected
	if errors.As(err, &no) && strings.HasPrefix(no.Reason, notAllowed) {
		return post.Rejected{Reason: "X did not allow this reply. Add it on X yourself."}
	}
	return err
}

type tweet struct {
	ID, Text string
	Refs     []struct{ Type, ID string } `json:"referenced_tweets"`
	Entities struct {
		URLs []struct {
			URL      string
			Expanded string `json:"expanded_url"`
		}
	}
}

// Check looks for the post among the user's newest ones. X does not say how fast a post shows up there,
// so finding nothing is never proof.
func (p Publisher) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, _, err := p.app.login(ctx, "")
	if err != nil {
		return post.Receipt{}, err
	}
	have, err := readPrepared(j)
	if err != nil || have.Account != login.ID || strings.TrimSpace(j.Text) == "" { // without a text there is nothing to know it by
		return post.Receipt{}, post.ErrCannotCheck
	}
	// One charge for each post that X may return, so the ones it does not return can be taken back.
	var undo []func() error
	for range mostRead {
		back, err := p.app.store.Spend("check", j.Post, media.XRead, p.now())
		if err != nil {
			takeBack(undo)
			if errors.As(err, new(post.Rejected)) {
				return post.Receipt{}, post.ErrCannotCheck
			}
			return post.Receipt{}, err
		}
		undo = append(undo, back)
	}
	var got struct{ Data []tweet }
	err = p.app.call(ctx, login.ID, "GET", "/2/users/"+login.ID+"/tweets?"+url.Values{"max_results": {strconv.Itoa(mostRead)},
		"start_time": {j.Attempt.Add(-time.Minute).UTC().Format(time.RFC3339)}, "tweet.fields": {"referenced_tweets,entities"}}.Encode(), nil, nil, &got)
	if err != nil {
		settle(err, undo...)
		return post.Receipt{}, err
	}
	takeBack(undo[min(len(got.Data), mostRead):])
	var found []string
	for _, t := range got.Data {
		parent := ""
		for _, r := range t.Refs {
			if r.Type == "replied_to" {
				parent = r.ID
			}
		}
		if parent == j.RemoteID && plain(t.written()) == plain(j.Text) && numeric.MatchString(t.ID) {
			found = append(found, t.ID)
		}
	}
	if len(found) != 1 {
		return post.Receipt{}, fmt.Errorf("X shows %d posts like this one", len(found))
	}
	return receipt(found[0], login, have), nil
}

// written is the text as the user wrote it: X shortens the links, and adds one for the files.
func (t tweet) written() string {
	text := html.UnescapeString(t.Text)
	for _, u := range t.Entities.URLs {
		if u.URL == "" {
			continue
		}
		if strings.Contains(u.Expanded, "/status/"+t.ID+"/") {
			u.Expanded = ""
		}
		text = strings.ReplaceAll(text, u.URL, u.Expanded)
	}
	return text
}

var scheme = regexp.MustCompile(`(?i)https?://`)

// plain leaves out what X may change: spaces, and the start of a link that was written without one.
func plain(s string) string { return strings.Join(strings.Fields(scheme.ReplaceAllString(s, "")), " ") }
