package linkedin

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// LinkedIn retires a version after about a year, and then posting fails until it is raised.
const version = "202611"

// Ends is when LinkedIn retires that version. Raise both together.
var Ends = time.Date(2027, 11, 16, 0, 0, 0, 0, time.UTC)

// Publisher posts to the user's own profile or Page, depending on the app.
type Publisher struct {
	app   *App
	store *store.Store
	vault cipher.AEAD
	wait  func(context.Context, time.Duration) error
}

func NewPublisher(app *App, store *store.Store, vault cipher.AEAD) Publisher {
	return Publisher{app, store, vault, post.Sleep}
}

// uploaded is what Prepare keeps: the files that LinkedIn already has.
type uploaded struct {
	Owner string   `json:"owner"` // files belong to one person, so they are useless after connecting another
	Kind  string   `json:"kind"`  // images, videos or documents, as in LinkedIn's addresses
	IDs   []string `json:"ids"`
	Ready bool     `json:"ready"`
}

func (p Publisher) Prepare(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	if len(j.Files) == 0 && j.Options.Link != "" && j.CoverFile != "" {
		j.Files = []string{j.CoverFile} // the picture of the link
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
	if have.Owner != login.ID {
		have = uploaded{Owner: login.ID, Kind: "images"}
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
		var id string
		if have.Kind == "videos" {
			id, err = p.uploadVideo(ctx, login, path, j.CoverFile)
		} else {
			id, err = p.uploadFile(ctx, login, have.Kind, path)
		}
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
	if have.Kind != "images" || p.app.page {
		pause := 5 * time.Second
		for _, id := range have.IDs {
			if err = p.fileReady(ctx, login, have.Kind, id, pause); errors.Is(err, errMayNotLook) {
				err = p.wait(ctx, time.Minute) // without an answer, only waiting is left
				break
			} else if err != nil {
				break
			}
			pause = 0 // the others had as much time
		}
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
		err = p.wait(ctx, 15*time.Second+time.Duration(size/media.Mb)*time.Second)
	}
	if err != nil {
		return err
	}
	have.Ready = true
	return keep()
}

// uploadFile sends a picture or PDF.
func (p Publisher) uploadFile(ctx context.Context, login post.Login, kind, path string) (string, error) {
	var got struct {
		Value struct{ UploadURL, Image, Document string }
	}
	if err := p.start(ctx, login, kind, map[string]any{"owner": login.ID}, &got); err != nil {
		return "", err
	}
	id := got.Value.Image + got.Value.Document
	if id == "" {
		return "", errors.New("LinkedIn gave the file no id")
	}
	return id, p.putFile(ctx, got.Value.UploadURL, path, http.Header{"Authorization": {"Bearer " + login.Token}})
}

// uploadVideo sends a video in the parts that LinkedIn asks for, and its cover if there is one.
// shortcut: a video that is cut off starts again from its first part; keep the finished parts if large videos fail often
func (p Publisher) uploadVideo(ctx context.Context, login post.Login, path, cover string) (string, error) {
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
			Video, UploadToken, ThumbnailUploadURL string
			UploadInstructions                     []struct {
				UploadURL           string
				FirstByte, LastByte int64
			}
		}
	}
	if err := p.start(ctx, login, "videos", map[string]any{"owner": login.ID, "fileSizeBytes": info.Size(), "uploadCaptions": false, "uploadThumbnail": cover != ""}, &got); err != nil {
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
		h, err := p.put(ctx, u.UploadURL, io.NewSectionReader(f, u.FirstByte, next-u.FirstByte), next-u.FirstByte, nil)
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
	if cover != "" {
		if err := p.putFile(ctx, got.Value.ThumbnailUploadURL, cover, http.Header{"Media-Type-Family": {"STILLIMAGE"}}); err != nil {
			return "", fmt.Errorf("the video cover: %w", err)
		}
	}
	_, err = p.call(ctx, login, "POST", "/rest/videos?action=finalizeUpload", map[string]any{"finalizeUploadRequest": map[string]any{
		"video": got.Value.Video, "uploadToken": got.Value.UploadToken, "uploadedPartIds": parts}}, nil)
	return got.Value.Video, err
}

func (p Publisher) start(ctx context.Context, login post.Login, kind string, ask map[string]any, got any) error {
	_, err := p.call(ctx, login, "POST", "/rest/"+kind+"?action=initializeUpload", map[string]any{"initializeUploadRequest": ask}, got)
	return err
}

// errMayNotLook is not documented for the video of a profile, and may happen to a content admin of a Page.
var errMayNotLook = errors.New("LinkedIn does not let this login look at its files")

// fileReady waits until LinkedIn has processed a file. Every look counts towards the requests of a day: 150 for a profile, 100 for a new Page app.
func (p Publisher) fileReady(ctx context.Context, login post.Login, kind, id string, pause time.Duration) error {
	for range 15 {
		if err := p.wait(ctx, pause); err != nil {
			return err
		}
		pause = max(5*time.Second, min(2*pause, time.Minute))
		var got struct{ Status, ProcessingFailureReason string }
		_, err := p.call(ctx, login, "GET", "/rest/"+kind+"/"+url.QueryEscape(id), nil, &got)
		var no refused
		switch {
		case errors.As(err, &no) && (no.status == http.StatusForbidden || kind == "documents" && !p.app.page && (no.status == http.StatusBadRequest || no.status == http.StatusNotFound)): // LinkedIn does not say whether a profile may look at its PDFs
			return errMayNotLook
		case err != nil:
			return err
		case got.Status == "AVAILABLE":
			return nil
		case got.Status == "PROCESSING_FAILED":
			return post.Rejected{Reason: "LinkedIn could not process a file or picture of this post. " + got.ProcessingFailureReason}
		}
	}
	return errors.New("LinkedIn is still processing the files")
}

func (p Publisher) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	seenBy := "PUBLIC"
	if j.Options.Connections && !p.app.page { // a Page has no connections
		seenBy = "CONNECTIONS"
	}
	body := map[string]any{
		"author": login.ID, "commentary": littleText(j.Text), "visibility": seenBy, "lifecycleState": "PUBLISHED", "isReshareDisabledByAuthor": j.Options.NoReposts,
		"distribution": map[string]any{"feedDistribution": "MAIN_FEED", "targetEntities": []string{}, "thirdPartyDistributionChannels": []string{}},
	}
	var files uploaded
	if j.Prepared != "" || len(j.Media) > 0 || j.Options.Link != "" && j.Options.Cover != 0 {
		if err := json.Unmarshal([]byte(j.Prepared), &files); err != nil || len(files.IDs) == 0 {
			return post.Receipt{}, post.Rejected{Reason: "The files of this post were not uploaded. Open it and schedule it again."}
		}
		if files.Owner != login.ID {
			return post.Receipt{}, post.Rejected{Reason: "The files were uploaded for another LinkedIn account. Open this post and schedule it again."}
		}
	}
	if c := content(files, j); c != nil {
		body["content"] = c
	}
	head, err := p.call(ctx, login, "POST", "/rest/posts", body, nil)
	if err != nil {
		return post.Receipt{}, post.SendError("LinkedIn", err)
	}
	return receipt(head.Get("X-Restli-Id")), nil
}

