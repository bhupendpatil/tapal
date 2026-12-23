// Package post holds what a post is, and what every platform has to offer.
package post

import (
	"time"
)

// Login is a user's permission to post, as a platform gave it.
type Login struct {
	Token   string
	Expires time.Time
	ID      string // the platform's id of the person or Page
	Name    string
}

type File struct {
	ID        int64
	Kind, Ext string
	Size      int64
	Path      string
}

// Options only matter on the platforms that have them.
type Options struct {
	Kind     string `json:"kind,omitempty"`     // reel or story, on Facebook and Instagram
	Cover    int64  `json:"cover,omitempty"`    // media id of a video's cover
	Title    string `json:"title,omitempty"`    // of a PDF or carousel, on LinkedIn
	Carousel bool   `json:"carousel,omitempty"` // photos become a PDF to swipe through, on LinkedIn
	Topic    string `json:"topic,omitempty"`    // on Threads
	// On LinkedIn. Connections is for profiles only: a Page has none.
	Connections bool   `json:"connections,omitempty"` // only they can see the post
	NoReposts   bool   `json:"noReposts,omitempty"`
	ReelsOnly   bool   `json:"reelsOnly,omitempty"` // on Instagram: a Reel stays out of the feed
	AI          bool   `json:"ai,omitempty"`        // the AI label, on Instagram, Threads and Facebook
	Replies     string `json:"replies,omitempty"`   // who can reply on Threads: following, followers or mentioned; empty is anyone
	Paid        bool   `json:"paid,omitempty"`      // the paid partnership label, on Instagram
}

// Sent is exactly what went out. The post itself can still be edited for its other accounts.
type Sent struct {
	At      time.Time        `json:"at"`
	Text    string           `json:"text"`
	Media   []int64          `json:"media"`
	Alt     map[int64]string `json:"alt"`
	Comment string           `json:"comment"`
	Options Options          `json:"options"`
}

type Target struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url,omitempty"`
	// The first comment has its own result, so a comment that fails never makes a live post look unsent.
	Comment      string `json:"comment,omitempty"`
	CommentError string `json:"commentError,omitempty"`
	Sent         *Sent  `json:"sent,omitempty"`
	Checking     bool   `json:"checking,omitempty"` // Tapal is still finding out what happened
}

type Post struct {
	ID      int64             `json:"id"`
	Date    time.Time         `json:"date"`
	Status  string            `json:"status"`
	Acc     []string          `json:"acc"`
	Text    string            `json:"text"`
	Per     map[string]string `json:"per"` // own text, by account
	Media   []int64           `json:"media"`
	Alt     map[int64]string  `json:"alt"` // image descriptions, by media id
	Comment string            `json:"comment"`
	Idea    int64             `json:"idea,omitempty"`
	Options Options           `json:"options"`
	// Revision counts the edits. A save that names an older one is refused; 0 is not checked.
	Revision int64             `json:"revision"`
	Targets  map[string]Target `json:"targets"`
}
