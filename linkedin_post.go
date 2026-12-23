package main

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// LinkedIn retires a version after about a year: this one stops on 2027-11-16, and then posting fails until it is raised.
const linkedInVersion = "202611"

// linkedInPublisher posts to the user's own profile.
type linkedInPublisher struct {
	app   *LinkedIn
	store *Store
	vault cipher.AEAD
	wait  func(context.Context, time.Duration) error
}

// livePublisher sends each post to the platform it is for.
type livePublisher map[string]Publisher

func (p livePublisher) on(j Job) (Publisher, error) {
	if to := p[j.Platform]; to != nil {
		return to, nil
	}
	return nil, Rejected{"Tapal cannot post to " + platforms[j.Platform].name + " yet."}
}

func (p livePublisher) Prepare(ctx context.Context, j Job) error {
	to, err := p.on(j)
	if err != nil {
		return err
	}
	return to.Prepare(ctx, j)
}

func (p livePublisher) Publish(ctx context.Context, j Job) (Receipt, error) {
	to, err := p.on(j)
	if err != nil {
		return Receipt{}, err
	}
	return to.Publish(ctx, j)
}

func (p livePublisher) Check(ctx context.Context, j Job) (Receipt, error) {
	to, err := p.on(j)
	if err != nil {
		return Receipt{}, errCannotCheck
	}
	return to.Check(ctx, j)
}

