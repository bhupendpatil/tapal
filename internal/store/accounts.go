package store

import (
	"crypto/cipher"
	"database/sql"
	"errors"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
)

var ErrOtherLogin = errors.New("this is a different account than the connected one")

// SaveLogin keeps a login, encrypted. Someone else's never replaces the one there, because waiting posts would go out under the wrong name.
func (s *Store) SaveLogin(account string, l post.Login, vault cipher.AEAD) error {
	token := vault.Seal(nil, nil, []byte(l.Token), []byte(account))
	return s.tx(func(tx *sql.Tx) error {
		var have string
		if err := tx.QueryRow(`SELECT remote_id FROM accounts WHERE id = ?`, account).Scan(&have); err != nil {
			return err
		}
		if have != "" && have != l.ID {
			return ErrOtherLogin
		}
		_, err := tx.Exec(`UPDATE accounts SET name = ?, remote_id = ?, token = ?, expires_at = ?, stats_error = '', stats_next = 0 WHERE id = ?`, l.Name, l.ID, token, l.Expires.UnixMilli(), account)
		return err
	})
}

func LoginEnded(platform string) post.Rejected {
	return post.Rejected{Reason: "Your " + platform + " login has ended. Connect again in Accounts, then try again."}
}

// Login returns the login of a connected account.
func (s *Store) Login(account string, vault cipher.AEAD) (post.Login, error) {
	var l post.Login
	var token []byte
	var expires int64
	var platform string
	if err := s.DB.QueryRow(`SELECT platform, name, remote_id, token, expires_at FROM accounts WHERE id = ?`, account).Scan(&platform, &l.Name, &l.ID, &token, &expires); err != nil {
		return l, err
	}
	platform = media.Platforms[platform].Name
	l.Expires = time.UnixMilli(expires)
	if len(token) == 0 {
		return l, post.Rejected{Reason: platform + " is not connected. Connect it in Accounts, then try again."}
	}
	if !time.Now().Before(l.Expires) {
		return l, LoginEnded(platform)
	}
	plain, err := vault.Open(nil, nil, token, []byte(account))
	if err != nil {
		return l, post.Rejected{Reason: "Tapal cannot open your " + platform + " login, because TAPAL_SECRET_KEY has changed. Connect again in Accounts, then try again."}
	}
	l.Token = string(plain)
	return l, nil
}

// RenewLogin replaces a login with a newer one for the same account, unless the user has connected again or disconnected meanwhile.
func (s *Store) RenewLogin(account string, old, l post.Login, vault cipher.AEAD) error {
	token := vault.Seal(nil, nil, []byte(l.Token), []byte(account))
	_, err := s.DB.Exec(`UPDATE accounts SET token = ?, expires_at = ? WHERE id = ? AND remote_id = ? AND expires_at = ?`, token, l.Expires.UnixMilli(), account, old.ID, old.Expires.UnixMilli())
	return err
}

// EndLogin is for a login that the platform no longer accepts. A newer one is left alone.
func (s *Store) EndLogin(l post.Login) error {
	_, err := s.DB.Exec(`UPDATE accounts SET expires_at = ? WHERE remote_id = ? AND expires_at = ?`, time.Now().UnixMilli(), l.ID, l.Expires.UnixMilli())
	return err
}

// ForgetLogin also stops what waits for this account, because the next one to connect may be someone else.
func (s *Store) ForgetLogin(account string) error {
	return s.tx(func(tx *sql.Tx) error {
		// What is being sent saves its result afterwards, and the rest of it could then go to the next account.
		var busy bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM targets WHERE account_id = ? AND ? IN (status, comment_status))`, account, Publishing).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrSending
		}
		if _, err := tx.Exec(`UPDATE targets SET check_at = 0 WHERE account_id = ? AND status = ?`, account, Unknown); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE targets SET status = ?, error = ?, prep = '', prep_state = '' WHERE account_id = ? AND status = ? AND post_id IN (SELECT id FROM posts WHERE draft = 0)`,
			Failed, "This account was disconnected before the post went out. Connect one, then schedule this again.", account, Scheduled); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE targets SET comment_status = ?, comment_error = ? WHERE account_id = ? AND comment_status = ?`,
			Failed, "This account was disconnected before the comment was added.", account, Scheduled); err != nil {
			return err
		}
		// Without the id of what is out, a reply or the rest of a chain can never be sent from another account.
		if _, err := tx.Exec(`UPDATE targets SET remote_id = '' WHERE account_id = ? AND (status <> ? OR comment_status IN (?, ?))`, account, Published, Failed, Unknown); err != nil {
			return err
		}
		// YouTube's rules: the numbers go with the permission. Once the same channel is back, it is asked again.
		if account == "yt" {
			if _, err := tx.Exec(`UPDATE targets SET stats = '', stats_at = 0, stats_next = min(stats_next, 0) WHERE account_id = ?`, account); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE accounts SET remote_id = '', token = NULL, expires_at = 0, stats_error = '', stats_next = 0 WHERE id = ?`, account)
		return err
	})
}

// DropOldStats deletes results that a platform's rules do not let Tapal keep any longer:
// after 30 days without asking again on YouTube, and after a year for a LinkedIn Page.
func (s *Store) DropOldStats(now time.Time) error {
	_, err := s.DB.Exec(`UPDATE targets SET stats = '', stats_at = 0 WHERE stats <> '' AND stats_at <= CASE (SELECT platform FROM accounts WHERE id = account_id)
		WHEN 'yt' THEN ? WHEN 'lp' THEN ? ELSE 0 END`, now.AddDate(0, 0, -30).UnixMilli(), now.AddDate(-1, 0, 0).UnixMilli())
	return err
}

// AddAccounts makes a place for every platform, connected or not, so drafts can be made for all of them.
func AddAccounts(s *Store) error {
	for _, a := range [][2]string{{"fb", "My Page"}, {"ig", "@me"}, {"th", "@me"}, {"x", "@me"}, {"li", "Me"}, {"lp", "My Company"}, {"yt", "My Channel"}} {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO accounts (id, platform, name) VALUES (?, ?, ?)`, a[0], a[0], a[1]); err != nil {
			return err
		}
	}
	return nil
}
