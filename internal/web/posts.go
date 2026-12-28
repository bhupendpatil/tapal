package web

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

var playlistID = regexp.MustCompile(`^[\w-]{0,100}$`)

// tidy takes away what people type around names and choices.
func tidy(o *post.Options) {
	o.Link, o.Playlist = strings.TrimSpace(o.Link), strings.TrimSpace(o.Playlist)
	for _, names := range []*[]string{&o.Collaborators, &o.People} {
		for i, name := range *names {
			(*names)[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))
		}
		*names = slices.DeleteFunc(*names, func(name string) bool { return name == "" })
	}
	if o.Poll != nil {
		o.Poll.Question = strings.TrimSpace(o.Poll.Question)
		for i, c := range o.Poll.Choices {
			o.Poll.Choices[i] = strings.TrimSpace(c)
		}
	}
}

// check refuses anything that must not be saved, whichever way it arrived.
func (w *Web) check(p *post.Post, asDraft bool) error {
	tidy(&p.Options)
	size := len(p.Text)
	for _, t := range p.Per {
		size += len(t)
	}
	for _, part := range p.More {
		size += len(part.Text)
	}
	if len(p.More) >= maxParts {
		return userError{fmt.Sprintf("A chain can have at most %d parts.", maxParts)}
	}
	for _, t := range p.Alt {
		if utf8.RuneCountInString(t) > maxAlt {
			return userError{"An image description can have at most 1,000 characters."}
		}
	}
	if utf8.RuneCountInString(p.Comment) > maxComment {
		return userError{"A first comment can have at most 1,250 characters."}
	}
	now := time.Now()
	switch {
	case size > maxTextBytes:
		return userError{"This text is too long."}
	case !realDate(p.Date):
		return userError{"Pick a date and time."}
	case !asDraft && p.Date.Before(now):
		return userError{"That time has already passed. Pick a later one."}
	}
	if !asDraft {
		for _, acc := range p.Acc {
			text, own := p.Per[acc]
			if !own {
				text = p.Text
			}
			if strings.TrimSpace(text) == "" && len(p.Media) == 0 {
				return userError{"There is nothing to post yet."}
			}
		}
	}
	switch {
	case !slices.Contains([]string{"", "reel", "story"}, p.Options.Kind):
		return userError{"Pick a post, a Reel or a Story."}
	case !slices.Contains([]string{"", "unlisted", "private"}, p.Options.Visible):
		return userError{"Choose again who can see it on YouTube."}
	case utf8.RuneCountInString(p.Options.Title) > 400:
		return userError{"A title can have at most 400 characters."}
	case utf8.RuneCountInString(p.Options.Topic) > 50:
		return userError{"A Threads topic can have at most 50 characters."}
	case len(p.Options.Link) > 2000:
		return userError{"This web address is too long."}
	case !playlistID.MatchString(p.Options.Playlist):
		return userError{"Choose the YouTube playlist again."}
	case len(p.Options.Collaborators) > 20 || len(p.Options.People) > 50 || p.Options.Poll != nil && len(p.Options.Poll.Choices) > 10:
		return userError{"That is too many names or choices."}
	}
	files := slices.Clone(p.Media)
	for _, part := range p.More {
		files = append(files, part.Media...)
	}
	if len(files) > maxParts*20 {
		return userError{"That is too many files for one post."}
	}
	if p.Options.Cover != 0 {
		var kind string
		if err := w.Store.DB.QueryRow(`SELECT coalesce((SELECT kind FROM media WHERE id = ?), '')`, p.Options.Cover).Scan(&kind); err != nil {
			return err
		}
		if kind != "image" && kind != "" {
			return userError{"A cover has to be a picture."}
		}
		files = append(files, p.Options.Cover)
	}
	for _, id := range files {
		var n int
		if err := w.Store.DB.QueryRow(`SELECT count(*) FROM media WHERE id = ? AND gone = 0`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return userError{"One of the files is missing. Remove it and add it again."}
		}
	}
	if asDraft {
		return nil
	}
	return w.checkLimits(p)
}

func (w *Web) savePost(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		post.Post
		Draft bool `json:"draft"`
		Now   bool `json:"now"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	p := &in.Post
	if in.Now {
		p.Date = time.Now().Add(undoTime) // the server's clock, as the browser's may be wrong
	}
	if err := w.check(p, in.Draft); err != nil {
		return err
	}
	if err := w.Store.SavePost(p, in.Draft); err != nil {
		return err
	}
	return w.reply(rw, p.ID)
}

func (w *Web) splitPost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if id, err = w.Store.SplitPost(id, in.Account, time.Now()); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func realDate(d time.Time) bool { return d.Year() >= 2000 && d.Year() <= 2200 }

func (w *Web) deletePost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := w.Store.Touch(w.MediaDir, id); err != nil {
		log.Printf("keeping the files of a deleted post: %v", err)
	}
	if err := w.Store.DeletePost(id); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) resolveComment(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
		There   *bool  `json:"there"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.There == nil {
		return userError{"Say whether the comment is there."}
	}
	if err := w.Store.ResolveComment(id, in.Account, *in.There); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) resolvePost(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Account string `json:"account"`
		Posted  *bool  `json:"posted"`
		Reply   bool   `json:"reply"` // on X by hand, the first reply went out inside the post
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.Posted == nil {
		return userError{"Say whether the post is there."}
	}
	settle := w.Store.Resolve
	if in.Reply {
		settle = w.Store.ResolveWithReply
	}
	if err := settle(id, in.Account, *in.Posted); err != nil {
		return err
	}
	return w.reply(rw, id)
}

