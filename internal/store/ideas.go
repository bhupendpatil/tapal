package store

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/post"
)

// IdeaRow is a name that holds the posts made from one idea.
type IdeaRow struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Notes  string `json:"notes"`
	Source string `json:"source"` // the folder it was imported from
}

// AddIdea saves an idea with all its posts as drafts, or nothing at all.
func (s *Store) AddIdea(i IdeaRow, posts []*post.Post) (id int64, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		if err := tx.QueryRow(`INSERT INTO ideas (name, notes, source) VALUES (?, ?, ?) RETURNING id`, i.Name, i.Notes, i.Source).Scan(&id); err != nil {
			return err
		}
		for _, p := range posts {
			p.ID, p.Idea = 0, id
			if err := savePost(tx, p, true); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// Ideas returns the ideas that still have posts.
func (s *Store) Ideas() ([]IdeaRow, error) {
	rows, err := s.DB.Query(`SELECT id, name, notes, source FROM ideas WHERE id IN (SELECT idea_id FROM posts) ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IdeaRow{}
	for rows.Next() {
		var i IdeaRow
		if err := rows.Scan(&i.ID, &i.Name, &i.Notes, &i.Source); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// ideaName is the first line of the text, cut at a word.
func ideaName(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	name := ""
	for _, word := range strings.Fields(line) {
		if name != "" && utf8.RuneCountInString(name+word) >= 60 {
			return name + "…"
		}
		name = strings.TrimSpace(name + " " + word)
	}
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60]) + "…"
	}
	return cmp.Or(name, "Untitled idea")
}

func (s *Store) EditIdea(id int64, name, notes string) error {
	r, err := s.DB.Exec(`UPDATE ideas SET name = ?, notes = ? WHERE id = ? AND id IN (SELECT idea_id FROM posts)`, name, notes, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrStale)
	}
	return nil
}

// MoveIdea gives posts of one idea new times, all of them or none. Drafts stay drafts, and a
// missed post is scheduled again. Posts that went out or went wrong are not moved.
func (s *Store) MoveIdea(idea int64, to map[int64]time.Time, now time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		posts, err := readPosts(tx)
		if err != nil {
			return err
		}
		moved := 0
		for _, p := range posts {
			at, ok := to[p.ID]
			if !ok {
				continue
			}
			if p.Idea != idea || !slices.Contains([]string{Draft, Scheduled, Missed}, p.Status) {
				return ErrStale
			}
			if p.Status != Draft && at.Before(now) {
				return ErrPast
			}
			p.Date = at
			if err := savePost(tx, p, p.Status == Draft); err != nil {
				return err
			}
			moved++
		}
		if moved == 0 || moved != len(to) {
			return ErrStale
		}
		return nil
	})
}
