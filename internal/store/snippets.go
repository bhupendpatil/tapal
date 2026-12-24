package store

import (
	"database/sql"
	"errors"
)

// Snippet is a text the user keeps under a name, to put into posts.
type Snippet struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

func (s *Store) Snippets() ([]Snippet, error) {
	rows, err := s.DB.Query(`SELECT id, name, text FROM snippets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snippet{}
	for rows.Next() {
		var n Snippet
		if err := rows.Scan(&n.ID, &n.Name, &n.Text); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SaveSnippet adds a saved text, or changes the one with this ID.
func (s *Store) SaveSnippet(n Snippet) (id int64, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM snippets WHERE name = ? AND id <> ?)`, n.Name, n.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return ErrTaken
		}
		if n.ID == 0 {
			return tx.QueryRow(`INSERT INTO snippets (name, text) VALUES (?, ?) RETURNING id`, n.Name, n.Text).Scan(&id)
		}
		err := tx.QueryRow(`UPDATE snippets SET name = ?, text = ? WHERE id = ? RETURNING id`, n.Name, n.Text, n.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoSnippet
		}
		return err
	})
	return id, err
}

func (s *Store) DeleteSnippet(id int64) error {
	r, err := s.DB.Exec(`DELETE FROM snippets WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNoSnippet)
	}
	return nil
}