// receipt links to what is out. Without a proper id there is nothing to link to or comment on.
func receipt(id string) post.Receipt {
	if !postID.MatchString(id) {
		log.Printf("LinkedIn took the post, but named it %q", id)
		return post.Receipt{}
	}
	return post.Receipt{ID: id, URL: "https://www.linkedin.com/feed/update/" + id + "/"}
}

var postID = regexp.MustCompile(`^urn:li:(share|ugcPost):[0-9]+$`)

var durations = map[int]string{1: "ONE_DAY", 3: "THREE_DAYS", 7: "SEVEN_DAYS", 14: "FOURTEEN_DAYS"}

// content is what a post has besides its text, or nil.
func content(files uploaded, j post.Job) map[string]any {
	type image struct {
		ID  string `json:"id"`
		Alt string `json:"altText,omitempty"`
	}
	switch o := j.Options; {
	case len(j.Media) == 0 && o.Poll != nil:
		options := make([]map[string]string, len(o.Poll.Choices))
		for i, c := range o.Poll.Choices {
			options[i] = map[string]string{"text": strings.TrimSpace(c)}
		}
		return map[string]any{"poll": map[string]any{"question": strings.TrimSpace(o.Poll.Question), "options": options,
			"settings": map[string]string{"duration": durations[o.Poll.Days]}}}
	case len(j.Media) == 0 && o.Link != "":
		article := map[string]any{"source": o.Link, "title": strings.TrimSpace(o.Title)} // LinkedIn does not read the page itself
		if len(files.IDs) > 0 {
			article["thumbnail"] = files.IDs[0]
		}
		return map[string]any{"article": article}
	case len(files.IDs) == 0:
		return nil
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

// Check works for Pages only: reading a member's posts needs a permission that LinkedIn no longer gives out.
func (p Publisher) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	if !p.app.page {
		return post.Receipt{}, post.ErrCannotCheck
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return post.Receipt{}, err
	}
	return p.find(ctx, login, j)
}

func (p Publisher) Comment(ctx context.Context, j post.Job) error {
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return err
	}
	_, err = p.call(ctx, login, "POST", "/rest/socialActions/"+url.QueryEscape(j.RemoteID)+"/comments",
		map[string]any{"actor": login.ID, "object": j.RemoteID, "message": map[string]string{"text": j.Comment}}, nil)
	var no refused
	if errors.As(err, &no) && no.status == http.StatusForbidden {
		return post.Rejected{Reason: "LinkedIn does not let your app add comments. Add it on LinkedIn yourself."}
	}
	return post.SendError("LinkedIn", err)
}

