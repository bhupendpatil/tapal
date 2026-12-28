package store

import (
	"database/sql"
	"errors"
	"fmt"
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
	`ALTER TABLE accounts ADD COLUMN usual TEXT NOT NULL DEFAULT ''`,     // the usual time to post, such as 19:30
	`ALTER TABLE accounts ADD COLUMN remote_id TEXT NOT NULL DEFAULT ''`, // the platform's id of the connected person or Page
	`ALTER TABLE targets ADD COLUMN alerted TEXT NOT NULL DEFAULT '';
	ALTER TABLE accounts ADD COLUMN alerted TEXT NOT NULL DEFAULT ''`, // what the last alert said, so nothing is told twice
	`ALTER TABLE posts ADD COLUMN more TEXT NOT NULL DEFAULT '[]';
	ALTER TABLE post_media ADD COLUMN part INTEGER NOT NULL DEFAULT 0`, // the texts of a chain after the first part, and where each file belongs
	`CREATE TABLE costs (id INTEGER PRIMARY KEY, at INTEGER NOT NULL, what TEXT NOT NULL, post_id INTEGER NOT NULL, amount INTEGER NOT NULL) STRICT;
	CREATE INDEX costs_at ON costs (at)`, // what X charged; only ever added to, also when a post is deleted
	`CREATE TABLE snippets (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE COLLATE NOCASE, text TEXT NOT NULL) STRICT`, // shortcut: capitals count as the same name only for A to Z, compare in Go if that confuses someone
	`ALTER TABLE targets ADD COLUMN reminded INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE ideas ADD COLUMN reminded INTEGER NOT NULL DEFAULT 0`, // of a post: 1 once told; of an idea: the end of the last day that was told
	`ALTER TABLE media ADD COLUMN gone INTEGER NOT NULL DEFAULT 0`, // 1 once the file is deleted, after every post with it went out
	`ALTER TABLE targets ADD COLUMN stats TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN stats_at INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE targets ADD COLUMN stats_next INTEGER NOT NULL DEFAULT 0`, // how the post did, when that was asked, and when to ask again; -1 is never
	`ALTER TABLE targets ADD COLUMN owner TEXT NOT NULL DEFAULT '';
	ALTER TABLE targets ADD COLUMN first_id TEXT NOT NULL DEFAULT '';
	ALTER TABLE accounts ADD COLUMN stats_error TEXT NOT NULL DEFAULT '';
	ALTER TABLE accounts ADD COLUMN stats_next INTEGER NOT NULL DEFAULT 0`, // accounts.remote_id when it was sent, and the platform's id of a chain's first part; why results are refused, and no asking before then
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
