package web

import (
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/bhupendpatil/tapal/internal/folder"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// readFolder says what an idea's folder holds. The browser sends the names of all files,
// and the words of the .md files. Nothing is saved.
func (w *Web) readFolder(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		Zone  string            `json:"zone"`
		Files map[string]string `json:"files"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	loc, err := time.LoadLocation(in.Zone)
	if err != nil {
		return userError{"Tapal does not know this computer's time zone."}
	}
	fsys, folders := fstest.MapFS{}, map[string]bool{}
	for name, words := range in.Files {
		folder, _, ok := strings.Cut(name, "/")
		if !ok || !fs.ValidPath(name) {
			return userError{"Tapal could not read that folder."}
		}
		fsys[name], folders[folder] = &fstest.MapFile{Data: []byte(words)}, true
	}
	out := struct {
		Ideas    []*folder.Idea `json:"ideas"`
		Problems []string       `json:"problems"`
	}{[]*folder.Idea{}, []string{}}
	for _, f := range slices.Sorted(maps.Keys(folders)) {
		if idea, err := folder.ReadIdea(fsys, f, loc); err != nil {
			out.Problems = append(out.Problems, err.Error())
		} else {
			out.Ideas = append(out.Ideas, idea)
		}
	}
	return writeJSON(rw, out)
}

func (w *Web) addIdea(rw http.ResponseWriter, r *http.Request) error {
	var in struct {
		store.IdeaRow
		Posts []*post.Post `json:"posts"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" || len(in.Name)+len(in.Notes) > maxTextBytes || len(in.Posts) == 0 {
		return userError{"This idea has no name or no posts, or its notes are too long."}
	}
	for _, p := range in.Posts {
		if p == nil {
			return userError{"Tapal could not read that request."}
		}
		if err := w.check(p, true); err != nil {
			return err
		}
	}
	id, err := w.Store.AddIdea(in.IdeaRow, in.Posts)
	if err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) editIdea(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in store.IdeaRow
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		return userError{"Give this idea a name."}
	case len(in.Name)+len(in.Notes) > maxTextBytes:
		return userError{"These notes are too long."}
	}
	if err := w.Store.EditIdea(id, in.Name, strings.TrimSpace(in.Notes)); err != nil {
		return err
	}
	return w.reply(rw, id)
}

func (w *Web) moveIdea(rw http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	// The browser works out the times, because it knows the user's time zone.
	var in struct {
		Dates map[int64]time.Time `json:"dates"`
	}
	if err := readJSON(rw, r, &in); err != nil {
		return err
	}
	for _, d := range in.Dates {
		if !realDate(d) {
			return userError{"Pick a date and time."}
		}
	}
	if err := w.Store.MoveIdea(id, in.Dates, time.Now()); err != nil {
		return err
	}
	return w.reply(rw, id)
}
