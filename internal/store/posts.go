package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// SavePost creates the post, or replaces everything on it that has not gone out yet.
// Accounts that already have the post keep it and are never sent it again.
func (s *Store) SavePost(p *post.Post, asDraft bool) error {
	return s.tx(func(tx *sql.Tx) error { return savePost(tx, p, asDraft) })
}

// Attached lists the files of post p in one column, in order.
const Attached = `(SELECT json_group_array(json_object('id', media_id, 'role', role, 'alt', alt) ORDER BY position) FROM post_media WHERE post_id = p.id)`

func ReadAttached(column string, o *post.Options) (media []int64, alt map[int64]string, err error) {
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

func attach(tx *sql.Tx, post int64, p *post.Post) error {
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

func savePost(tx *sql.Tx, p *post.Post, asDraft bool) error {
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
			return ErrEdited
		}
		for acc, st := range statuses {
			done[acc] = st == Published
			if done[acc] && asDraft {
				return ErrPosted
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
				prep = '', prep_state = '', attempt_at = 0, check_at = 0, checks = 0`, id, acc, own, Scheduled); err != nil {
			return err
		}
		added++
	}
	if added == 0 && !asDraft {
		return ErrNoTarget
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
		return nil, ErrNotFound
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
		if comment == Publishing {
			return nil, ErrBusy
		}
		switch st {
		case Publishing:
			return nil, ErrBusy
		case Unknown:
			return nil, ErrCheck
		}
		out[acc] = st
	}
	return out, rows.Err()
}

func (s *Store) DeletePost(id int64) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := editable(tx, id); err != nil && !errors.Is(err, ErrCheck) {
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
		to, why := Failed, "You checked, and it was not there."
		if wasPosted {
			to, why = Published, ""
		}
		r, err := tx.Exec(`UPDATE targets SET status = ?, error = ?, tries = 0, next_try = 0, check_at = 0 WHERE post_id = ? AND account_id = ? AND status = ?`, to, why, id, account, Unknown)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, ErrSettled)
		}
		if !wasPosted {
			return nil
		}
		_, err = tx.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE post_id = ? AND account_id = ? AND remote_id = '' AND comment_status = ''
			AND (SELECT comment FROM posts WHERE id = post_id) <> ''`,
			Failed, "Tapal got no link to this post, so it cannot add the comment.", id, account)
		return err
	})
}

// ResolveComment settles a first comment that failed or got no clear answer:
// either it is there after all, or it is sent (again).
func (s *Store) ResolveComment(id int64, account string, isThere bool) error {
	q := `UPDATE targets SET comment_status = ?, comment_error = '', tries = 0, next_try = 0 WHERE post_id = ? AND account_id = ? AND comment_status IN (?, ?)`
	to := Published
	if !isThere {
		q, to = q+` AND remote_id <> ''`, Scheduled
	}
	r, err := s.DB.Exec(q, to, id, account, Failed, Unknown)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNoComment)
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
			return ErrNotFound
		case st == Published:
			return ErrPosted
		case len(statuses) < 2:
			return ErrOnly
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
		if _, err := tx.Exec(`UPDATE targets SET prep = '', prep_state = '' WHERE post_id = ? AND status = ?`, id, Scheduled); err != nil {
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
		if err := savePost(tx, p, isDraft || statuses[account] != Scheduled); err != nil {
			return err
		}
		made = p.ID
		return nil
	})
	return made, err
}

func findPost(tx *sql.Tx, id int64) (*post.Post, error) {
	posts, err := readPosts(tx)
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) Posts() ([]*post.Post, error) { return readPosts(s.DB) }

func readPosts(db interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]*post.Post, error) {
	rows, err := db.Query(`SELECT p.id, p.text, ` + Attached + `, p.comment, p.options, p.revision, coalesce(p.idea_id, 0), p.run_at, p.draft, t.account_id, t.text, t.status, t.error, t.url, t.comment_status, t.comment_error, t.sent, t.check_at > 0
		FROM posts p LEFT JOIN targets t ON t.post_id = p.id ORDER BY p.run_at, p.id, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, drafts := []*post.Post{}, map[int64]bool{}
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
			p := &post.Post{ID: id, Date: time.UnixMilli(runAt).UTC(), Text: text, Comment: comment, Idea: idea, Revision: revision, Acc: []string{}, Per: map[string]string{}, Targets: map[string]post.Target{}}
			if err := json.Unmarshal([]byte(options), &p.Options); err != nil {
				return nil, err
			}
			if p.Media, p.Alt, err = ReadAttached(files, &p.Options); err != nil {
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
		t := post.Target{Status: st.String, Error: msg.String, URL: link.String, Comment: cst.String, CommentError: cmsg.String, Checking: checking.Bool && st.String == Unknown}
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
		if drafts[p.ID] && (p.Status == "" || p.Status == Scheduled) {
			p.Status = Draft
		}
	}
	return out, rows.Err()
}

// worse picks the status that most needs the user's attention.
func worse(a, b string) string {
	order := []string{"", Published, Scheduled, Missed, Failed, Unknown, Publishing}
	if slices.Index(order, a) > slices.Index(order, b) {
		return a
	}
	return b
}
