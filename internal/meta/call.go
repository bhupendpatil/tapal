package meta

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// refused is an error that Facebook explained. The type is always the same, so only the numbers count.
type refused struct {
	from      string // Facebook or Instagram
	status    int
	code, sub int
	reason    string
}

func (e refused) Error() string {
	return fmt.Sprintf("%s answered %d, error %d/%d: %s", e.from, e.status, e.code, e.sub, e.reason)
}

func (e refused) ended() bool { return e.code == 190 || e.code == 102 }

// Unwrap sorts the answers where nothing was posted from the ones that leave it open.
func (e refused) Unwrap() error {
	if err := containerSays(e.from, e.sub, e.reason); err != nil {
		return err
	}
	switch c := e.code; {
	case e.ended():
		return store.LoginEnded(e.from)
	case c == 1500, c == 1609005, e.sub == 1609005:
		return post.Rejected{Reason: e.from + " could not open the link of this post. Check that it works for everyone, without a login. (" + e.reason + ")"}
	case e.from == "Threads" && (c == 10 || c >= 200 && c <= 299):
		return post.Rejected{Reason: "Threads did not allow this. Connect it again in Accounts, and allow everything it asks for. (" + e.reason + ")"}
	case c == 3, c == 10, c >= 200 && c <= 299:
		return post.Rejected{Reason: e.from + " did not allow this. Check the permissions of your token and what your system user may do on the Page. (" + e.reason + ")"}
	case c == 4, c == 17, c == 32, c == 341, c == 613, c == 80001, c == 80002:
		return post.RetryLater{Reason: e.from + " takes no more from your app right now.", After: 30 * time.Minute}
	case c == 368:
		return post.Rejected{Reason: e.from + " has blocked this for now. Open it to see why. (" + e.reason + ")"}
	case c == 389, c == 6000, c == 6001:
		return post.RetryLater{Reason: "Facebook had trouble with the video: " + e.reason, After: 2 * time.Minute}
	case c == 100, c == 324, c == 382, c == 1609005, c == 1363040, c >= 1363127 && c <= 1363129:
		return post.Rejected{Reason: e.from + " refused this: " + e.reason}
	}
	return nil // also 506, a copy: the post it copies may be this one, after an answer that got lost
}

// call sends one request to the Graph API and reads the answer into got, if there is one to read.
func (a *App) call(ctx context.Context, token, method, path string, q url.Values, got any) error {
	form := url.Values{}
	if token != "" {
		form.Set("access_token", token)
	}
	for k, v := range q {
		form[k] = v
	}
	to, body := a.API+path, ""
	if method == "GET" {
		to += "?" + form.Encode()
	} else {
		body = form.Encode()
	}
	head := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	return a.send(ctx, method, to, head, strings.NewReader(body), int64(len(body)), got)
}

// attach is call with a picture. The API takes at most 10 MB, so it fits in memory.
func (a *App) attach(ctx context.Context, token, path string, q map[string]string, field, file string, got any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body) // writing to memory cannot fail
	form.WriteField("access_token", token)
	for k, v := range q {
		form.WriteField(k, v)
	}
	part, err := form.CreateFormFile(field, filepath.Base(file))
	if err != nil {
		return err
	}
	part.Write(data)
	form.Close()
	return a.send(ctx, "POST", a.API+path, http.Header{"Content-Type": {form.FormDataContentType()}}, &body, int64(body.Len()), got)
}

// upload sends a whole video. These addresses take the login in a header.
// shortcut: a video that is cut off starts again from the beginning; ask for the offset if large videos fail often
func (a *App) upload(ctx context.Context, token, to string, head http.Header, path string, got any) error {
	u, err := url.Parse(to)
	if err != nil || !a.owns(u) {
		return errors.New("Facebook gave an upload address that is not its own")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	head.Set("Authorization", "OAuth "+token)
	head.Set("Content-Type", "application/octet-stream")
	return a.send(ctx, "POST", to, head, f, info.Size(), got)
}

// owns keeps the login and the user's files from going anywhere but Facebook.
func (a *App) owns(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && strings.HasSuffix("."+u.Hostname(), ".facebook.com") || strings.HasPrefix(u.String(), a.API+"/")
}

func (a *App) send(ctx context.Context, method, to string, head http.Header, body io.Reader, size int64, got any) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(size/50_000)*time.Second) // a slow line gets time, a dead one does not
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, to, body)
	if err != nil {
		return errors.New("Tapal could not make a request to Facebook")
	}
	req.ContentLength = size
	if size == 0 {
		req.Body = http.NoBody
	}
	for k, v := range head {
		req.Header[k] = v
	}
	res, err := a.http.Do(req)
	if err != nil {
		return post.WithoutURL(err)
	}
	defer res.Body.Close()
	answer, readErr := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var why struct {
		Error *struct {
			Message string
			Code    int
			Sub     int    `json:"error_subcode"`
			User    string `json:"error_user_msg"`
		}
		Text  string                   `json:"error_message"` // while logging in to Threads
		Debug struct{ Message string } `json:"debug_info"`    // for uploads
	}
	json.Unmarshal(answer, &why) // without a reason, the status has to do
	switch {
	case why.Error != nil:
		text := why.Error.User
		if text == "" {
			text = why.Error.Message
		}
		if r := []rune(text); len(r) > 300 {
			text = string(r[:300]) + "…"
		}
		return refused{a.name, res.StatusCode, why.Error.Code, why.Error.Sub, text}
	case res.StatusCode/100 != 2:
		return refused{from: a.name, status: res.StatusCode, reason: cmp.Or(why.Text, why.Debug.Message, "no reason given")}
	case method == "GET" && readErr != nil:
		return readErr
	}
	if err := json.Unmarshal(answer, got); err != nil {
		if method == "GET" {
			return fmt.Errorf("reading Facebook's answer: %w", err)
		}
		log.Printf("Facebook accepted a request, but its answer could not be read: %v", err) // it worked all the same
	}
	return nil
}
