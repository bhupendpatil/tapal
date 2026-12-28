package post

import (
	"context"
	"errors"
	"time"
)

type Job struct {
	Target, Post      int64
	Due               time.Time
	Prep              string
	Revision, Claimed int64
	Account, Platform string
	Text              string
	Media             []int64
	Alt               map[int64]string // image descriptions, by media id
	Comment           string           // first comment or reply, empty if none
	Options           Options
	Files             []string  // what to upload, only during Prepare: one for each of Media, or one PDF for a carousel
	CoverFile         string    // only during Prepare
	RemoteID          string    // the platform's id of the post, once it is out; before that, of the part of a chain that this one follows
	Prepared          string    // what Prepare kept, in the platform's own form
	Attempt           time.Time // when Publish was last started
	Part, Parts       int       // which part of a chain this is, from 0, and how many there are
	Sent              *Sent     // the parts that are out

	// Keep saves what Prepare has so far. An error means the post was changed, so Prepare should stop.
	Keep func(state string) error
}

// Receipt is what a platform gives back for a post that went out.
type Receipt struct {
	ID, URL string
	Warning string // what is not as the user wanted, although the post is out
}

// Publisher talks to the platforms, for one account at a time.
type Publisher interface {
	// Prepare uploads the files and does everything else that is not public yet. It may be cut off
	// and run again, and then gets back what it kept.
	Prepare(context.Context, Job) error
	// Publish makes the post public. Any error that is not a Rejected or RetryLater means it may have gone out.
	Publish(context.Context, Job) (Receipt, error)
	// Check looks for a post that may have gone out. No error means it is there, NotThere that it
	// certainly is not, and errCannotCheck that this platform gives no way to tell.
	Check(context.Context, Job) (Receipt, error)
	// Comment adds job.Comment under the post job.RemoteID. Its errors mean the same as those of Publish.
	Comment(context.Context, Job) error
}

// Measurer is a Publisher whose platform tells how a post did. It is asked with the Job of a post that is out, which
// has RemoteID and Sent. A Rejected means that asking again will not help until the user does what it says,
// such as connecting again, ErrNoStats that this post has none, and any other error that it may work later.
type Measurer interface {
	Stats(context.Context, Job) (Stats, error)
}

var ErrNoStats = errors.New("this platform does not tell how the post did")

// NotThere is only for proof that the post did not go out, because it will be sent again.
type NotThere struct{}

func (NotThere) Error() string { return "the post is not there" }

var (
	ErrCannotCheck = errors.New("this platform does not let apps check")
	ErrChanged     = errors.New("the post was changed meanwhile")
)

// ByHand means that it is time for a post, and that the user puts it on the platform.
type ByHand struct{}

func (ByHand) Error() string { return "It is time. Open X from here and press Post there." }

// LookFirst means that the post is on the platform, but not the way the user wanted. Only the user can settle it there.
type LookFirst struct{ Reason string }

func (e LookFirst) Error() string { return e.Reason }

// Rejected means the platform definitely did not publish the post, and trying again will not help.
type Rejected struct{ Reason string }

func (e Rejected) Error() string { return e.Reason }

// RetryLater means the platform definitely did not publish the post, but may do so later.
type RetryLater struct {
	Reason string
	After  time.Duration
}

func (e RetryLater) Error() string { return e.Reason }
