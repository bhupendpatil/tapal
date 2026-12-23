package main

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// check refuses anything that must not be saved, whichever way it arrived.
func (w *Web) check(p *Post, asDraft bool) error {
	size := len(p.Text)
	for _, t := range p.Per {
		size += len(t)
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
	case utf8.RuneCountInString(p.Options.Title) > 400:
		return userError{"A title can have at most 400 characters."}
	case utf8.RuneCountInString(p.Options.Topic) > 50:
		return userError{"A Threads topic can have at most 50 characters."}
	}
	files := p.Media
	if p.Options.Cover != 0 {
		files = append(slices.Clone(files), p.Options.Cover)
	}
	for _, id := range files {
		var n int
		if err := w.store.db.QueryRow(`SELECT count(*) FROM media WHERE id = ?`, id).Scan(&n); err != nil {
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
		Post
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
	if err := w.store.SavePost(p, in.Draft); err != nil {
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
	if id, err = w.store.SplitPost(id, in.Account); err != nil {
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
	if err := w.store.DeletePost(id); err != nil {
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
	if err := w.store.ResolveComment(id, in.Account, *in.There); err != nil {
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
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if in.Posted == nil {
		return userError{"Say whether the post is there."}
	}
	if err := w.store.Resolve(id, in.Account, *in.Posted); err != nil {
		return err
	}
	return w.reply(rw, id)
}

// checkLimits asks every platform that has not had this post yet.
func (w *Web) checkLimits(p *Post) error {
	files, err := w.store.files(w.mediaDir, p.Media)
	if err != nil {
		return err
	}
	for _, acc := range p.Acc {
		var platform string
		if err := w.store.db.QueryRow(`SELECT coalesce((SELECT platform FROM accounts WHERE id = ?
			AND id NOT IN (SELECT account_id FROM targets WHERE post_id = ? AND status = ?)), '')`, acc, p.ID, published).Scan(&platform); err != nil {
			return err
		}
		text, own := p.Per[acc]
		if !own {
			text = p.Text
		}
		if why := problem(platform, p, text, files); why != "" {
			return userError{why}
		}
		if !w.live || platform == "" {
			continue
		}
		var expires int64
		if err := w.store.db.QueryRow(`SELECT expires_at FROM accounts WHERE id = ?`, acc).Scan(&expires); err != nil {
			return err
		}
		if expires == 0 {
			return userError{platforms[platform].name + " is not connected, so this cannot go out there. Leave it out for now."}
		}
		if expires < time.Now().UnixMilli() {
			return userError{"Your " + platforms[platform].name + " login has ended. Connect again in Settings first."}
		}
	}
	return nil
}
