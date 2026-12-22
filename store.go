package main

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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

// Each entry runs once, in order, on databases that do not have it yet. Only ever add to the end.
var migrations = []string{
	`ALTER TABLE posts ADD COLUMN alt TEXT NOT NULL DEFAULT '{}'`,
	`ALTER TABLE posts ADD COLUMN comment TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN remote_id TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN comment_status TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN comment_error TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE targets ADD COLUMN sent TEXT NOT NULL DEFAULT '';
	CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT`,
	`CREATE TABLE ideas (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, notes TEXT NOT NULL, source TEXT NOT NULL) STRICT;
	ALTER TABLE posts ADD COLUMN idea_id INTEGER REFERENCES ideas ON DELETE SET NULL;
	ALTER TABLE posts ADD COLUMN options TEXT NOT NULL DEFAULT '{}'`,
	`CREATE TABLE post_media (
		post_id INTEGER NOT NULL REFERENCES posts ON DELETE CASCADE, role TEXT NOT NULL CHECK (role IN ('file', 'cover')),
		position INTEGER NOT NULL, media_id INTEGER NOT NULL REFERENCES media, alt TEXT NOT NULL,
		PRIMARY KEY (post_id, role, position)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX post_media_media ON post_media (media_id);
	INSERT INTO post_media (post_id, role, position, media_id, alt)
		SELECT p.id, 'file', j.key, m.id, coalesce((SELECT a.value FROM json_each(p.alt) a WHERE a.key = CAST(j.value AS TEXT)), '')
		FROM posts p, json_each(p.media) j JOIN media m ON m.id = j.value;
	INSERT INTO post_media (post_id, role, position, media_id, alt)
		SELECT p.id, 'cover', 0, m.id, '' FROM posts p JOIN media m ON m.id = json_extract(p.options, '$.cover');
	UPDATE posts SET options = json_remove(options, '$.cover');
	ALTER TABLE posts DROP COLUMN media;
	ALTER TABLE posts DROP COLUMN alt;
	ALTER TABLE posts ADD COLUMN revision INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE targets ADD COLUMN prep TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN prep_state TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN prep_revision INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE targets ADD COLUMN attempt_at INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE targets ADD COLUMN check_at INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE targets ADD COLUMN checks INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE accounts ADD COLUMN usual TEXT NOT NULL DEFAULT ''`, // the usual time to post, such as 19:30
}

// Options only matter on the platforms that have them.
type Options struct {
	Kind     string `json:"kind,omitempty"`     // reel or story, on Facebook and Instagram
	Cover    int64  `json:"cover,omitempty"`    // media id of a video's cover
	Title    string `json:"title,omitempty"`    // of a PDF or carousel, on LinkedIn
	Carousel bool   `json:"carousel,omitempty"` // photos become a PDF to swipe through, on LinkedIn
	Topic    string `json:"topic,omitempty"`    // on Threads
}

// IdeaRow is a name that holds the posts made from one idea.
type IdeaRow struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Notes  string `json:"notes"`
	Source string `json:"source"` // the folder it was imported from
}

// Sent is exactly what went out. The post itself can still be edited for its other accounts.
type Sent struct {
	At      time.Time        `json:"at"`
	Text    string           `json:"text"`
	Media   []int64          `json:"media"`
	Alt     map[int64]string `json:"alt"`
	Comment string           `json:"comment"`
	Options Options          `json:"options"`
}

type Target struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url,omitempty"`
	// The first comment has its own result, so a comment that fails never makes a live post look unsent.
	Comment      string `json:"comment,omitempty"`
	CommentError string `json:"commentError,omitempty"`
	Sent         *Sent  `json:"sent,omitempty"`
	Checking     bool   `json:"checking,omitempty"` // Tapal is still finding out what happened
}

