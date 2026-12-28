package youtube

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

var (
	tags    = regexp.MustCompile(`<[^>]*>`) // YouTube puts links into its reasons
	videoID = regexp.MustCompile(`^[\w-]+$`)
)

// Publisher uploads a video as private ahead of time. Publishing it only changes who can see it, so that is quick,
// can be repeated, and YouTube always tells afterwards whether it worked.
// shortcut: a post that is changed or deleted in its last hour leaves its first private upload on the channel, delete it (videos.delete) if people mind
type Publisher struct {
	app  *App
	wait func(context.Context, time.Duration) error
}

func NewPublisher(app *App) Publisher { return Publisher{app, post.Sleep} }

// upload is what Prepare keeps.
type upload struct {
	Channel string `json:"channel"`
	Session string `json:"session,omitempty"` // where the file goes, until it is there
	ID      string `json:"id,omitempty"`
	Cover   string `json:"cover,omitempty"` // why YouTube did not take it
	Ready   bool   `json:"ready"`
}

// status has what YouTube resets if it is left out. It keeps the answers about children and AI by itself.
func status(seen string) map[string]any {
	return map[string]any{"privacyStatus": seen, "embeddable": true, "publicStatsViewable": true, "license": "youtube"}
}

func seenBy(o post.Options) string { return cmp.Or(o.Visible, "public") }

func (p Publisher) Prepare(ctx context.Context, j post.Job) error {
	login, _, err := p.app.login(ctx)
	if err != nil {
		return err
	}
	if len(j.Files) != 1 {
		return post.Rejected{Reason: "YouTube needs one video, and nothing else."}
	}
	var have upload
	if j.Prepared != "" {
		if err := json.Unmarshal([]byte(j.Prepared), &have); err != nil {
			return err
		}
	}
	if have.Channel != login.ID {
		have = upload{Channel: login.ID}
	}
	keep := func() error {
		state, err := json.Marshal(have)
		if err != nil {
			return err
		}
		return j.Keep(string(state))
	}
	if have.ID == "" {
		if have.Session == "" {
			if have.Session, err = p.begin(ctx, j); err != nil {
				return err
			}
			if err := keep(); err != nil {
				return err
			}
			have.ID, err = p.send(ctx, have.Session, j.Files[0], 0)
		} else {
			have.ID, err = p.resume(ctx, have.Session, j.Files[0])
		}
		var no answered
		if errors.As(err, &no) && (no.status == http.StatusNotFound || no.status == http.StatusGone) { // the upload took too long, so it starts again
			have.Session = ""
			return errors.Join(errors.New("YouTube ended the upload"), keep())
		}
		if err != nil {
			return err
		}
		have.Session = ""
		if err := keep(); err != nil {
			return err
		}
	}
	if have.Ready {
		return nil
	}
	done, err := p.processed(ctx, have.ID)
	if err != nil {
		return err
	}
	if j.CoverFile != "" {
		if left := time.Until(j.Due); !done && left > 0 { // a Short can lose a cover that comes earlier
			return post.RetryLater{Reason: "YouTube is still working on this video.", After: min(left, 5*time.Minute)}
		}
		var no post.Rejected
		err := p.cover(ctx, have.ID, j.CoverFile)
		left := time.Until(j.Due)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.As(err, &no):
			have.Cover = "The video is out, but YouTube did not take its cover. Often the channel still needs a confirmed phone number: see youtube.com/verify. You can add the cover in YouTube Studio. (" + no.Reason + ")"
		case err != nil && left > 0:
			return post.RetryLater{Reason: "YouTube did not take the cover yet.", After: min(left, 5*time.Minute)}
		case err != nil: // the video matters more than its cover
			have.Cover = "The video is out, but its cover could not be added in time. You can add it in YouTube Studio."
		case !done:
			have.Cover = "The video is out, but YouTube was still working on it when the cover came, so the cover may be missing. You can add it in YouTube Studio."
		}
	}
	have.Ready = true
	return keep()
}

