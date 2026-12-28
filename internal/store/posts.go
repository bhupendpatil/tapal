package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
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
const Attached = `(SELECT json_group_array(json_object('id', media_id, 'role', role, 'alt', alt, 'part', part) ORDER BY position) FROM post_media WHERE post_id = p.id)`

// ReadParts fills in the files, and the parts of a chain after the first, from the columns Attached and more.
func ReadParts(attached, more string, p *post.Post) error {
	var files []struct {
		ID        int64
		Role, Alt string
		Part      int
	}
	var texts []string
	if err := errors.Join(json.Unmarshal([]byte(attached), &files), json.Unmarshal([]byte(more), &texts)); err != nil {
		return err
	}
	p.Media, p.Alt, p.More = []int64{}, map[int64]string{}, []post.Part{}
	for _, t := range texts {
		p.More = append(p.More, post.Part{Text: t, Media: []int64{}})
	}
	for _, f := range files {
		switch {
		case f.Role == "cover":
			p.Options.Cover = f.ID
			continue
		case f.Part > len(p.More):
			return errors.New("a file belongs to a part that is not there")
		case f.Part > 0:
			part := &p.More[f.Part-1]
			part.Media = append(part.Media, f.ID)
		default:
			p.Media = append(p.Media, f.ID)
		}
		if f.Alt != "" {
			p.Alt[f.ID] = f.Alt
		}
	}
	return nil
}

func attach(tx *sql.Tx, id int64, p *post.Post) error {
	if _, err := tx.Exec(`DELETE FROM post_media WHERE post_id = ?`, id); err != nil {
		return err
	}
	add := `INSERT INTO post_media (post_id, role, position, media_id, alt, part) VALUES (?, ?, ?, ?, ?, ?)`
	n := 0 // counts through all parts
	for i, part := range append([]post.Part{{Media: p.Media}}, p.More...) {
		for _, m := range part.Media {
			if _, err := tx.Exec(add, id, "file", n, m, strings.TrimSpace(p.Alt[m]), i); err != nil {
				return err
			}
			n++
		}
	}
	if p.Options.Cover == 0 {
		return nil
	}
	_, err := tx.Exec(add, id, "cover", 0, p.Options.Cover, "", 0)
	return err
}

// keepsParts refuses a change to the parts of a chain that are already out, whoever asks for it.
// It also stops a window that was opened before the last part went out.
func keepsParts(tx *sql.Tx, id int64, p *post.Post, asDraft bool) error {
	old, err := findPost(tx, id)
	if err != nil {
		return err
	}
	for acc, t := range old.Targets {
		if t.Sent == nil || t.Status == Published {
			continue
		}
		if asDraft {
			return ErrPosted
		}
		var platform, last string
		if err := tx.QueryRow(`SELECT a.platform, t.remote_id FROM targets t JOIN accounts a ON a.id = t.account_id WHERE t.post_id = ? AND a.id = ?`, id, acc).Scan(&platform, &last); err != nil {
			return err
		}
		if last == "" {
			return ErrNoLink
		}
		out, now := t.Sent.Parts(), p.Parts(acc, platform)
		if !slices.Contains(p.Acc, acc) || len(now) <= len(out) {
			return ErrPartOut
		}
		for i := range out {
			if out[i].Text != now[i].Text || !slices.Equal(out[i].Media, now[i].Media) {
				return ErrPartOut
			}
		}
	}
	return nil
}

