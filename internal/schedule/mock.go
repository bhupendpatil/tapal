package schedule

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Mock pretends to post. Put [fail] or [unknown] in the text to see those cases.
type Mock struct{}

func (Mock) Prepare(ctx context.Context, j post.Job) error {
	select {
	case <-time.After(time.Second):
		return j.Keep("ready")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (Mock) Check(context.Context, post.Job) (post.Receipt, error) {
	return post.Receipt{}, post.ErrCannotCheck
}

func (Mock) Publish(_ context.Context, j post.Job) (post.Receipt, error) {
	time.Sleep(time.Second)
	switch {
	case strings.Contains(j.Text, "[fail]"):
		return post.Receipt{}, post.Rejected{Reason: "This is a pretend failure, because the text contains [fail]."}
	case strings.Contains(j.Text, "[unknown]"):
		return post.Receipt{}, errors.New("pretend lost connection")
	}
	log.Printf("mock: posted to %s", j.Account)
	return post.Receipt{ID: "mock"}, nil
}

func (Mock) Comment(_ context.Context, j post.Job) error {
	time.Sleep(time.Second)
	switch {
	case strings.Contains(j.Comment, "[fail]"):
		return post.Rejected{Reason: "This is a pretend failure, because the comment contains [fail]."}
	case strings.Contains(j.Comment, "[unknown]"):
		return errors.New("pretend lost connection")
	}
	log.Printf("mock: commented on %s", j.Account)
	return nil
}