// begin tells YouTube about the video, and returns the address where the file goes.
func (p Publisher) begin(ctx context.Context, j post.Job) (string, error) {
	info, err := os.Stat(j.Files[0])
	if err != nil {
		return "", err
	}
	about := status("private")
	about["selfDeclaredMadeForKids"], about["containsSyntheticMedia"] = j.Options.Kids, j.Options.AI
	body, err := json.Marshal(map[string]any{
		"snippet":                     map[string]any{"title": strings.TrimSpace(j.Options.Title), "description": j.Text},
		"status":                      about,
		"paidProductPlacementDetails": map[string]any{"hasPaidProductPlacement": j.Options.Paid},
	})
	if err != nil {
		return "", err
	}
	head, err := p.call(ctx, "POST", "/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status,paidProductPlacementDetails",
		http.Header{"Content-Type": {"application/json; charset=UTF-8"}, "X-Upload-Content-Type": {"application/octet-stream"}, "X-Upload-Content-Length": {strconv.FormatInt(info.Size(), 10)}}, bytes.NewReader(body), nil)
	if err != nil {
		return "", err
	}
	to := head.Get("Location")
	if !p.app.owns(to) {
		return "", errors.New("YouTube gave an upload address that is not its own")
	}
	return to, nil
}

// owns keeps the login and the user's files from going anywhere but Google.
func (a *App) owns(to string) bool {
	u, err := url.Parse(to)
	return err == nil && (u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".googleapis.com") || strings.HasPrefix(to, a.API+"/"))
}

// resume asks how much has arrived and sends the rest. If everything has, YouTube answers with the video, so it is never there twice.
func (p Publisher) resume(ctx context.Context, session, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	id, next, err := p.put(ctx, session, http.NoBody, 0, fmt.Sprintf("bytes */%d", info.Size()))
	if err != nil || id != "" {
		return id, err
	}
	return p.send(ctx, session, path, next)
}

func (p Publisher) send(ctx context.Context, session, path string, from int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	size, part := info.Size(), ""
	if from < 0 || from >= size {
		return "", errors.New("YouTube has more of this video than there is")
	}
	if from > 0 {
		part = fmt.Sprintf("bytes %d-%d/%d", from, size-1, size)
	}
	id, _, err := p.put(ctx, session, io.NewSectionReader(f, from, size-from), size-from, part)
	if err == nil && id == "" {
		err = errors.New("YouTube did not take the whole video")
	}
	return id, err
}

