package web

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/bhupendpatil/tapal/internal/post"
)

// askStats asks how a post did right now, where that is possible, and answers with what is known then.
func (w *Web) askStats(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if w.AskNow != nil {
		if err := w.AskNow(r.Context(), id); err != nil {
			return err
		}
	}
	return w.reply(rw, id)
}

// playlists answers with the user's own on YouTube, to choose from.
func (w *Web) playlists(rw http.ResponseWriter, r *http.Request) error {
	app, ok := w.YouTube.(interface {
		Playlists(context.Context) ([]post.Playlist, error)
	})
	if ok {
		var err error
		if ok, err = w.isConnected("yt"); err != nil {
			return err
		}
	}
	if !ok {
		return userError{"Connect YouTube in Accounts first. Then you can choose a playlist."}
	}
	list, err := app.Playlists(r.Context())
	var no post.Rejected
	var later post.RetryLater
	switch {
	case errors.As(err, &no):
		return userError{no.Reason}
	case errors.As(err, &later):
		return userError{later.Reason}
	case err != nil:
		log.Printf("asking for the playlists: %v", post.WithoutURL(err))
		return userError{"YouTube did not send your playlists. Try again. Tapal's log has the details."}
	}
	return writeJSON(rw, map[string]any{"playlists": append([]post.Playlist{}, list...)})
}