// maxParts is Tapal's own limit. Threads names none.
const maxParts = 25

// checkLimits asks every platform that has not had this post yet.
func (w *Web) checkLimits(p *post.Post) error {
	picked, err := json.Marshal(p.Acc)
	if err != nil {
		return err
	}
	accounts := string(picked)
	for _, acc := range p.Acc {
		var platform string
		if err := w.Store.DB.QueryRow(`SELECT coalesce((SELECT platform FROM accounts WHERE id = ?
			AND id NOT IN (SELECT account_id FROM targets WHERE post_id = ? AND status = ?)), '')`, acc, p.ID, store.Published).Scan(&platform); err != nil {
			return err
		}
		var cost int64 // on X
		fetched := false
		parts, hand := p.Parts(acc, platform), false
		if platform == "x" {
			var err error
			if hand, err = w.Store.ByHand(); err != nil {
				return err
			}
			if hand {
				parts = append(parts, p.More...)
			} else if len(p.More) > 0 {
				var threads bool
				if err := w.Store.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM accounts WHERE platform = 'th' AND (id IN (SELECT value FROM json_each(?)) OR id IN (SELECT account_id FROM targets WHERE post_id = ? AND status = ?)))`,
					accounts, p.ID, store.Published).Scan(&threads); err != nil {
					return err
				}
				if !threads {
					return userError{"Tapal posts threads on X only by hand. Remove the other parts, or pick Threads as well."}
				}
			}
		}
		for i, part := range parts {
			files, err := w.Store.Files(w.MediaDir, part.Media)
			if err != nil {
				return err
			}
			q, where := *p, ""
			if i > 0 {
				q.Options.Poll = nil // it belongs to the first part
				q.Comment, where = "", fmt.Sprintf("Part %d: ", i+1)
				if strings.TrimSpace(part.Text) == "" && len(files) == 0 {
					return userError{fmt.Sprintf("Part %d is empty. Write something, or remove it.", i+1)}
				}
			}
			if why := media.Problem(platform, &q, part.Text, files); why != "" {
				return userError{where + why}
			}
			if platform == "x" && !hand && (media.Cashtags(part.Text) > 1 || media.Cashtags(q.Comment) > 1) {
				return userError{where + "X lets apps send at most one cashtag, such as $ABC, in a post or reply."}
			}
			fetched = fetched || needsAddress(platform, p.Options, files)
			alts := 0
			for _, f := range files {
				if f.Kind == "image" && strings.TrimSpace(p.Alt[f.ID]) != "" {
					alts++
				}
			}
			cost += media.XCost(part.Text, q.Comment, len(files), alts)
		}
		if !w.Live || platform == "" {
			continue
		}
		if hand {
			continue // no login, and no costs
		}
		var expires int64
		if err := w.Store.DB.QueryRow(`SELECT expires_at FROM accounts WHERE id = ?`, acc).Scan(&expires); err != nil {
			return err
		}
		if expires == 0 {
			return userError{media.Platforms[platform].Name + " is not connected, so this cannot go out there. Leave it out for now."}
		}
		if expires < time.Now().UnixMilli() {
			return userError{"Your " + media.Platforms[platform].Name + " login has ended. Connect again in Accounts first."}
		}
		if fetched && w.Links == nil {
			name := media.Platforms[platform].Name
			return userError{name + " fetches these files from a public address, and that is not set up yet. The guide shows how. Until then, leave " + name + " out."}
		}
		if platform != "x" {
			continue
		}
		// What is already spent does not matter here: the post may be for another month.
		if _, limit, err := w.Store.Costs(time.Now()); err != nil {
			return err
		} else if cost > limit {
			return userError{fmt.Sprintf("X would charge about %s for this, and your limit is %s for a whole month. Raise it in Settings, or leave X out.", media.Dollars(cost), media.Dollars(limit))}
		}
	}
	return nil
}

// needsAddress tells whether the platform fetches one of the files itself. Prepare in the meta package shares the same ones.
func needsAddress(platform string, o post.Options, files []post.File) bool {
	switch {
	case platform == "th":
		return len(files) > 0
	case platform != "ig":
		return false
	case len(files) == 1 && files[0].Kind == "video":
		if o.Kind == "story" {
			return len(o.People) > 0
		}
		return o.ReelsOnly || o.Paid || o.Cover != 0
	}
	return len(o.People) > 0 || slices.ContainsFunc(files, func(f post.File) bool { return f.Kind == "image" })
}
