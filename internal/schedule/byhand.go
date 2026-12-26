package schedule

import (
	"context"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// ByHand leaves posts for X to the user, if they chose that: X charges for posts from apps, but not for its links that open with the text filled in.
type ByHand struct {
	post.Publisher
	Store *store.Store
}

const leftToUser = "by hand" // what Prepare keeps

func (p ByHand) Prepare(ctx context.Context, j post.Job) error {
	if on, err := p.on(j); err != nil || on {
		if err != nil {
			return err
		}
		return j.Keep(leftToUser)
	}
	return p.Publisher.Prepare(ctx, j)
}

func (p ByHand) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	on, err := p.on(j)
	switch {
	case err != nil:
		return post.Receipt{}, post.Rejected{Reason: "Tapal could not read its settings: " + err.Error()}
	case on:
		return post.Receipt{}, post.ByHand{}
	case j.Prepared == leftToUser:
		return post.Receipt{}, post.Rejected{Reason: "X was connected shortly before this was due, so it was not ready. Schedule it again."}
	case j.Platform == "x":
		if thread, err := p.Store.ThreadForX(j.Post); err != nil || thread { // written by hand, before X was connected
			return post.Receipt{}, post.Rejected{Reason: "Tapal posts threads on X only by hand, so nothing was sent."}
		}
	}
	return p.Publisher.Publish(ctx, j)
}

// Comment is only asked for after the user put a post into the scheduler of X.
func (p ByHand) Comment(ctx context.Context, j post.Job) error {
	if j.Platform == "x" && j.RemoteID == "" {
		return post.ByHand{}
	}
	return p.Publisher.Comment(ctx, j)
}

func (p ByHand) on(j post.Job) (bool, error) {
	if j.Platform != "x" {
		return false, nil
	}
	return p.Store.ByHand()
}
