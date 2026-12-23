package x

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
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// answered is an answer from X other than success.
type answered struct {
	status int
	kind   string // the last part of its type
	reason string
	after  time.Duration
}

func (e answered) Error() string { return fmt.Sprintf("X answered %d: %s", e.status, e.reason) }

const notAllowed = "X did not allow this: " // when X gives no reason that Tapal knows

// Unwrap sorts the answers where nothing was posted from the ones that leave it open.
func (e answered) Unwrap() error {
	switch s := e.status; {
	case s < 400 || s >= 500, s == http.StatusRequestTimeout, s == http.StatusConflict:
		return nil
	case strings.HasPrefix(e.kind, "idempotency-"):
		return nil // X knows this key, so an earlier try may have worked
	case s == http.StatusPaymentRequired, e.kind == "credits-depleted", e.kind == "usage-capped", e.kind == "spend-cap-reached":
		return post.Rejected{Reason: "Your X credits or your spending limit at X are used up. Add credits or raise the limit at console.x.com, then try again."}
	case s == http.StatusUnauthorized:
		return store.LoginEnded("X")
	case s == http.StatusTooManyRequests:
		return post.RetryLater{Reason: "X takes no more from you right now.", After: e.after}
	case s != http.StatusForbidden:
		return post.Rejected{Reason: "X refused this: " + e.reason}
	case strings.Contains(strings.ToLower(e.reason), "duplicate content"):
		return post.Rejected{Reason: "X says it already has a post with this text. Look at your profile on X first. If it is not there, change the text and try again."}
	case e.kind == "missing-scopes":
		return post.Rejected{Reason: "X did not allow this. Connect X again in Settings, and allow everything it asks for."}
	case e.kind == "client-forbidden":
		return post.Rejected{Reason: "Your X app may not post yet. Check at console.x.com that it is set up and has credits. (" + e.reason + ")"}
	case strings.Contains(e.kind, "suspended"):
		return post.Rejected{Reason: "X has suspended this account. Open X to see why."}
	}
	return post.Rejected{Reason: notAllowed + e.reason}
}

// nothing says whether an error means that X did nothing, and so charged nothing.
func nothing(err error) bool {
	return errors.As(err, new(post.Rejected)) || errors.As(err, new(post.RetryLater))
}

// unsent is for a problem before X was asked to post, so trying again is safe.
func unsent(err error) error {
	if nothing(err) {
		return err
	}
	log.Printf("X: %v", err)
	return post.RetryLater{Reason: "Tapal could not get this ready for X. Nothing was posted yet.", After: 2 * time.Minute}
}

// settle takes charges back if X certainly did not make them.
func settle(err error, undo ...func() error) {
	if nothing(err) {
		takeBack(undo)
	}
}

func takeBack(undo []func() error) {
	for _, f := range undo {
		if err := f(); err != nil {
			log.Printf("taking back a charge of X: %v", err)
		}
	}
}

// call sends one request for the account with this id. If X refuses the access token, it is renewed once.
func (a *App) call(ctx context.Context, id, method, to string, head http.Header, body []byte, got any) error {
	refused := ""
	for {
		login, access, err := a.login(ctx, refused)
		if err != nil {
			return err
		}
		if login.ID != id {
			return post.Rejected{Reason: "Another X account was connected meanwhile. Open this post and schedule it again."}
		}
		with := http.Header{"Authorization": {"Bearer " + access}}
		for k, v := range head {
			with[k] = v
		}
		err = a.do(ctx, method, to, with, body, got)
		var no answered
		if !errors.As(err, &no) || no.status != http.StatusUnauthorized {
			return err
		}
		if refused != "" {
			a.end(login)
			return err
		}
		refused = access
	}
}

// do sends one request and reads the answer into got, if there is one to read. Its errors never contain a secret.
func (a *App) do(ctx context.Context, method, to string, head http.Header, body []byte, got any) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(len(body)/50_000)*time.Second) // a slow line gets time, a dead one does not
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, a.API+to, bytes.NewReader(body))
	if err != nil {
		return post.Rejected{Reason: "Tapal could not make a request to X."}
	}
	req.Header = head
	res, err := a.http.Do(req)
	if err != nil {
		return post.SendError("X", post.WithoutURL(err))
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 == 2 {
		if got == nil {
			return nil
		}
		if err == nil {
			err = json.Unmarshal(answer, got)
		}
		if err != nil {
			log.Printf("X accepted a request (%q), but its answer could not be read: %v", res.Header.Get("x-request-id"), err)
			return errors.New("the answer from X could not be read")
		}
		return nil
	}
	var why struct {
		Type, Title, Detail string
		Errors              []struct{ Message string }
		Code                string `json:"error"` // these two while logging in
		Description         string `json:"error_description"`
	}
	json.Unmarshal(answer, &why) // without a reason, the status has to do
	out := answered{res.StatusCode, cmp.Or(why.Code, path.Base(why.Type)), cmp.Or(why.Detail, why.Description, why.Title, "no reason given"), 15 * time.Minute}
	if len(why.Errors) > 0 && why.Errors[0].Message != "" && why.Errors[0].Message != out.reason {
		out.reason += " " + why.Errors[0].Message
	}
	if r := []rune(out.reason); len(r) > 300 {
		out.reason = string(r[:300]) + "…"
	}
	if s, err := strconv.Atoi(res.Header.Get("retry-after")); err == nil && s > 0 {
		out.after = time.Duration(s) * time.Second
	}
	log.Printf("X answered %d to %s %s, request %q: %q %q", out.status, method, req.URL.Path, res.Header.Get("x-request-id"), out.kind, out.reason)
	return out
}