func (p livePublisher) Comment(ctx context.Context, j Job) error {
	to, err := p.on(j)
	if err != nil {
		return err
	}
	return to.Comment(ctx, j)
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// linkedInFiles is what Prepare keeps: the files that LinkedIn already has.
type linkedInFiles struct {
	Owner string   `json:"owner"` // files belong to one person, so they are useless after connecting another
	Kind  string   `json:"kind"`  // images, videos or documents, as in LinkedIn's addresses
	IDs   []string `json:"ids"`
	Ready bool     `json:"ready"`
}

func (p linkedInPublisher) Prepare(ctx context.Context, j Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	if len(j.Files) == 0 {
		return nil
	}
	var have linkedInFiles
	if j.Prepared != "" {
		if err := json.Unmarshal([]byte(j.Prepared), &have); err != nil {
			return err
		}
	}
	if have.Owner != login.ID {
		have = linkedInFiles{Owner: login.ID, Kind: "images"}
		switch filepath.Ext(j.Files[0]) {
		case ".pdf":
			have.Kind = "documents"
		case ".mp4":
			have.Kind = "videos"
		}
	}
	keep := func() error {
		state, err := json.Marshal(have)
		if err != nil {
			return err
		}
		return j.Keep(string(state))
	}
	for _, path := range j.Files[len(have.IDs):] {
		upload := p.uploadFile
		if have.Kind == "videos" {
			upload = p.uploadVideo
		}
		id, err := upload(ctx, login, have.Kind, path)
		if err != nil {
			return err
		}
		have.IDs = append(have.IDs, id)
		if err := keep(); err != nil {
			return err
		}
	}
	if have.Ready {
		return nil
	}
	if have.Kind == "videos" {
		err = p.videoReady(ctx, login, have.IDs[0])
	} else {
		// LinkedIn does not let a profile's login ask whether pictures are ready.
		var size int64
		for _, path := range j.Files {
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			size += info.Size()
		}
		err = p.wait(ctx, 15*time.Second+time.Duration(size/mb)*time.Second)
	}
	if err != nil {
		return err
	}
	have.Ready = true
	return keep()
}

// uploadFile sends a picture or PDF.
func (p linkedInPublisher) uploadFile(ctx context.Context, login Login, kind, path string) (string, error) {
	var got struct {
		Value struct{ UploadURL, Image, Document string }
	}
	if err := p.start(ctx, login, kind, map[string]any{"owner": login.ID}, &got); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	id := got.Value.Image + got.Value.Document
	if id == "" {
		return "", errors.New("LinkedIn gave the file no id")
	}
	_, err = p.put(ctx, got.Value.UploadURL, f, info.Size(), login.Token)
	return id, err
}

// uploadVideo sends a video in the parts that LinkedIn asks for.
// shortcut: a video that is cut off starts again from its first part; keep the finished parts if large videos fail often
func (p linkedInPublisher) uploadVideo(ctx context.Context, login Login, kind, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	var got struct {
		Value struct {
			Video, UploadToken string
			UploadInstructions []struct {
				UploadURL           string
				FirstByte, LastByte int64
			}
		}
	}
	if err := p.start(ctx, login, kind, map[string]any{"owner": login.ID, "fileSizeBytes": info.Size(), "uploadCaptions": false, "uploadThumbnail": false}, &got); err != nil {
		return "", err
	}
	var parts []string
	next := int64(0)
	for _, u := range got.Value.UploadInstructions {
		if u.FirstByte != next || u.LastByte < u.FirstByte || u.LastByte >= info.Size() {
			return "", errors.New("LinkedIn asked for parts that do not fit this video")
		}
		next = u.LastByte + 1
		// The address itself is the permission here, so the login is not sent.
		h, err := p.put(ctx, u.UploadURL, io.NewSectionReader(f, u.FirstByte, next-u.FirstByte), next-u.FirstByte, "")
		if err != nil {
			return "", err
		}
		tag := strings.Trim(h.Get("ETag"), `"`)
		if tag == "" {
			return "", errors.New("LinkedIn did not confirm a part of the video")
		}
		parts = append(parts, tag)
	}
	if got.Value.Video == "" || next != info.Size() {
		return "", errors.New("LinkedIn did not ask for the whole video")
	}
	_, err = p.call(ctx, login, "POST", "/rest/videos?action=finalizeUpload", map[string]any{"finalizeUploadRequest": map[string]any{
		"video": got.Value.Video, "uploadToken": got.Value.UploadToken, "uploadedPartIds": parts}}, nil)
	return got.Value.Video, err
}

func (p linkedInPublisher) start(ctx context.Context, login Login, kind string, ask map[string]any, got any) error {
	_, err := p.call(ctx, login, "POST", "/rest/"+kind+"?action=initializeUpload", map[string]any{"initializeUploadRequest": ask}, got)
	return err
}

// videoReady waits until LinkedIn has processed the video. Every look counts towards the 150 requests a day.
func (p linkedInPublisher) videoReady(ctx context.Context, login Login, id string) error {
	pause := 5 * time.Second
	for range 15 {
		if err := p.wait(ctx, pause); err != nil {
			return err
		}
		pause = min(2*pause, time.Minute)
		var got struct{ Status, ProcessingFailureReason string }
		_, err := p.call(ctx, login, "GET", "/rest/videos/"+url.QueryEscape(id), nil, &got)
		var no refused
		switch {
		case errors.As(err, &no) && no.status == http.StatusForbidden:
			return p.wait(ctx, time.Minute) // not documented for profiles: without an answer, only waiting is left
		case err != nil:
			return err
		case got.Status == "AVAILABLE":
			return nil
		case got.Status == "PROCESSING_FAILED":
			return Rejected{"LinkedIn could not process this video. " + got.ProcessingFailureReason}
		}
	}
	return errors.New("LinkedIn is still processing the video")
}

func (p linkedInPublisher) Publish(ctx context.Context, j Job) (Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return Receipt{}, err
	}
	post := map[string]any{
		"author": login.ID, "commentary": littleText(j.Text), "visibility": "PUBLIC", "lifecycleState": "PUBLISHED", "isReshareDisabledByAuthor": false,
		"distribution": map[string]any{"feedDistribution": "MAIN_FEED", "targetEntities": []string{}, "thirdPartyDistributionChannels": []string{}},
	}
	if j.Prepared != "" || len(j.Media) > 0 {
		var files linkedInFiles
		if err := json.Unmarshal([]byte(j.Prepared), &files); err != nil || len(files.IDs) == 0 {
			return Receipt{}, Rejected{"The files of this post were not uploaded. Open it and schedule it again."}
		}
		if files.Owner != login.ID {
			return Receipt{}, Rejected{"The files were uploaded for another LinkedIn account. Open this post and schedule it again."}
		}
		post["content"] = linkedInContent(files, j)
	}
	head, err := p.call(ctx, login, "POST", "/rest/posts", post, nil)
	if err != nil {
		return Receipt{}, sendError(err)
	}
	id := head.Get("X-Restli-Id")
	if !postID.MatchString(id) {
		log.Printf("LinkedIn took the post, but named it %q", id)
		return Receipt{}, nil
	}
	return Receipt{ID: id, URL: "https://www.linkedin.com/feed/update/" + id + "/"}, nil
}