// refused is an answer from LinkedIn other than success.
type refused struct {
	status int
	reason string
	page   bool
}

func (e refused) Error() string { return fmt.Sprintf("LinkedIn answered %d: %s", e.status, e.reason) }

// Unwrap sorts the answers where nothing was posted from the ones that leave it open.
func (e refused) Unwrap() error {
	switch {
	case e.status == http.StatusUnauthorized:
		return store.LoginEnded("LinkedIn")
	case e.status == http.StatusUpgradeRequired:
		return post.Rejected{Reason: "This version of Tapal is too old for LinkedIn. Update Tapal."}
	case e.status == http.StatusTooManyRequests:
		return post.RetryLater{Reason: "LinkedIn takes no more from you right now. It counts requests per day, and starts again at midnight UTC.", After: 15 * time.Minute}
	case strings.Contains(e.reason, "MEDIA_ASSET_WAITING_UPLOAD"):
		return post.RetryLater{Reason: "LinkedIn is still processing the files.", After: 2 * time.Minute}
	case e.status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(e.reason), "duplicate"):
		return nil // the post it copies may be this one, after an answer that got lost, so the user looks
	case e.status == http.StatusForbidden && e.page:
		return post.Rejected{Reason: "LinkedIn did not allow this. Check that you are still an admin of the Page, then connect again in Accounts. (" + e.reason + ")"}
	case e.status == http.StatusForbidden:
		return post.Rejected{Reason: "LinkedIn did not allow this. Check that your LinkedIn app still has \"Share on LinkedIn\", then connect again in Accounts. (" + e.reason + ")"}
	case e.status >= 400 && e.status < 500 && e.status != http.StatusRequestTimeout && e.status != http.StatusConflict:
		return post.Rejected{Reason: "LinkedIn refused this: " + e.reason}
	}
	return nil
}

// call sends one request to LinkedIn's API and reads the answer into got, if there is one to read.
func (p Publisher) call(ctx context.Context, login post.Login, method, path string, body, got any) (http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, p.app.API+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+login.Token)
	req.Header.Set("LinkedIn-Version", version)
	req.Header.Set("X-Restli-Protocol-Version", "2.0.0")
	req.Header.Set("Content-Type", "application/json")
	if strings.Contains(path, "?q=") {
		req.Header.Set("X-RestLi-Method", "FINDER") // LinkedIn asks for it when searching
	}
	res, err := p.app.http.Do(req)
	if err != nil {
		return nil, post.WithoutURL(err)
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
	return nil, refused{res.StatusCode, reason(answer), p.app.page}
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

func (p Publisher) putFile(ctx context.Context, to, path string, extra http.Header) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	_, err = p.put(ctx, to, f, info.Size(), extra)
	return err
}

// put uploads bytes to an address that LinkedIn gave. Any failure is worth another try, as nothing is public yet.
func (p Publisher) put(ctx context.Context, to string, from io.Reader, size int64, extra http.Header) (http.Header, error) {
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
	maps.Copy(req.Header, extra)
	req.Header.Set("Content-Type", "application/octet-stream")
	res, err := p.app.http.Do(req)
	if err != nil {
		return nil, post.WithoutURL(err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20)) // so the connection can be used again
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("LinkedIn answered %d to an upload", res.StatusCode)
	}
	return res.Header, nil
}

// owns keeps the login and the user's files from going anywhere but LinkedIn.
func (l *App) owns(u *url.URL) bool {
	return u.Scheme == "https" && strings.HasSuffix("."+u.Hostname(), ".linkedin.com") || strings.HasPrefix(u.String(), l.API+"/")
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