type Post struct {
	ID      int64             `json:"id"`
	Date    time.Time         `json:"date"`
	Status  string            `json:"status"`
	Acc     []string          `json:"acc"`
	Text    string            `json:"text"`
	Per     map[string]string `json:"per"` // own text, by account
	Media   []int64           `json:"media"`
	Alt     map[int64]string  `json:"alt"` // image descriptions, by media id
	Comment string            `json:"comment"`
	Idea    int64             `json:"idea,omitempty"`
	Options Options           `json:"options"`
	// Revision counts the edits. A save that names an older one is refused; 0 is not checked.
	Revision int64             `json:"revision"`
	Targets  map[string]Target `json:"targets"`
}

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

func (s *Store) migrate() error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(schema); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(`PRAGMA user_version`).Scan(&have); err != nil {
			return err
		}
		if have > len(migrations) {
			return errors.New("this data was saved by a newer Tapal: update Tapal to open it")
		}
		for _, m := range migrations[have:] {
			if _, err := tx.Exec(m); err != nil {
				return err
			}
		}
		_, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)))
		return err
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

// SavePost creates the post, or replaces everything on it that has not gone out yet.
// Accounts that already have the post keep it and are never sent it again.
func (s *Store) SavePost(p *Post, asDraft bool) error {
	return s.tx(func(tx *sql.Tx) error { return savePost(tx, p, asDraft) })
}

// AddIdea saves an idea with all its posts as drafts, or nothing at all.
func (s *Store) AddIdea(i IdeaRow, posts []*Post) (id int64, err error) {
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
	rows, err := s.db.Query(`SELECT id, name, notes, source FROM ideas WHERE id IN (SELECT idea_id FROM posts) ORDER BY id`)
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

// attached lists the files of post p in one column, in order.
const attached = `(SELECT json_group_array(json_object('id', media_id, 'role', role, 'alt', alt) ORDER BY position) FROM post_media WHERE post_id = p.id)`

func readAttached(column string, o *Options) (media []int64, alt map[int64]string, err error) {
	var files []struct {
		ID        int64
		Role, Alt string
	}
	media, alt = []int64{}, map[int64]string{}
	err = json.Unmarshal([]byte(column), &files)
	for _, f := range files {
		if f.Role == "cover" {
			o.Cover = f.ID
			continue
		}
		media = append(media, f.ID)
		if f.Alt != "" {
			alt[f.ID] = f.Alt
		}
	}
	return media, alt, err
}

func attach(tx *sql.Tx, post int64, p *Post) error {
	if _, err := tx.Exec(`DELETE FROM post_media WHERE post_id = ?`, post); err != nil {
		return err
	}
	add := `INSERT INTO post_media (post_id, role, position, media_id, alt) VALUES (?, ?, ?, ?, ?)`
	for i, m := range p.Media {
		if _, err := tx.Exec(add, post, "file", i, m, strings.TrimSpace(p.Alt[m])); err != nil {
			return err
		}
	}
	if p.Options.Cover == 0 {
		return nil
	}
	_, err := tx.Exec(add, post, "cover", 0, p.Options.Cover, "")
	return err
}

func savePost(tx *sql.Tx, p *Post, asDraft bool) error {
	o := p.Options
	o.Cover = 0 // kept with the other files
	options, err := json.Marshal(o)
	if err != nil {
		return err
	}
	id, done := p.ID, map[string]bool{}
	if id == 0 {
		r, err := tx.Exec(`INSERT INTO posts (text, comment, options, idea_id, run_at, draft) VALUES (?, ?, ?, (SELECT id FROM ideas WHERE id = ?), ?, ?)`, p.Text, strings.TrimSpace(p.Comment), string(options), p.Idea, p.Date.UnixMilli(), asDraft)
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
		var revision int64
		if err := tx.QueryRow(`SELECT revision FROM posts WHERE id = ?`, id).Scan(&revision); err != nil {
			return err
		}
		if p.Revision != 0 && p.Revision != revision {
			return errEdited
		}
		for acc, st := range statuses {
			done[acc] = st == published
			if done[acc] && asDraft {
				return errPosted
			}
		}
		if _, err := tx.Exec(`UPDATE posts SET text = ?, comment = ?, options = ?, idea_id = (SELECT id FROM ideas WHERE id = ?), run_at = ?, draft = ?, revision = revision + 1 WHERE id = ?`, p.Text, strings.TrimSpace(p.Comment), string(options), p.Idea, p.Date.UnixMilli(), asDraft, id); err != nil {
			return err
		}
		for acc := range statuses {
			if done[acc] || slices.Contains(p.Acc, acc) {
				continue
			}
			if _, err := tx.Exec(`DELETE FROM targets WHERE post_id = ? AND account_id = ?`, id, acc); err != nil {
				return err
			}
		}
	}
	if err := attach(tx, id, p); err != nil {
		return err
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
		if _, err := tx.Exec(`INSERT INTO targets (post_id, account_id, text, status) VALUES (?, ?, ?, ?)
			ON CONFLICT (post_id, account_id) DO UPDATE SET text = excluded.text, status = excluded.status, error = '', tries = 0, next_try = 0,
				prep = '', prep_state = '', attempt_at = 0, check_at = 0, checks = 0`, id, acc, own, scheduled); err != nil {
			return err
		}
		added++
	}
	if added == 0 && !asDraft {
		return errNoTarget
	}
	p.ID = id
	return nil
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
	rows, err := tx.Query(`SELECT account_id, status, comment_status FROM targets WHERE post_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var acc, st, comment string
		if err := rows.Scan(&acc, &st, &comment); err != nil {
			return nil, err
		}
		if comment == publishing {
			return nil, errBusy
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

// Resolve records what the user found when they checked one account of an unknown post.
// If it is not there, it counts as failed, so nothing is sent until they schedule it again.
func (s *Store) Resolve(id int64, account string, wasPosted bool) error {
	return s.tx(func(tx *sql.Tx) error {
		to, why := failed, "You checked, and it was not there."
		if wasPosted {
			to, why = published, ""
		}
		r, err := tx.Exec(`UPDATE targets SET status = ?, error = ?, tries = 0, next_try = 0, check_at = 0 WHERE post_id = ? AND account_id = ? AND status = ?`, to, why, id, account, unknown)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, errSettled)
		}
		if !wasPosted {
			return nil
		}
		_, err = tx.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE post_id = ? AND account_id = ? AND remote_id = '' AND comment_status = ''
			AND (SELECT comment FROM posts WHERE id = post_id) <> ''`,
			failed, "Tapal got no link to this post, so it cannot add the comment.", id, account)
		return err
	})
}