var postID = regexp.MustCompile(`^urn:li:(share|ugcPost):[0-9]+$`)

func linkedInContent(files linkedInFiles, j Job) map[string]any {
	type image struct {
		ID  string `json:"id"`
		Alt string `json:"altText,omitempty"`
	}
	switch {
	case files.Kind == "documents":
		return map[string]any{"media": map[string]any{"id": files.IDs[0], "title": j.Options.Title}}
	case files.Kind == "videos":
		return map[string]any{"media": map[string]any{"id": files.IDs[0]}}
	}
	images := make([]image, len(files.IDs))
	for i, id := range files.IDs {
		images[i] = image{id, j.Alt[j.Media[i]]}
	}
	if len(images) == 1 {
		return map[string]any{"media": images[0]}
	}
	return map[string]any{"multiImage": map[string]any{"images": images}}
}

// Check cannot work: reading a member's posts needs a permission that LinkedIn no longer gives out.
func (p linkedInPublisher) Check(context.Context, Job) (Receipt, error) {
	return Receipt{}, errCannotCheck
}

func (p linkedInPublisher) Comment(ctx context.Context, j Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	_, err = p.call(ctx, login, "POST", "/rest/socialActions/"+url.QueryEscape(j.RemoteID)+"/comments",
		map[string]any{"actor": login.ID, "object": j.RemoteID, "message": map[string]string{"text": j.Comment}}, nil)
	var no refused
	if errors.As(err, &no) && no.status == http.StatusForbidden {
		return Rejected{"LinkedIn does not let your app add comments. Add it on LinkedIn yourself."}
	}
	return sendError(err)
}

// refused is an answer from LinkedIn other than success.
type refused struct {
	status int
	reason string
}

func (e refused) Error() string { return fmt.Sprintf("LinkedIn answered %d: %s", e.status, e.reason) }

// Unwrap sorts the answers where nothing was posted from the ones that leave it open.
func (e refused) Unwrap() error {
	switch {
	case e.status == http.StatusUnauthorized:
		return Rejected{errLoginEnded.Reason}
	case e.status == http.StatusUpgradeRequired:
		return Rejected{"This version of Tapal is too old for LinkedIn. Update Tapal."}
	case e.status == http.StatusTooManyRequests:
		return RetryLater{"LinkedIn takes no more from you right now. It allows about 150 requests a day.", 15 * time.Minute}
	case strings.Contains(e.reason, "MEDIA_ASSET_WAITING_UPLOAD"):
		return RetryLater{"LinkedIn is still processing the files.", 2 * time.Minute}
	case e.status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(e.reason), "duplicate"):
		return nil // the post it copies may be this one, after an answer that got lost, so the user looks
	case e.status == http.StatusForbidden:
		return Rejected{"LinkedIn did not allow this. Check that your LinkedIn app still has \"Share on LinkedIn\", then connect again in Settings. (" + e.reason + ")"}
	case e.status >= 400 && e.status < 500 && e.status != http.StatusRequestTimeout && e.status != http.StatusConflict:
		return Rejected{"LinkedIn refused this: " + e.reason}
	}
	return nil
}

// sendError marks the one network fault after which nothing can have been posted: no connection was made at all.
func sendError(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return RetryLater{"Tapal could not reach LinkedIn. Check the internet connection.", 10 * time.Minute}
	}
	return err
}

