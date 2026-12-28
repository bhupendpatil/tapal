package meta

import (
	"cmp"
	"context"
	"errors"
	"net/url"

	"github.com/bhupendpatil/tapal/internal/post"
)

const seeThreads = "threads_manage_insights"

var _ post.Measurer = ThreadsPublisher{}

// Stats is about the first part of a chain: that is the one Tapal links to, and the one people see in their feed.
func (p ThreadsPublisher) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	if j.RemoteID == "" {
		return nil, post.ErrNoStats
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return nil, err
	}
	id := j.RemoteID
	if len(j.Sent.Parts()) > 1 { // it names the last part
		var got struct {
			Root struct{ ID string } `json:"root_post"` // missing on the first part itself
		}
		if err := p.call(ctx, login, "GET", "/"+id, url.Values{"fields": {"root_post"}}, &got); err != nil {
			return nil, err
		}
		id = cmp.Or(got.Root.ID, id)
	}
	var got struct {
		Data []struct {
			Name   string
			Values []struct{ Value *int64 }
		}
	}
	err = p.call(ctx, login, "GET", "/"+id+"/insights", url.Values{"metric": {"views,likes,replies,reposts,quotes,shares"}}, &got)
	var no refused
	if errors.As(err, &no) && (no.code == 10 || no.code >= 200 && no.code <= 299) {
		return nil, post.Rejected{Reason: "Threads does not let Tapal see results yet. Add the permission " + seeThreads +
			" to your Threads app and put THREADS_RESULTS=yes in .env. Then restart Tapal and connect Threads again in Accounts. Posting works without it."}
	}
	if err != nil {
		return nil, err
	}
	names := map[string]string{"views": post.Views, "likes": post.Likes, "replies": post.Comments,
		"reposts": post.Shares, "quotes": post.Shares, "shares": post.Shares}
	out := post.Stats{}
	for _, m := range got.Data {
		if name := names[m.Name]; name != "" && len(m.Values) > 0 && m.Values[0].Value != nil {
			out[name] += *m.Values[0].Value
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Threads sent no results")
	}
	return out, nil
}
