package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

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
	errBusy      = errors.New("this post is being sent right now, so it cannot be changed")
	errCheck     = errors.New("check whether this post went out before changing it")
	errNoTarget  = errors.New("pick at least one place to post that has not had this post yet")
	errPosted    = errors.New("this post has already gone out, so it cannot be stopped")
	errNoComment = errors.New("Tapal cannot send this comment: add it on the platform yourself")
	errNotFound  = errors.New("this post no longer exists")
	errOnly      = errors.New("this post goes to only one place, so it already is a separate version")
	errEdited    = errors.New("this post was changed in another window: copy what you need, then close and open it again")
	errStale     = errors.New("these posts have changed meanwhile: close this window and try again")
	errPast      = errors.New("on that day, the time of at least one post has already passed: pick a later day")
	errSettled   = errors.New("this is already settled: close this window to see the result")
)

type Store struct{ db *sql.DB }

// OpenStore opens the database and brings it up to date.
func OpenStore(path string) (*Store, error) {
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
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('mode', ?)`, mode); err != nil {
		return err
	}
	var have string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'mode'`).Scan(&have); err != nil {
		return err
	}
	if have != mode {
		return fmt.Errorf("this data folder was used in %s mode and cannot be used in %s mode: set TAPAL_DATA_DIR to a new folder", have, mode)
	}
	return nil
}

// Zone returns the user's time zone, or nothing if they have not picked one.
func (s *Store) Zone() (zone string, err error) {
	err = s.db.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = 'zone'), '')`).Scan(&zone)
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
