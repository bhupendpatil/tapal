package meta

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

var errNoResults = errors.New("there are no results yet") // Meta can be two days late

// older tells whether a post went out longer ago than this.
func older(j post.Job, than time.Duration) bool {
	return j.Sent != nil && time.Since(j.Sent.At) > than
}

const kept = 2 * 365 * 24 * time.Hour // how long Meta keeps results

// unread sorts the errors of asking for results.
func (a *App) unread(err error, permission string) error {
	var no refused
	if !errors.As(err, &no) {
		return err
	}
	switch c := no.code; {
	case c == 100: // the post is gone, or has no such results
		log.Printf("no results of a post: %v", err)
		return post.ErrNoStats
	case c == 10 && strings.Contains(strings.ToLower(no.reason), "not enough viewers"): // of a Story with fewer than 5
		return errNoResults
	case c == 3, c == 10, c >= 200 && c <= 299:
		return post.Rejected{Reason: a.name + " does not let Tapal see how your posts do. Make a new token that also has " + permission +
			", put it in .env, restart Tapal and connect again in Accounts. Your system user also needs full control of the Page. (" + no.reason + ")"}
	}
	return err
}

// insights asks for results by their names in Meta's list. A name without an answer is missing.
func (p Publisher) insights(ctx context.Context, login post.Login, path, metrics, permission string) (map[string]json.RawMessage, error) {
	q := url.Values{}
	if metrics != "" {
		q.Set("metric", metrics)
	}
	var got struct {
		Data []struct {
			Name   string
			Values []struct{ Value json.RawMessage }
		}
	}
	if err := p.call(ctx, login, "GET", path, q, &got); err != nil {
		return nil, p.app.unread(err, permission)
	}
	all := map[string]json.RawMessage{}
	for _, m := range got.Data {
		if len(m.Values) > 0 {
			all[strings.ToLower(m.Name)] = m.Values[0].Value
		}
	}
	return all, nil
}

// add counts a result in, if Meta gave one: a number, or numbers by type.
func add(out post.Stats, name string, value json.RawMessage) {
	var n *int64
	if json.Unmarshal(value, &n) == nil && n != nil {
		out[name] += *n
		return
	}
	var types map[string]int64
	if string(value) != "[]" && (json.Unmarshal(value, &types) != nil || types == nil) {
		return
	}
	out[name] += 0 // without any, Meta leaves out the types
	for _, n := range types {
		out[name] += n
	}
}

type total struct {
	Summary struct {
		Count *int64 `json:"total_count"`
	}
}

func (t total) add(out post.Stats, name string) {
	if t.Summary.Count != nil {
		out[name] = *t.Summary.Count
	}
}

// Stats tells how a post on the Page did. Views are only for Pages with 100 likes or more, so they can be missing.
func (p Publisher) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	if !numeric.MatchString(j.RemoteID) || older(j, kept) {
		return nil, post.ErrNoStats
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return nil, err
	}
	const permission = "read_insights"
	out, id := post.Stats{}, "/"+j.RemoteID
	if j.Options.Kind == "story" {
		// Meta's list of changes names this one; its page about Stories is gone, so there is nothing else to ask for.
		all, err := p.insights(ctx, login, id+"/insights", "STORY_MEDIA_VIEW", permission)
		if err != nil {
			return nil, err
		}
		add(out, post.Views, all["story_media_view"])
		return some(out)
	}

	ofPost := strings.Contains(j.RemoteID, "_") // a video has an id of its own
	fields := "comments.filter(stream).limit(0).summary(total_count)"
	if ofPost {
		fields += ",reactions.limit(0).summary(total_count),shares"
	}
	var got struct {
		Comments, Reactions total
		Shares              *struct{ Count int64 }
	}
	if err := p.call(ctx, login, "GET", id, url.Values{"fields": {fields}}, &got); err != nil {
		return nil, p.app.unread(err, "pages_read_engagement and pages_read_user_content")
	}
	got.Comments.add(out, post.Comments)
	got.Reactions.add(out, post.Likes)
	if got.Shares != nil {
		out[post.Shares] = got.Shares.Count
	}

	path, metrics := id+"/insights", "post_media_view"
	if !ofPost {
		path, metrics = id+"/video_insights", "" // all there are, because Facebook decides itself what is a Reel
	}
	all, err := p.insights(ctx, login, path, metrics, permission)
	if err != nil && !(errors.Is(err, post.ErrNoStats) && len(out) > 0) {
		return nil, err
	}
	add(out, post.Views, all["post_media_view"])
	if !ofPost {
		// A Reel has the first of each two, any other video the second.
		first := func(a, b string) json.RawMessage {
			if v, ok := all[a]; ok {
				return v
			}
			return all[b]
		}
		add(out, post.Views, first("fb_reels_total_plays", "total_video_views"))
		add(out, post.Likes, first("post_video_likes_by_reaction_type", "total_video_reactions_by_type_total"))
		var actions map[string]int64
		json.Unmarshal(first("post_video_social_actions", "total_video_stories_by_action_type"), &actions) // without it, shares stay unknown
		for name, n := range actions {
			if strings.EqualFold(name, "share") {
				out[post.Shares] = n
			}
		}
	}
	return some(out)
}

func some(out post.Stats) (post.Stats, error) {
	if len(out) == 0 {
		return nil, errNoResults
	}
	return out, nil
}

// Stats tells how a post on Instagram did, without what ads added.
func (p InstagramPublisher) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	story := j.Options.Kind == "story"
	life, metrics := kept, "views,likes,comments,shares,reposts,saved"
	if story { // it has replies too, but Instagram says 0 in Europe and Japan whatever the truth is
		life, metrics = 24*time.Hour, "views,shares,reposts"
	}
	if !numeric.MatchString(j.RemoteID) || older(j, life) {
		return nil, post.ErrNoStats
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return nil, err
	}
	all, err := p.insights(ctx, login, "/"+j.RemoteID+"/insights", metrics, "instagram_manage_insights")
	if err != nil {
		return nil, err
	}
	out := post.Stats{}
	for from, to := range map[string]string{"views": post.Views, "likes": post.Likes, "comments": post.Comments, "shares": post.Shares, "reposts": post.Shares, "saved": post.Saves} {
		add(out, to, all[from])
	}
	return some(out)
}
