package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
)

// NewVault encrypts platform logins with TAPAL_SECRET_KEY, so a copy of the database or a backup does not give them away.
func NewVault(key string) (cipher.AEAD, error) {
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("TAPAL_SECRET_KEY in .env, or the file secret.key in the data folder if that is empty, is not a whole key: run \"tapal key\" and copy the line it prints")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func NewKey() string {
	raw := make([]byte, 32)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

// OwnKey is the key for a Tapal without TAPAL_SECRET_KEY, such as a new one in a container. It is made once and kept in the file at path, which backups leave out.
func (s *Store) OwnKey(path string) (string, error) {
	have, err := os.ReadFile(path)
	if !errors.Is(err, os.ErrNotExist) {
		return strings.TrimSpace(string(have)), err
	}
	var locked int
	if err := s.DB.QueryRow(`SELECT count(*) FROM accounts WHERE token IS NOT NULL`).Scan(&locked); err != nil {
		return "", err
	}
	if locked > 0 { // a new key would not open them
		return "", errors.New("the key that locks your platform logins is missing. Put the old one after TAPAL_SECRET_KEY= in .env, or put the file secret.key back into the data folder. If it is lost, run \"tapal key\", put the line it prints into .env, and connect your accounts again")
	}
	key := NewKey()
	f, err := os.OpenFile(path+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(key + "\n")
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", err
	}
	return key, os.Rename(path+".new", path) // never half a key
}