func savePost(tx *sql.Tx, p *post.Post, asDraft bool) error {
	o := p.Options
	o.Cover = 0 // kept with the other files
	options, err := json.Marshal(o)
	if err != nil {
		return err
	}
	texts := []string{}
	for _, part := range p.More {
		texts = append(texts, part.Text)
	}
	more, err := json.Marshal(texts)
	if err != nil {
		return err
	}
	id, done := p.ID, map[string]bool{}
	if id == 0 {
		r, err := tx.Exec(`INSERT INTO posts (text, comment, options, more, idea_id, run_at, draft) VALUES (?, ?, ?, ?, (SELECT id FROM ideas WHERE id = ?), ?, ?)`, p.Text, strings.TrimSpace(p.Comment), string(options), string(more), p.Idea, p.Date.UnixMilli(), asDraft)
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
		}
		// What is out stays out. The rest can still be stopped, if there is any.
		if asDraft && slices.Contains(slices.Collect(maps.Values(done)), true) && !slices.ContainsFunc(p.Acc, func(acc string) bool { return !done[acc] }) {
			return ErrPosted
		}
		if err := keepsParts(tx, id, p, asDraft); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE posts SET text = ?, comment = ?, options = ?, more = ?, idea_id = (SELECT id FROM ideas WHERE id = ?), run_at = ?, draft = ?, revision = revision + 1 WHERE id = ?`, p.Text, strings.TrimSpace(p.Comment), string(options), string(more), p.Idea, p.Date.UnixMilli(), asDraft, id); err != nil {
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
// A chain that stopped halfway can also be left like that, and a post for X by hand can be put there before its time, with the scheduler of X.
func (s *Store) Resolve(id int64, account string, wasPosted bool) error {
	return s.resolve(id, account, wasPosted, false)
}

// ResolveWithReply is Resolve for a post by hand that had its first reply inside.
func (s *Store) ResolveWithReply(id int64, account string, wasPosted bool) error {
	return s.resolve(id, account, wasPosted, true)
}

func (s *Store) resolve(id int64, account string, wasPosted, withReply bool) error {
	return s.tx(func(tx *sql.Tx) error {
		p, err := findPost(tx, id)
		if errors.Is(err, ErrNotFound) {
			return ErrSettled
		}
		if err != nil {
			return err
		}
		t := p.Targets[account]
		out := t.Sent.Parts()
		early := false
		if t.Status == Scheduled && wasPosted && account == "x" && p.Status != Draft {
			if early, err = byHand(tx); err != nil {
				return err
			}
		}
		if t.Status != Unknown && !early && !(wasPosted && len(out) > 0 && (t.Status == Failed || t.Status == Missed)) {
			return ErrSettled
		}
		var platform string
		var attempt int64
		if err := tx.QueryRow(`SELECT a.platform, t.attempt_at FROM targets t JOIN accounts a ON a.id = t.account_id WHERE t.post_id = ? AND a.id = ?`, id, account).Scan(&platform, &attempt); err != nil {
			return err
		}
		at := p.Date
		if attempt > 0 {
			at = time.UnixMilli(attempt)
		}
		parts, to, why := p.Parts(account, platform), Published, ""
		var video string // YouTube has the video before it is out, so its id is known
		if platform == "yt" && wasPosted {
			if err := tx.QueryRow(`SELECT coalesce(CASE WHEN json_valid(prep_state) THEN json_extract(prep_state, '$.id') END, '') FROM targets WHERE post_id = ? AND account_id = ?`, id, account).Scan(&video); err != nil {
				return err
			}
		}
		switch {
		case t.Status != Unknown && !early:
			why = fmt.Sprintf("Only the first %d of %d parts went out.", len(out), len(parts))
		case !wasPosted && t.Hand && len(p.Targets) > 1: // skipped: the post is for the other places only
			_, err := tx.Exec(`DELETE FROM targets WHERE post_id = ? AND account_id = ?`, id, account)
			return err
		case !wasPosted && t.Hand: // skipped: nothing went wrong, so it is a draft again
			if _, err := tx.Exec(`UPDATE posts SET draft = 1, revision = revision + 1 WHERE id = ?`, id); err != nil {
				return err
			}
			to = Scheduled
		case !wasPosted:
			to, why = Failed, "You checked, and it was not there."
		case len(out) < len(parts):
			sent := t.Sent.With(parts[len(out)], p.Alt, at, p.Options)
			if len(out)+1 < len(parts) {
				to, why = Failed, NoLink
			} else {
				sent.Comment = p.Comment
				if early || t.Hand { // the user posts a whole thread at once
					for _, part := range p.More {
						sent = sent.With(part, p.Alt, at, p.Options)
					}
				}
				if withReply && (early || t.Hand) && len(p.More) == 0 {
					sent.Text, sent.Comment = strings.TrimSpace(strings.TrimRight(sent.Text, " \t\n")+"\n\n"+strings.TrimSpace(p.Comment)), ""
				}
			}
			copy, err := json.Marshal(sent)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE targets SET sent = ?, remote_id = '', prep = '', prep_state = '' WHERE post_id = ? AND account_id = ?`, string(copy), id, account); err != nil {
				return err
			}
		}
		// The user knows, so no alert tells them again.
		if _, err := tx.Exec(`UPDATE targets SET status = ?, error = ?, tries = 0, next_try = 0, check_at = 0, alerted = ? || ' ' || comment_status WHERE post_id = ? AND account_id = ?`, to, why, to, id, account); err != nil {
			return err
		}
		if early && !withReply && strings.TrimSpace(p.Comment) != "" { // x.com cannot schedule the reply, so the user hears when the post is out
			_, err := tx.Exec(`UPDATE targets SET comment_status = ?, comment_error = '', next_try = ? WHERE post_id = ? AND account_id = ?`, Scheduled, p.Date.Add(time.Minute).UnixMilli(), id, account)
			return err
		}
		if video != "" {
			comment := ""
			if strings.TrimSpace(p.Comment) != "" && !p.Options.Kids && p.Options.Visible != "private" {
				comment = Scheduled
			}
			_, err := tx.Exec(`UPDATE targets SET url = ?, remote_id = ?, comment_status = ?, comment_error = '' WHERE post_id = ? AND account_id = ?`, "https://www.youtube.com/watch?v="+video, video, comment, id, account)
			return err
		}
		if to != Published || t.Status != Unknown || t.Hand { // by hand, the user adds the comment too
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
func (s *Store) SplitPost(id int64, account string, now time.Time) (int64, error) {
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
		if p.Targets[account].Sent != nil {
			return ErrPartOut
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
		var platform string
		if err := tx.QueryRow(`SELECT platform FROM accounts WHERE id = ?`, account).Scan(&platform); err != nil {
			return err
		}
		hand, err := byHand(tx)
		if err != nil {
			return err
		}
		if platform != "th" && !(platform == "x" && hand) {
			p.More = nil // it cannot send parts, and nobody would see them there
		}
		// The same goes for the original, which would fail on X if nobody else there takes the parts.
		if _, err := tx.Exec(`UPDATE posts SET more = '[]' WHERE id = ? AND NOT EXISTS (SELECT 1 FROM targets t JOIN accounts a ON a.id = t.account_id
			WHERE t.post_id = posts.id AND (a.platform = 'th' OR a.platform = 'x' AND ?))`, id, hand); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM post_media WHERE post_id = ? AND part > 0 AND EXISTS (SELECT 1 FROM posts WHERE id = post_id AND more = '[]')`, id); err != nil {
			return err
		}
		p.ID, p.Revision, p.Acc, p.Per = 0, 0, []string{account}, nil
		// One that failed, was missed or waits for another try is a draft, so splitting never sends anything.
		if err := savePost(tx, p, isDraft || statuses[account] != Scheduled || p.Date.Before(now)); err != nil {
			return err
		}
		made = p.ID
		return nil
	})
	return made, err
}

// Touch keeps the files of a post for another day, so that undoing a delete still finds them.
func (s *Store) Touch(mediaDir string, id int64) error {
	rows, err := s.DB.Query(`SELECT file FROM media WHERE gone = 0 AND id IN (SELECT media_id FROM post_media WHERE post_id = ?)`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	now := time.Now()
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return err
		}
		if err := os.Chtimes(filepath.Join(mediaDir, file), now, now); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return rows.Err()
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
	rows, err := db.Query(`SELECT p.id, p.text, ` + Attached + `, p.comment, p.options, p.more, p.revision, coalesce(p.idea_id, 0), p.run_at, p.draft, t.account_id, t.text, t.status, t.error, t.url, t.comment_status, t.comment_error, t.sent, t.check_at > 0, t.stats, t.stats_at
		FROM posts p LEFT JOIN targets t ON t.post_id = p.id ORDER BY p.run_at, p.id, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, drafts := []*post.Post{}, map[int64]bool{}
	for rows.Next() {
		var id, runAt, idea, revision int64
		var text, files, comment, options, more string
		var isDraft bool
		var acc, own, st, msg, link, cst, cmsg, sent, stats sql.NullString
		var checking sql.NullBool
		var statsAt sql.NullInt64
		if err := rows.Scan(&id, &text, &files, &comment, &options, &more, &revision, &idea, &runAt, &isDraft, &acc, &own, &st, &msg, &link, &cst, &cmsg, &sent, &checking, &stats, &statsAt); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != id {
			p := &post.Post{ID: id, Date: time.UnixMilli(runAt).UTC(), Text: text, Comment: comment, Idea: idea, Revision: revision, Acc: []string{}, Per: map[string]string{}, Targets: map[string]post.Target{}}
			if err := json.Unmarshal([]byte(options), &p.Options); err != nil {
				return nil, err
			}
			if err := ReadParts(files, more, p); err != nil {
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
		t := post.Target{Status: st.String, Error: msg.String, URL: link.String, Comment: cst.String, CommentError: cmsg.String, StatsAt: statsAt.Int64, Checking: checking.Bool && st.String == Unknown,
			Hand: st.String == Unknown && msg.String == post.ByHand{}.Error()}
		if sent.String != "" {
			if err := json.Unmarshal([]byte(sent.String), &t.Sent); err != nil {
				return nil, err
			}
		}
		if stats.String != "" {
			if err := json.Unmarshal([]byte(stats.String), &t.Stats); err != nil {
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
