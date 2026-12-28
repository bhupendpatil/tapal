// Package post holds what a post is, and what every platform has to offer.
package post

import (
	"maps"
	"slices"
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
	Cover    int64  `json:"cover,omitempty"`    // media id of a video's cover, or of the picture of a link on LinkedIn
	Title    string `json:"title,omitempty"`    // of a video on YouTube, and of a PDF, carousel or link on LinkedIn
	Carousel bool   `json:"carousel,omitempty"` // photos become a PDF to swipe through, on LinkedIn
	Topic    string `json:"topic,omitempty"`    // on Threads
	// On LinkedIn. Connections is for profiles only: a Page has none.
	Connections bool   `json:"connections,omitempty"` // only they can see the post
	NoReposts   bool   `json:"noReposts,omitempty"`
	ReelsOnly   bool   `json:"reelsOnly,omitempty"`  // on Instagram: a Reel stays out of the feed
	AI          bool   `json:"ai,omitempty"`         // the AI label, on Instagram, Threads, X, Facebook and YouTube
	Replies     string `json:"replies,omitempty"`    // who can reply: following, mentioned, followers (Threads only) or verified (X only); empty is anyone
	Paid        bool   `json:"paid,omitempty"`       // the paid partnership label, on Instagram, X and YouTube
	Visible     string `json:"visible,omitempty"`    // on YouTube: unlisted or private; empty is public
	Kids        bool   `json:"kids,omitempty"`       // on YouTube: made for kids
	OnePicture  bool   `json:"onePicture,omitempty"` // on X by hand: the page joins the pictures, so the user pastes once
	Link        string `json:"link,omitempty"`       // shown as a preview, on Facebook and LinkedIn, only in a post without files
	Poll        *Poll  `json:"poll,omitempty"`       // on Threads and LinkedIn, only in a post without files
	// On Instagram, names without the @.
	Collaborators []string `json:"collaborators,omitempty"` // the post is theirs too, once they accept
	People        []string `json:"people,omitempty"`        // tagged in the picture or video
	Playlist      string   `json:"playlist,omitempty"`      // YouTube's id of the playlist that the video goes into
}

// Poll asks something. On Threads, the text of the post is the question, and it ends after a day.
type Poll struct {
	Question string   `json:"question,omitempty"` // on LinkedIn
	Choices  []string `json:"choices"`
	Days     int      `json:"days,omitempty"` // on LinkedIn: 1, 3, 7 or 14
}

// Stats is how a post did. What a platform does not tell is left out, so 0 always means none.
type Stats map[string]int64

// The names in Stats.
const (
	Views    = "views"
	Likes    = "likes" // all reactions
	Comments = "comments"
	Shares   = "shares" // also reposts and quotes
	Saves    = "saves"
)

// Playlist is one of the user's own on YouTube.
type Playlist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Sent is exactly what went out. The post itself can still be edited for its other accounts.
type Sent struct {
	At      time.Time        `json:"at"`
	Text    string           `json:"text"`
	Media   []int64          `json:"media"`
	Alt     map[int64]string `json:"alt"`
	Comment string           `json:"comment"`
	Options Options          `json:"options"`
	More    []Part           `json:"more,omitempty"` // the parts of a chain after the first, as far as they are out
}

// With adds the next part that went out. s is nil before the first.
func (s *Sent) With(part Part, alt map[int64]string, at time.Time, o Options) Sent {
	part.Media = append([]int64{}, part.Media...)
	out := Sent{At: at.UTC(), Text: part.Text, Media: part.Media, Alt: map[int64]string{}, Options: o}
	if s != nil {
		out = *s
		out.Alt, out.More = map[int64]string{}, append(slices.Clone(s.More), part)
		maps.Copy(out.Alt, s.Alt)
	}
	for _, m := range part.Media {
		if alt[m] != "" {
			out.Alt[m] = alt[m]
		}
	}
	return out
}

// Parts is what went out, in order.
func (s *Sent) Parts() []Part {
	if s == nil {
		return nil
	}
	return append([]Part{{s.Text, s.Media}}, s.More...)
}

// Part is one post of a chain.
type Part struct {
	Text  string  `json:"text"`
	Media []int64 `json:"media"`
}

// Chains says whether Tapal sends a post in several parts there, one by one. On X, only the user posts threads, by hand.
func Chains(platform string) bool { return platform == "th" }

type Target struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url,omitempty"`
	// The first comment has its own result, so a comment that fails never makes a live post look unsent.
	Comment      string `json:"comment,omitempty"`
	CommentError string `json:"commentError,omitempty"`
	// Before a chain has gone out completely, Sent holds the parts that are out. They are never sent again.
	Sent     *Sent `json:"sent,omitempty"`
	Checking bool  `json:"checking,omitempty"` // Tapal is still finding out what happened
	Hand     bool  `json:"hand,omitempty"`     // it waits for the user to post it
	// How the post did, and when Tapal last asked, in Unix milliseconds. Empty until the first answer.
	Stats   Stats `json:"stats,omitempty"`
	StatsAt int64 `json:"statsAt,omitempty"`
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
	More    []Part            `json:"more"` // the parts of a chain after the first, only for platforms that have chains
	Idea    int64             `json:"idea,omitempty"`
	Options Options           `json:"options"`
	// Revision counts the edits. A save that names an older one is refused; 0 is not checked.
	Revision int64             `json:"revision"`
	Targets  map[string]Target `json:"targets"`
}

// Parts is everything an account gets, in order: one part, or a chain.
func (p *Post) Parts(account, platform string) []Part {
	text, own := p.Per[account]
	if !own {
		text = p.Text
	}
	parts := []Part{{text, p.Media}}
	if Chains(platform) {
		parts = append(parts, p.More...)
	}
	return parts
}
