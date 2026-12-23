package store

import (
	"strings"
	"testing"
)

func TestSecretKey(t *testing.T) {
	for _, bad := range []string{"", "abc", NewKey()[2:], strings.Repeat("z", 64)} {
		if _, err := NewVault(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}
