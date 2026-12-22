package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
)

// mockPublisher pretends to post. Put [fail] or [unknown] in the text to see those cases.
type mockPublisher struct{}

func (mockPublisher) Publish(_ context.Context, j Job) (string, error) {
	time.Sleep(time.Second)
	switch {
	case strings.Contains(j.Text, "[fail]"):
		return "", Rejected{"This is a pretend failure, because the text contains [fail]."}
	case strings.Contains(j.Text, "[unknown]"):
		return "", errors.New("pretend lost connection")
	}
	log.Printf("mock: posted to %s", j.Account)
	return "", nil
}

func addMockAccounts(s *Store) error {
	for _, a := range [][2]string{{"fb", "My Page"}, {"ig", "@me"}, {"th", "@me"}, {"x", "@me"}, {"li", "Me"}, {"lp", "My Company"}} {
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO accounts (id, platform, name) VALUES (?, ?, ?)`, a[0], a[0], a[1]); err != nil {
			return err
		}
	}
	return nil
}