// call sends one request to LinkedIn's API and reads the answer into got, if there is one to read.
func (p linkedInPublisher) call(ctx context.Context, login Login, method, path string, body, got any) (http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, p.app.api+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+login.Token)
	req.Header.Set("LinkedIn-Version", linkedInVersion)
	req.Header.Set("X-Restli-Protocol-Version", "2.0.0")
	req.Header.Set("Content-Type", "application/json")
	res, err := p.app.http.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 == 2 {
		if got == nil {
			return res.Header, nil // it worked, even if the rest of the answer got lost
		}
		if err == nil {
			err = json.Unmarshal(answer, got)
		}
		return res.Header, err
	}
	if res.StatusCode == http.StatusUnauthorized {
		if err := p.store.EndLogin(login); err != nil {
			log.Printf("marking the LinkedIn login as ended: %v", err)
		}
	}
	return nil, refused{res.StatusCode, reason(answer)}
}

// reason is LinkedIn's own explanation, cut to a readable length.
func reason(answer []byte) string {
	var why struct{ Code, Message string }
	if json.Unmarshal(answer, &why) != nil || why.Code+why.Message == "" {
		return "no reason given"
	}
	text := []rune(strings.TrimSpace(why.Code + " " + why.Message))
	if len(text) > 300 {
		text = append(text[:300], '…')
	}
	return string(text)
}

// put uploads bytes to an address that LinkedIn gave. Any failure is worth another try, as nothing is public yet.
func (p linkedInPublisher) put(ctx context.Context, to string, from io.Reader, size int64, token string) (http.Header, error) {
	u, err := url.Parse(to)
	if err != nil || !p.app.owns(u) {
		return nil, errors.New("LinkedIn gave an upload address that is not its own")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(size/50_000)*time.Second) // a slow line gets time, a dead one does not
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "PUT", to, io.NopCloser(from))
	if err != nil {
		return nil, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := p.app.http.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20)) // so the connection can be used again
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("LinkedIn answered %d to an upload", res.StatusCode)
	}
	return res.Header, nil
}

// owns keeps the login and the user's files from going anywhere but LinkedIn.
func (l *LinkedIn) owns(u *url.URL) bool {
	return u.Scheme == "https" && strings.HasSuffix("."+u.Hostname(), ".linkedin.com") || strings.HasPrefix(u.String(), l.api+"/")
}

// withoutURL drops the address from a network error, because upload addresses are secret and errors are shown.
func withoutURL(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}

var (
	linkOrTag = regexp.MustCompile(`(?i)https?://\S+|[#＃][\p{L}\p{M}\p{N}_]+`)
	escapes   = strings.NewReplacer(`\`, `\\`, `|`, `\|`, `{`, `\{`, `}`, `\}`, `@`, `\@`, `[`, `\[`, `]`, `\]`, `(`, `\(`, `)`, `\)`,
		`<`, `\<`, `>`, `\>`, `#`, `\#`, `*`, `\*`, `_`, `\_`, `~`, `\~`)
)

// littleText writes a post in LinkedIn's own format. A reserved character that is not escaped can cut the post off without an error.
func littleText(s string) string {
	var out strings.Builder
	done := 0
	for _, m := range linkOrTag.FindAllStringIndex(s, -1) {
		found := s[m[0]:m[1]]
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		_, size := utf8.DecodeRuneInString(found)
		word := found[size:]
		out.WriteString(escapes.Replace(s[done:m[0]]))
		done = m[1]
		if strings.HasPrefix(found, "#") || strings.HasPrefix(found, "＃") {
			// "#1" and "C#sharp" are not hashtags.
			if strings.ContainsFunc(word, unicode.IsLetter) && !unicode.IsLetter(before) && !unicode.IsNumber(before) && !strings.ContainsRune("_&/#＃", before) {
				out.WriteString(`{hashtag|\#|` + escapes.Replace(word) + `}`)
				continue
			}
		}
		out.WriteString(escapes.Replace(found))
	}
	out.WriteString(escapes.Replace(s[done:]))
	return out.String()
}