// ResolveComment settles a first comment that failed or got no clear answer:
// either it is there after all, or it is sent (again).
func (s *Store) ResolveComment(id int64, account string, isThere bool) error {
	q := `UPDATE targets SET comment_status = ?, comment_error = '', tries = 0, next_try = 0 WHERE post_id = ? AND account_id = ? AND comment_status IN (?, ?)`
	to := published
	if !isThere {
		q, to = q+` AND remote_id <> ''`, scheduled
	}
	r, err := s.db.Exec(q, to, id, account, failed, unknown)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errNoComment)
	}
	return nil
}

// SplitPost gives one account its own copy of the post, in the same idea, and takes it off the
// original. Nothing else about the original changes. It returns the copy's id.
func (s *Store) SplitPost(id int64, account string) (int64, error) {
	var made int64
	err := s.tx(func(tx *sql.Tx) error {
		statuses, err := editable(tx, id)
		if err != nil {
			return err
		}
		switch st, ok := statuses[account]; {
		case !ok:
			return errNotFound
		case st == published:
			return errPosted
		case len(statuses) < 2:
			return errOnly
		}
		p, err := findPost(tx, id)
		if err != nil {
			return err
		}
		if p.Idea == 0 {
			if err := tx.QueryRow(`INSERT INTO ideas (name, notes, source) VALUES (?, '', '') RETURNING id`, ideaName(p.Text)).Scan(&p.Idea); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE posts SET idea_id = ? WHERE id = ?`, p.Idea, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM targets WHERE post_id = ? AND account_id = ?`, id, account); err != nil {
			return err
		}
		// The original has changed too: a window that still shows this account must not add it again.
		if _, err := tx.Exec(`UPDATE posts SET revision = revision + 1 WHERE id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE targets SET prep = '', prep_state = '' WHERE post_id = ? AND status = ?`, id, scheduled); err != nil {
			return err
		}
		if own, ok := p.Per[account]; ok {
			p.Text = own
		}
		var isDraft bool
		if err := tx.QueryRow(`SELECT draft FROM posts WHERE id = ?`, id).Scan(&isDraft); err != nil {
			return err
		}
		p.ID, p.Revision, p.Acc, p.Per = 0, 0, []string{account}, nil
		// One that failed or was missed waits as a draft, so splitting never sends anything.
		if err := savePost(tx, p, isDraft || statuses[account] != scheduled); err != nil {
			return err
		}
		made = p.ID
		return nil
	})
	return made, err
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
	r, err := s.db.Exec(`UPDATE ideas SET name = ?, notes = ? WHERE id = ? AND id IN (SELECT idea_id FROM posts)`, name, notes, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errStale)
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
			if p.Idea != idea || !slices.Contains([]string{draft, scheduled, missed}, p.Status) {
				return errStale
			}
			if p.Status != draft && at.Before(now) {
				return errPast
			}
			p.Date = at
			if err := savePost(tx, p, p.Status == draft); err != nil {
				return err
			}
			moved++
		}
		if moved == 0 || moved != len(to) {
			return errStale
		}
		return nil
	})
}