// put sends bytes to an upload address. It returns the id of the video once all of it is there, or else where to go on.
func (p Publisher) put(ctx context.Context, session string, from io.Reader, size int64, part string) (id string, next int64, err error) {
	if !p.app.owns(session) {
		return "", 0, errors.New("YouTube gave an upload address that is not its own")
	}
	_, access, err := p.app.login(ctx)
	if err != nil {
		return "", 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(size/50_000)*time.Second) // a slow line gets time, a dead one does not
	defer cancel()
	if size > 0 {
		from = io.NopCloser(from)
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", session, from)
	if err != nil {
		return "", 0, errors.New("the upload address of YouTube cannot be used")
	}
	req.ContentLength, req.Header = size, bearer(access)
	req.Header.Set("Content-Type", "application/octet-stream")
	if part != "" {
		req.Header.Set("Content-Range", part)
	}
	res, err := p.app.http.Do(req)
	if err != nil {
		return "", 0, post.SendError("YouTube", post.WithoutURL(err))
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == http.StatusPermanentRedirect: // 308 means here that it is not finished
		if _, last, ok := strings.Cut(res.Header.Get("Range"), "-"); ok {
			if next, err = strconv.ParseInt(last, 10, 64); err != nil {
				return "", 0, errors.New("YouTube did not say how much of the video it has")
			}
			next++
		}
		return "", next, nil
	case res.StatusCode/100 != 2:
		return "", 0, p.app.refused(req, res, answer)
	case err != nil:
		return "", 0, err
	}
	var got struct{ ID string }
	if json.Unmarshal(answer, &got) != nil || !videoID.MatchString(got.ID) {
		return "", 0, errors.New("YouTube gave the video no id")
	}
	return got.ID, 0, nil
}

type video struct {
	Status     struct{ UploadStatus, PrivacyStatus, FailureReason, RejectionReason string }
	Details    struct{ ProcessingStatus string } `json:"processingDetails"`
	Snippet    struct{ ChannelID string }
	Statistics map[string]string
}

// gone tells whether nobody can ever watch this video.
func (v video) gone() bool {
	return slices.Contains([]string{"failed", "rejected", "deleted"}, v.Status.UploadStatus)
}

func (v video) refused() post.Rejected {
	why := cmp.Or(v.Status.FailureReason, v.Status.RejectionReason, v.Status.UploadStatus)
	return post.Rejected{Reason: "YouTube did not take this video. " + cmp.Or(whyNot[why], "Its reason: "+why+".")}
}

// look reads what YouTube says about the video. There is none if it was deleted.
func (p Publisher) look(ctx context.Context, id, parts string) (*video, error) {
	var got struct{ Items []video }
	if _, err := p.call(ctx, "GET", "/youtube/v3/videos?"+url.Values{"part": {parts}, "id": {id}}.Encode(), nil, nil, &got); err != nil {
		return nil, err
	}
	if len(got.Items) == 0 {
		return nil, nil
	}
	return &got.Items[0], nil
}

var whyNot = map[string]string{
	"length":                   "It is too long for your channel. Videos over 15 minutes need a confirmed phone number: see youtube.com/verify.",
	"duplicate":                "It is already on YouTube.",
	"copyright":                "It has a copyright problem.",
	"claim":                    "Someone claims a part of it.",
	"trademark":                "It has a trademark problem.",
	"termsOfUse":               "It breaks YouTube's terms.",
	"codec":                    "YouTube cannot read this kind of video. Save it as an MP4 with H.264.",
	"conversion":               "YouTube could not convert it. Save it as an MP4 with H.264.",
	"invalidFile":              "YouTube cannot read this file. Save it as an MP4 with H.264.",
	"emptyFile":                "The file is empty.",
	"tooSmall":                 "The file is too small.",
	"uploadAborted":            "The upload was cut off.",
	"inappropriate":            "It says that the video is not appropriate.",
	"legal":                    "It has a legal problem.",
	"uploaderAccountSuspended": "Your channel is suspended.",
	"uploaderAccountClosed":    "Your channel is closed.",
}

// processed waits until YouTube is done with the video, and tells whether it is. A very long one takes longer than that, and may go out before all sizes of it are there.
func (p Publisher) processed(ctx context.Context, id string) (bool, error) {
	pause := 5 * time.Second
	for range 20 {
		if err := p.wait(ctx, pause); err != nil {
			return false, err
		}
		pause = min(2*pause, time.Minute)
		v, err := p.look(ctx, id, "status,processingDetails")
		if err != nil {
			return false, err
		}
		if v == nil {
			continue // it can take a moment to show up
		}
		if v.gone() {
			return false, v.refused()
		}
		if s := v.Details.ProcessingStatus; s == "succeeded" || s == "" && v.Status.UploadStatus == "processed" {
			return true, nil
		} else if s == "failed" || s == "terminated" {
			return false, post.Rejected{Reason: "YouTube could not process this video. Save it as an MP4 with H.264, then try again."}
		}
	}
	return false, nil
}

func (p Publisher) cover(ctx context.Context, id, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	kind := "image/jpeg"
	if filepath.Ext(path) == ".png" {
		kind = "image/png"
	}
	_, err = p.call(ctx, "POST", "/upload/youtube/v3/thumbnails/set?uploadType=media&videoId="+id, http.Header{"Content-Type": {kind}}, bytes.NewReader(data), nil)
	return err
}

// ready reads which video belongs to the post.
func (p Publisher) ready(ctx context.Context, j post.Job) (upload, error) {
	login, _, err := p.app.login(ctx)
	if err != nil {
		return upload{}, err
	}
	var have upload
	if json.Unmarshal([]byte(j.Prepared), &have) != nil || !videoID.MatchString(have.ID) {
		return have, post.Rejected{Reason: "The video of this post was not uploaded. Open it and schedule it again."}
	}
	if have.Channel != login.ID {
		return have, post.Rejected{Reason: "The video was uploaded to another YouTube channel. Open this post and schedule it again."}
	}
	return have, nil
}

func (p Publisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	have, err := p.ready(ctx, j)
	if err != nil {
		return post.Receipt{}, err
	}
	body, err := json.Marshal(map[string]any{"id": have.ID, "status": status(seenBy(j.Options))})
	if err != nil {
		return post.Receipt{}, unsent(err)
	}
	var got video
	if _, err := p.call(ctx, "PUT", "/youtube/v3/videos?part=status", http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, bytes.NewReader(body), &got); err != nil {
		return post.Receipt{}, err
	}
	return p.receipt(ctx, have, got, j.Options)
}

// receipt is only for a video that people can see the way the user wanted. Such a video also goes into its playlist now:
// YouTube does not say whether a playlist takes a private one, and a post that is changed would leave it there.
func (p Publisher) receipt(ctx context.Context, u upload, v video, o post.Options) (post.Receipt, error) {
	if v.gone() { // YouTube can still turn a video down after it was made ready
		return post.Receipt{}, v.refused()
	}
	switch seen := v.Status.PrivacyStatus; seen {
	case seenBy(o):
		warning := u.Cover
		if o.Playlist != "" {
			warning = strings.TrimSpace(warning + " " + p.enlist(ctx, o.Playlist, u.ID))
		}
		return post.Receipt{ID: u.ID, URL: "https://www.youtube.com/watch?v=" + u.ID, Warning: warning}, nil
	case "private":
		return post.Receipt{}, errPrivate
	default:
		return post.Receipt{}, fmt.Errorf("YouTube says that the video is %q", seen)
	}
}

func (p Publisher) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	have, err := p.ready(ctx, j)
	if err != nil {
		return post.Receipt{}, err
	}
	v, err := p.look(ctx, have.ID, "status")
	if err != nil {
		return post.Receipt{}, err
	}
	if v != nil && v.gone() {
		return post.Receipt{}, post.LookFirst{Reason: v.refused().Reason}
	}
	if v == nil || v.Status.PrivacyStatus != seenBy(j.Options) {
		return post.Receipt{}, post.NotThere{}
	}
	return p.receipt(ctx, have, *v, j.Options)
}

