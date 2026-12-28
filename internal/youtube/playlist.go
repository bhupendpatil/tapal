package youtube

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Playlists returns the user's own playlists by name.
// shortcut: the first 500, let the user search if a channel has more
func (a *App) Playlists(ctx context.Context) ([]post.Playlist, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	all, page := []post.Playlist{}, ""
	for range 10 {
		var got struct {
			Items []struct {
				ID      string
				Snippet struct{ Title string }
			}
			NextPageToken string
		}
		q := url.Values{"part": {"snippet"}, "mine": {"true"}, "maxResults": {"50"}}
		if page != "" {
			q.Set("pageToken", page)
		}
		if _, err := (Publisher{app: a}).call(ctx, "GET", "/youtube/v3/playlists?"+q.Encode(), nil, nil, &got); err != nil {
			return nil, err
		}
		for _, l := range got.Items {
			all = append(all, post.Playlist{ID: l.ID, Name: l.Snippet.Title})
		}
		if page = got.NextPageToken; page == "" {
			break
		}
	}
	slices.SortStableFunc(all, func(a, b post.Playlist) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return all, nil
}

var whyNotListed = map[string]string{
	"playlistNotFound":                      "that playlist is not there any more",
	"playlistContainsMaximumNumberOfVideos": "the playlist is full",
	"quotaExceeded":                         "your app has used up what YouTube allows in a day",
	"dailyLimitExceeded":                    "your app has used up what YouTube allows in a day",
}

// enlist puts a video that is out into the playlist. It returns what to tell the user if that did not work, and never
// an error, because the video is out either way.
func (p Publisher) enlist(ctx context.Context, list, id string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var err error
	var no answered
	for _, pause := range []time.Duration{0, 5 * time.Second, 20 * time.Second} {
		if pause > 0 && p.wait(ctx, pause) != nil {
			break
		}
		if err = p.addTo(ctx, list, id); err == nil {
			return ""
		}
		// A video that became visible a moment ago may not be known there yet.
		if errors.As(err, new(post.Rejected)) && !(errors.As(err, &no) && no.kind == "videoNotFound") {
			break
		}
	}
	var refused post.Rejected
	if !errors.As(err, &refused) {
		return "The video is out, but Tapal could not tell whether it is in your playlist. Look in YouTube Studio, and add it there if it is missing."
	}
	why := "YouTube did not take it there (" + refused.Reason + ")"
	if errors.As(err, &no) {
		why = cmp.Or(whyNotListed[no.kind], why)
	}
	return "The video is out, but it is not in your playlist, because " + why + ". You can add it to one in YouTube Studio."
}

// addTo looks first, because most playlists take the same video twice, and an earlier try may have worked without an answer.
func (p Publisher) addTo(ctx context.Context, list, id string) error {
	var got struct{ Items []struct{ ID string } }
	_, err := p.call(ctx, "GET", "/youtube/v3/playlistItems?"+url.Values{"part": {"id"}, "playlistId": {list}, "videoId": {id}}.Encode(), nil, nil, &got)
	var no answered
	if err != nil && !(errors.As(err, &no) && no.kind == "videoNotFound") {
		return err
	}
	if len(got.Items) > 0 {
		return nil
	}
	body, err := json.Marshal(map[string]any{"snippet": map[string]any{"playlistId": list, "resourceId": map[string]string{"kind": "youtube#video", "videoId": id}}})
	if err != nil {
		return err
	}
	_, err = p.call(ctx, "POST", "/youtube/v3/playlistItems?part=snippet", http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, bytes.NewReader(body), nil)
	if errors.As(err, &no) && no.kind == "videoAlreadyInPlaylist" {
		return nil
	}
	return err
}