func findPost(tx *sql.Tx, id int64) (*Post, error) {
	posts, err := readPosts(tx)
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, errNotFound
}

func (s *Store) Posts() ([]*Post, error) { return readPosts(s.db) }

func readPosts(db interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]*Post, error) {
	rows, err := db.Query(`SELECT p.id, p.text, ` + attached + `, p.comment, p.options, p.revision, coalesce(p.idea_id, 0), p.run_at, p.draft, t.account_id, t.text, t.status, t.error, t.url, t.comment_status, t.comment_error, t.sent, t.check_at > 0
		FROM posts p LEFT JOIN targets t ON t.post_id = p.id ORDER BY p.run_at, p.id, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, drafts := []*Post{}, map[int64]bool{}
	for rows.Next() {
		var id, runAt, idea, revision int64
		var text, files, comment, options string
		var isDraft bool
		var acc, own, st, msg, link, cst, cmsg, sent sql.NullString
		var checking sql.NullBool
		if err := rows.Scan(&id, &text, &files, &comment, &options, &revision, &idea, &runAt, &isDraft, &acc, &own, &st, &msg, &link, &cst, &cmsg, &sent, &checking); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != id {
			p := &Post{ID: id, Date: time.UnixMilli(runAt).UTC(), Text: text, Comment: comment, Idea: idea, Revision: revision, Acc: []string{}, Per: map[string]string{}, Targets: map[string]Target{}}
			if err := json.Unmarshal([]byte(options), &p.Options); err != nil {
				return nil, err
			}
			if p.Media, p.Alt, err = readAttached(files, &p.Options); err != nil {
				return nil, err
			}
			out = append(out, p)
			drafts[id] = isDraft
		}
		if !acc.Valid {
			continue
		}
		p := out[len(out)-1]
		p.Acc = append(p.Acc, acc.String)
		t := Target{Status: st.String, Error: msg.String, URL: link.String, Comment: cst.String, CommentError: cmsg.String, Checking: checking.Bool && st.String == unknown}
		if sent.String != "" {
			if err := json.Unmarshal([]byte(sent.String), &t.Sent); err != nil {
				return nil, err
			}
		}
		p.Targets[acc.String] = t
		if own.Valid {
			p.Per[acc.String] = own.String
		}
		p.Status = worse(p.Status, st.String)
	}
	for _, p := range out {
		// Anything that already went wrong or went out must stay visible.
		if drafts[p.ID] && (p.Status == "" || p.Status == scheduled) {
			p.Status = draft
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
