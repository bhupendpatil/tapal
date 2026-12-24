package web

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/store"
)

// The page has the same limits, in saved.js.
const (
	maxSnippetName = 60
	maxSnippet     = 3000
)

func (w *Web) saveSnippet(rw http.ResponseWriter, r *http.Request) error {
	var in store.Snippet
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	in.Name, in.Text = strings.Join(strings.Fields(in.Name), " "), strings.TrimSpace(in.Text)
	switch {
	case in.Name == "":
		return userError{"Give this text a name."}
	case utf8.RuneCountInString(in.Name) > maxSnippetName:
		return userError{"A name can have at most 60 characters."}
	case in.Text == "":
		return userError{"There is no text to save yet."}
	case utf8.RuneCountInString(in.Text) > maxSnippet:
		return userError{"A saved text can have at most 3,000 characters."}
	}
	id, err := w.Store.SaveSnippet(in)
	if err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) deleteSnippet(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := w.Store.DeleteSnippet(id); err != nil {
		return err
	}
	return w.reply(rw, id)
}