func (p Publisher) Comment(ctx context.Context, j post.Job) error {
	body, err := json.Marshal(map[string]any{"snippet": map[string]any{"videoId": j.RemoteID, "topLevelComment": map[string]any{"snippet": map[string]string{"textOriginal": j.Comment}}}})
	if err != nil {
		return unsent(err)
	}
	_, err = p.call(ctx, "POST", "/youtube/v3/commentThreads?part=snippet", http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, bytes.NewReader(body), nil)
	var no answered
	if errors.As(err, &no) && no.status == http.StatusNotFound { // it became visible a moment ago
		return post.RetryLater{Reason: "YouTube does not know this video yet, so the comment was not added.", After: 2 * time.Minute}
	}
	return err
}

// call sends one request for the connected channel.
func (p Publisher) call(ctx context.Context, method, to string, head http.Header, body io.Reader, got any) (http.Header, error) {
	_, access, err := p.app.login(ctx)
	if err != nil {
		return nil, err
	}
	with := bearer(access)
	for k, v := range head {
		with[k] = v
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute) // a cover can have 50 MB
	defer cancel()
	return p.app.ask(ctx, method, p.app.API+to, with, body, got)
}

func (a *App) do(ctx context.Context, method, to string, head http.Header, body io.Reader, got any) error {
	_, err := a.ask(ctx, method, to, head, body, got)
	return err
}

// ask sends one request and reads the answer into got, if there is one to read. Its errors never contain a secret.
func (a *App) ask(ctx context.Context, method, to string, head http.Header, body io.Reader, got any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, to, body)
	if err != nil {
		return nil, post.Rejected{Reason: "Tapal could not make a request to YouTube."}
	}
	if head != nil {
		req.Header = head
	}
	res, err := a.http.Do(req)
	if err != nil {
		return nil, post.SendError("YouTube", post.WithoutURL(err))
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 != 2 {
		return nil, a.refused(req, res, answer)
	}
	if got != nil {
		if err == nil {
			err = json.Unmarshal(answer, got)
		}
		if err != nil {
			return nil, errors.New("the answer from YouTube could not be read")
		}
	}
	return res.Header, nil
}

func (a *App) refused(req *http.Request, res *http.Response, answer []byte) error {
	if res.StatusCode == http.StatusUnauthorized {
		a.forget()
	}
	out := refusal(res.StatusCode, answer)
	log.Printf("YouTube answered %d to %s %s: %q %q", out.status, req.Method, req.URL.Path, out.kind, out.reason)
	return out
}
