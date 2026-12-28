// Package store keeps posts, ideas, accounts and files in SQLite, and backs them up.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Target statuses. A post's own status is worked out from its targets.
const (
	Draft      = "draft"
	Scheduled  = "scheduled"
	Publishing = "publishing"
	Published  = "published"
	Failed     = "failed"
	Unknown    = "unknown"
	Missed     = "missed"
)

var (
	ErrSending   = errors.New("a post is being sent there right now: wait until it is out, then try again")
	ErrBusy      = errors.New("this post is being sent right now, so it cannot be changed")
	ErrCheck     = errors.New("check whether this post went out before changing it")
	ErrNoTarget  = errors.New("pick at least one place to post that has not had this post yet")
	ErrPosted    = errors.New("this post has already gone out, so it cannot be stopped")
	ErrNoComment = errors.New("Tapal cannot send this comment: add it on the platform yourself")
	ErrPartOut   = errors.New("the first parts of this chain are out, so they stay as they are: open the post again and change only the parts after them")
	ErrNoLink    = errors.New(NoLink)
	ErrNotFound  = errors.New("this post no longer exists")
	ErrOnly      = errors.New("this post goes to only one place, so it already is a separate version")
	ErrEdited    = errors.New("this post was changed in another window: copy what you need, then close and open it again")
	ErrStale     = errors.New("these posts have changed meanwhile: close this window and try again")
	ErrPast      = errors.New("on that day, the time of at least one post has already passed: pick a later day")
	ErrTaken     = errors.New("another saved text already has this name: pick a different one")
	ErrNoSnippet = errors.New("this saved text no longer exists")
	ErrSettled   = errors.New("this is already settled: close this window to see the result")
)

// NoLink is shown when a chain cannot go on.
const NoLink = "Tapal got no link to the last part of this chain, so it cannot add the rest. Add it on the platform yourself."

type Store struct{ DB *sql.DB }

// Open opens the database and brings it up to date.
func Open(path string) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func openDB(path string) (*sql.DB, error) {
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
	return db, nil
}

// UseMode ties the data to mock or real publishing, so pretend posts are never sent for real.
func (s *Store) UseMode(mode string) error {
	if _, err := s.DB.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('mode', ?)`, mode); err != nil {
		return err
	}
	var have string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = 'mode'`).Scan(&have); err != nil {
		return err
	}
	if have != mode {
		return fmt.Errorf("this data folder was used in %s mode and cannot be used in %s mode: set TAPAL_DATA_DIR to a new folder", have, mode)
	}
	return nil
}

// Zone returns the user's time zone, or nothing if they have not picked one.
func (s *Store) Zone() (zone string, err error) {
	err = s.DB.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = 'zone'), '')`).Scan(&zone)
	return zone, err
}

// SaveSettings keeps the time zone and the usual times by account. An account that is left out keeps its time.
func (s *Store) SaveSettings(zone string, usual map[string]string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('zone', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, zone); err != nil {
			return err
		}
		for acc, t := range usual {
			if _, err := tx.Exec(`UPDATE accounts SET usual = ? WHERE id = ?`, t, acc); err != nil {
				return err
			}
		}
		return nil
	})
}

// Reminders returns since when each kind is on, or 0 if it is off. What was due before then is not told.
func (s *Store) Reminders() (comments, notes int64, err error) {
	err = s.DB.QueryRow(`SELECT coalesce((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'remind_comments'), 0),
		coalesce((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'remind_notes'), 0)`).Scan(&comments, &notes)
	return comments, notes, err
}

// AI is what the user's AI app may do.
type AI struct {
	Hash   string // of its key, or empty
	Drafts bool   // it may only write drafts
	Used   int64  // when the key was last used, to the minute, or 0
}

func (s *Store) AI() (ai AI, err error) {
	err = s.DB.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = 'ai_key'), ''), EXISTS (SELECT 1 FROM settings WHERE key = 'ai_drafts'),
		coalesce((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'ai_used'), 0)`).Scan(&ai.Hash, &ai.Drafts, &ai.Used)
	return ai, err
}

// SetAIKey also forgets when the old key was used.
func (s *Store) SetAIKey(hash string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM settings WHERE key IN ('ai_key', 'ai_used')`); err != nil || hash == "" {
			return err
		}
		_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('ai_key', ?)`, hash)
		return err
	})
}

func (s *Store) SetAIDrafts(only bool) error {
	do := `DELETE FROM settings WHERE key = 'ai_drafts'`
	if only {
		do = `INSERT OR IGNORE INTO settings (key, value) VALUES ('ai_drafts', '1')`
	}
	_, err := s.DB.Exec(do)
	return err
}

func (s *Store) SetAIUsed(now time.Time) error {
	_, err := s.DB.Exec(`INSERT INTO settings (key, value) VALUES ('ai_used', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, fmt.Sprint(now.UnixMilli()))
	return err
}

// ByHand tells whether the user posts on X themselves. Once X is connected, Tapal does it.
func (s *Store) ByHand() (on bool, err error) { return byHand(s.DB) }

func byHand(db interface{ QueryRow(string, ...any) *sql.Row }) (on bool, err error) {
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM settings WHERE key = 'x_by_hand') AND EXISTS (SELECT 1 FROM accounts WHERE id = 'x' AND token IS NULL)`).Scan(&on)
	return on, err
}

// ThreadForX says whether a post has parts that no other place would send.
func (s *Store) ThreadForX(id int64) (yes bool, err error) {
	err = s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM posts WHERE id = ? AND more NOT IN ('', '[]')
		AND NOT EXISTS (SELECT 1 FROM targets t JOIN accounts a ON a.id = t.account_id WHERE t.post_id = posts.id AND a.platform = 'th'))`, id).Scan(&yes)
	return yes, err
}

// SetByHand also stops what waits for X when it is turned off, like disconnecting does.
func (s *Store) SetByHand(on bool) error {
	if on {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('x_by_hand', '1')`)
		return err
	}
	was, err := s.ByHand()
	if err != nil {
		return err
	}
	if was {
		if err := s.ForgetLogin("x"); err != nil {
			return err
		}
	}
	_, err = s.DB.Exec(`DELETE FROM settings WHERE key = 'x_by_hand'`)
	return err
}

// SetReminder turns "comments" or "notes" on or off.
func (s *Store) SetReminder(what string, on bool, now time.Time) error {
	if !on {
		_, err := s.DB.Exec(`DELETE FROM settings WHERE key = ?`, "remind_"+what)
		return err
	}
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`, "remind_"+what, fmt.Sprint(now.UnixMilli()))
	return err
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) tx(f func(*sql.Tx) error) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
