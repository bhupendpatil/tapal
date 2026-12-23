package main

import (
	"crypto/cipher"
	"database/sql"
	"errors"
)

var errOtherLogin = errors.New("this is a different account than the connected one")

// SaveLogin keeps a login, encrypted. Someone else's never replaces the one there, because waiting posts would go out under the wrong name.
func (s *Store) SaveLogin(account string, l Login, vault cipher.AEAD) error {
	token := vault.Seal(nil, nil, []byte(l.Token), []byte(account))
	return s.tx(func(tx *sql.Tx) error {
		var have string
		if err := tx.QueryRow(`SELECT remote_id FROM accounts WHERE id = ?`, account).Scan(&have); err != nil {
			return err
		}
		if have != "" && have != l.ID {
			return errOtherLogin
		}
		_, err := tx.Exec(`UPDATE accounts SET name = ?, remote_id = ?, token = ?, expires_at = ? WHERE id = ?`, l.Name, l.ID, token, l.Expires.UnixMilli(), account)
		return err
	})
}

func (s *Store) ForgetLogin(account string) error {
	_, err := s.db.Exec(`UPDATE accounts SET remote_id = '', token = NULL, expires_at = 0 WHERE id = ?`, account)
	return err
}
