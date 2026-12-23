package schedule

import (
	"context"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
)

// Live sends each post to the platform it is for.
type Live map[string]post.Publisher

func (p Live) on(j post.Job) (post.Publisher, error) {
	if to := p[j.Platform]; to != nil {
		return to, nil
	}
	return nil, post.Rejected{Reason: "Tapal cannot post to " + media.Platforms[j.Platform].Name + " yet."}
}

func (p Live) Prepare(ctx context.Context, j post.Job) error {
	to, err := p.on(j)
	if err != nil {
		return err
	}
	return to.Prepare(ctx, j)
}

func (p Live) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	to, err := p.on(j)
	if err != nil {
		return post.Receipt{}, err
	}
	return to.Publish(ctx, j)
}

func (p Live) Check(ctx context.Context, j post.Job) (post.Receipt, error) {
	to, err := p.on(j)
	if err != nil {
		return post.Receipt{}, post.ErrCannotCheck
	}
	return to.Check(ctx, j)
}

func (p Live) Comment(ctx context.Context, j post.Job) error {
	to, err := p.on(j)
	if err != nil {
		return err
	}
	return to.Comment(ctx, j)
}
