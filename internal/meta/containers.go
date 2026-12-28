package meta

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/store"
)

// containers is how Instagram and Threads publish: first a container is made and filled, which nobody can see,
// and then it is made public. A container says whether that has happened, so nothing goes out twice.
type containers struct {
	Publisher
	links *public.Links // nil without a public address
	now   func() time.Time

	publish string // where a container is made public
	look    func(ctx context.Context, login post.Login, id string) (code, why string, err error)
	why     func(string) error // what an ERROR means; nil if it does not say
	// already returns the post that a container has become.
	already func(ctx context.Context, login post.Login, j post.Job, id string) (post.Receipt, error)
}

func newContainers(app *App, store *store.Store, vault cipher.AEAD, links *public.Links) containers {
	return containers{Publisher: NewPublisher(app, store, vault), links: links, now: time.Now}
}

// container is what Prepare keeps: a finished post that is not public yet. It ends after a day.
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

// ready is Prepare. It keeps nothing until the container is finished, because the platform may still need
// the public links, and those end here.
func (p containers) ready(ctx context.Context, j post.Job, build func(context.Context, post.Login, post.Job, func(string) (string, error)) (string, error)) error {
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
	var hide []func()
	defer func() {
		for _, f := range hide {
			f()
		}
	}()
	id, err := build(ctx, login, j, func(path string) (string, error) {
		if p.links == nil {
			return "", post.Rejected{Reason: p.app.name + " has to fetch this from a public address, and there is none: TAPAL_MEDIA_URL in .env is empty. The guide shows how to set it up."}
		}
		address, remove := p.links.Share(path)
		hide = append(hide, remove)
		return address, nil
	})
	if err != nil {
		return err
	}
	if err := p.finished(ctx, login, id); err != nil {
		return err
	}
	state, err := json.Marshal(container{login.ID, id})
	if err != nil {
		return err
	}
	return j.Keep(string(state))
}

// finished waits until the platform has fetched and processed everything in a container.
func (p containers) finished(ctx context.Context, login post.Login, id string) error {
	pause := 3 * time.Second
	for range 40 { // over half an hour, for a long video
		code, why, err := p.look(ctx, login, id)
		if err != nil {
			return err
		}
		switch code {
		case "FINISHED":
			return nil
		case "ERROR", "EXPIRED":
			log.Printf("%s could not use a file: %s %q", p.app.name, code, why)
			if err := p.why(why); err != nil {
				return err
			}
			return post.Rejected{Reason: p.app.name + " could not use this post or a file in it. Save a video as an MP4 with H.264, then try again."}
		}
		if err := p.wait(ctx, pause); err != nil {
			return err
		}
		pause = min(2*pause, time.Minute)
	}
	return post.RetryLater{Reason: p.app.name + " is taking long to process this.", After: 5 * time.Minute}
}

// containerSays sorts the errors that Instagram documents. Threads has no list of its own, and has been seen using these.
// Nil leaves it open.
func containerSays(from string, sub int, reason string) error {
	switch sub {
	case 2207051:
		return post.Rejected{Reason: from + " took this for spam and refused it. Open it to see whether something is wrong with your account."}
	case 2207050:
		return post.Rejected{Reason: from + " has restricted this account. Open it to see why."}
	case 2207042:
		return post.RetryLater{Reason: from + " takes no more posts from you today.", After: 3 * time.Hour}
	case 2207027:
		return post.RetryLater{Reason: from + " is not finished with the file.", After: 2 * time.Minute}
	case 2207052, 2207003:
		return post.RetryLater{Reason: from + " could not fetch your file from the public address of Tapal. Choose Check setup in Settings.", After: 5 * time.Minute}
	case 2207001, 2207032, 2207053:
		return errors.New(from + " had trouble of its own: " + reason) // when publishing, it may be out all the same
	case 2207004, 2207005, 2207009, 2207010, 2207023, 2207026, 2207028, 2207040, 2207057:
		return post.Rejected{Reason: from + " refused this: " + reason}
	}
	return nil
}

// unsent is for a problem before anything was made public, so trying again is safe.
func (p containers) unsent(err error) error {
	var no post.Rejected
	var later post.RetryLater
	if errors.As(err, &no) || errors.As(err, &later) {
		return err
	}
	log.Printf("%s: %v", p.app.name, err)
	return post.RetryLater{Reason: p.app.name + " did not answer. Nothing was posted yet.", After: 2 * time.Minute}
}

func (p containers) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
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
	// An earlier try may have worked after all, so Tapal looks first.
	code, _, err := p.look(ctx, login, have.ID)
	switch {
	case err != nil:
		return post.Receipt{}, p.unsent(err)
	case code == "PUBLISHED":
		got, err := p.already(ctx, login, j, have.ID)
		if err != nil { // the post is out, so this must not pass as a Rejected or RetryLater. Check asks again.
			err = fmt.Errorf("the post is out, but %s did not say which one it is: %v", p.app.name, err)
		}
		return got, err
	case code == "EXPIRED", code == "ERROR":
		return post.Receipt{}, post.Rejected{Reason: p.app.name + " dropped the files of this post, so it was not sent. Open it and schedule it again."}
	}
	return p.send(ctx, login, have.ID)
}

// send makes a container public.
func (p containers) send(ctx context.Context, login post.Login, id string) (post.Receipt, error) {
	var got struct {
		ID    string
		Issue json.RawMessage `json:"config_issue"` // what was left out; only Instagram has this
	}
	if err := p.call(ctx, login, "POST", "/"+login.ID+p.publish, url.Values{"creation_id": {id}}, &got); err != nil {
		return post.Receipt{}, post.SendError(p.app.name, err)
	}
	if !numeric.MatchString(got.ID) {
		log.Printf("%s took the post, but named it %q", p.app.name, got.ID)
		return post.Receipt{}, nil
	}
	out := post.Receipt{ID: got.ID}
	if strings.Contains(string(got.Issue), "CAPTION_NOT_ATTACHED") {
		out.Warning = "This is out, but Instagram left out the text. Add it in the Instagram app."
	}
	if strings.Contains(string(got.Issue), "USER_TAGGING_FAILURE") {
		out.Warning = strings.TrimSpace(out.Warning + " This is out, but Instagram did not tag the people. Tag them in the Instagram app.")
	}
	var at struct{ Permalink string }
	if err := p.call(ctx, login, "GET", "/"+got.ID, url.Values{"fields": {"permalink"}}, &at); err != nil {
		log.Printf("the %s post is out, but its link is missing: %v", p.app.name, err)
	}
	out.URL = link(at.Permalink)
	return out, nil
}

// link lets only links to the platforms themselves through, because the page shows them.
func link(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	for _, own := range []string{".instagram.com", ".threads.com", ".threads.net"} {
		if strings.HasSuffix("."+u.Hostname(), own) {
			return s
		}
	}
	return ""
}

// Check knows for certain, because the container says whether it was published.
func (p containers) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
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
	code, _, err := p.look(ctx, login, have.ID)
	switch {
	case err != nil:
		return post.Receipt{}, err
	case code == "PUBLISHED":
		return p.already(ctx, login, j, have.ID)
	// A few minutes, because the platform may still be working on it. Then the same container is published
	// again, never a new one.
	case code == "FINISHED" && p.now().Sub(j.Attempt) > 4*time.Minute, code == "EXPIRED", code == "ERROR":
		return post.Receipt{}, post.NotThere{}
	}
	return post.Receipt{}, fmt.Errorf("the post is not out yet: %s", code)
}
