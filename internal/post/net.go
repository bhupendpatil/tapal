package post

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Never is when a login ends that has no end.
var Never = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// NewClient never follows a redirect, because requests to platforms hold a secret or a login.
func NewClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func Sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SendError marks the one network fault after which nothing can have been posted: no connection was made at all.
func SendError(platform string, err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return RetryLater{"Tapal could not reach " + platform + ". Check the internet connection.", 10 * time.Minute}
	}
	return err
}

// WithoutURL drops the address from a network error, because addresses can hold secrets and errors are shown.
func WithoutURL(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}
