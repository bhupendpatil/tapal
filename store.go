package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"time"

	_ "modernc.org/sqlite"
)

// Target statuses. A post's own status is worked out from its targets.
const (
	draft      = "draft"
	scheduled  = "scheduled"
	publishing = "publishing"
	published  = "published"
	failed     = "failed"
	unknown    = "unknown"
	missed     = "missed"
)

var (
	errBusy     = errors.New("this post is being sent right now, so it cannot be changed")
	errCheck    = errors.New("check whether this post went out before changing it")
	errNoTarget = errors.New("pick at least one place to post that has not had this post yet")
	errNotFound = errors.New("this post no longer exists")
)

const schema = `
CREATE TABLE IF NOT EXISTS accounts (
	id TEXT PRIMARY KEY, platform TEXT NOT NULL, name TEXT NOT NULL,
	token BLOB, expires_at INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE IF NOT EXISTS posts (
	id INTEGER PRIMARY KEY AUTOINCREMENT, text TEXT NOT NULL, media TEXT NOT NULL,
	run_at INTEGER NOT NULL, draft INTEGER NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS posts_run_at ON posts (run_at);
CREATE TABLE IF NOT EXISTS targets (
	id INTEGER PRIMARY KEY, post_id INTEGER NOT NULL REFERENCES posts ON DELETE CASCADE,
	account_id TEXT NOT NULL REFERENCES accounts, text TEXT, status TEXT NOT NULL,
	error TEXT NOT NULL DEFAULT '', url TEXT NOT NULL DEFAULT '',
	tries INTEGER NOT NULL DEFAULT 0, next_try INTEGER NOT NULL DEFAULT 0,
	UNIQUE (post_id, account_id)
) STRICT;
CREATE INDEX IF NOT EXISTS targets_status ON targets (status);
CREATE TABLE IF NOT EXISTS sessions (hash TEXT PRIMARY KEY, expires_at INTEGER NOT NULL) STRICT;
CREATE TABLE IF NOT EXISTS media (
	id INTEGER PRIMARY KEY AUTOINCREMENT, file TEXT NOT NULL UNIQUE, name TEXT NOT NULL,
	kind TEXT NOT NULL, size INTEGER NOT NULL
) STRICT;`

type Target struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url,omitempty"`
}

type Post struct {
	ID      int64             `json:"id"`
	Date    time.Time         `json:"date"`
	Status  string            `json:"status"`
	Acc     []string          `json:"acc"`
	Text    string            `json:"text"`
	Per     map[string]string `json:"per"` // own text, by account
	Media   []int64           `json:"media"`
	Targets map[string]Target `json:"targets"`
}

type Store struct{ db *sql.DB }

func OpenStore(path string) (*Store, error) {
	p := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" {
		p = "/" + p
	}
	dsn := "file:" + (&url.URL{Path: p}).EscapedPath() +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer, so changes never interleave
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(f func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// SavePost creates the post, or replaces everything on it that has not gone out yet.
// Accounts that already have the post keep it and are never sent it again.
func (s *Store) SavePost(p *Post, asDraft bool) error {
	media, err := json.Marshal(append([]int64{}, p.Media...))
	if err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		id, done := p.ID, map[string]bool{}
		if id == 0 {
			r, err := tx.Exec(`INSERT INTO posts (text, media, run_at, draft) VALUES (?, ?, ?, ?)`, p.Text, string(media), p.Date.UnixMilli(), asDraft)
			if err != nil {
				return err
			}
			if id, err = r.LastInsertId(); err != nil {
				return err
			}
		} else {
			statuses, err := editable(tx, id)
			if err != nil {
				return err
			}
			for acc, st := range statuses {
				done[acc] = st == published
			}
			if _, err := tx.Exec(`UPDATE posts SET text = ?, media = ?, run_at = ?, draft = ? WHERE id = ?`, p.Text, string(media), p.Date.UnixMilli(), asDraft, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM targets WHERE post_id = ? AND status <> ?`, id, published); err != nil {
				return err
			}
		}
		added := 0
		for _, acc := range p.Acc {
			if done[acc] {
				continue
			}
			var own any
			if t, ok := p.Per[acc]; ok {
				own = t
			}
			if _, err := tx.Exec(`INSERT INTO targets (post_id, account_id, text, status) VALUES (?, ?, ?, ?)`, id, acc, own, scheduled); err != nil {
				return err
			}
			added++
		}
		if added == 0 && !asDraft {
			return errNoTarget
		}
		p.ID = id
		return nil
	})
}

// editable returns each account's status, or an error if the post must not be touched now.
func editable(tx *sql.Tx, id int64) (map[string]string, error) {
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM posts WHERE id = ?`, id).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errNotFound
	}
	rows, err := tx.Query(`SELECT account_id, status FROM targets WHERE post_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var acc, st string
		if err := rows.Scan(&acc, &st); err != nil {
			return nil, err
		}
		switch st {
		case publishing:
			return nil, errBusy
		case unknown:
			return nil, errCheck
		}
		out[acc] = st
	}
	return out, rows.Err()
}

func (s *Store) DeletePost(id int64) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := editable(tx, id); err != nil && !errors.Is(err, errCheck) {
			return err
		}
		_, err := tx.Exec(`DELETE FROM posts WHERE id = ?`, id)
		return err
	})
}

// Resolve records what the user found when they checked an unknown post.
// If it is not there, it becomes a draft, so nothing is sent until they schedule it again.
func (s *Store) Resolve(id int64, wasPosted bool) error {
	return s.tx(func(tx *sql.Tx) error {
		to := scheduled
		if wasPosted {
			to = published
		}
		r, err := tx.Exec(`UPDATE targets SET status = ?, error = '', tries = 0, next_try = 0 WHERE post_id = ? AND status = ?`, to, id, unknown)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, errNotFound)
		}
		if !wasPosted {
			_, err = tx.Exec(`UPDATE posts SET draft = 1 WHERE id = ?`, id)
		}
		return err
	})
}

func (s *Store) Posts() ([]*Post, error) {
	rows, err := s.db.Query(`SELECT p.id, p.text, p.media, p.run_at, p.draft, t.account_id, t.text, t.status, t.error, t.url
		FROM posts p LEFT JOIN targets t ON t.post_id = p.id ORDER BY p.run_at, p.id, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Post{}
	for rows.Next() {
		var id, runAt int64
		var text, media string
		var isDraft bool
		var acc, own, st, msg, link sql.NullString
		if err := rows.Scan(&id, &text, &media, &runAt, &isDraft, &acc, &own, &st, &msg, &link); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != id {
			p := &Post{ID: id, Date: time.UnixMilli(runAt).UTC(), Text: text, Acc: []string{}, Per: map[string]string{}, Targets: map[string]Target{}}
			if isDraft {
				p.Status = draft
			}
			if err := json.Unmarshal([]byte(media), &p.Media); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		if !acc.Valid {
			continue
		}
		p := out[len(out)-1]
		p.Acc = append(p.Acc, acc.String)
		p.Targets[acc.String] = Target{st.String, msg.String, link.String}
		if own.Valid {
			p.Per[acc.String] = own.String
		}
		if p.Status != draft {
			p.Status = worse(p.Status, st.String)
		}
	}
	return out, rows.Err()
}

// worse picks the status that most needs the user's attention.
func worse(a, b string) string {
	order := []string{"", published, scheduled, missed, failed, unknown, publishing}
	if slices.Index(order, a) > slices.Index(order, b) {
		return a
	}
	return b
}
