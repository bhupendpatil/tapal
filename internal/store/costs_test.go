package store_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestCosts(t *testing.T) {
	r := testkit.New(t)
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil))
	want := func(now time.Time, spent, limit int64) {
		t.Helper()
		if s, l, err := r.Store.Costs(now); err != nil || s != spent || l != limit {
			t.Fatal(s, l, err)
		}
	}
	// 31 December, 18:00 in London is still December in India; half an hour later it is not.
	now := time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)
	want(now, 0, 5_000_000)
	r.Must(r.Store.SetCap(30_000))
	_, err := r.Store.Spend("post", 1, 15_000, now)
	r.Must(err)
	undo, err := r.Store.Spend("post", 2, 15_000, now)
	r.Must(err)
	want(now, 30_000, 30_000)
	var no post.Rejected
	if _, err := r.Store.Spend("post", 3, 1, now); !errors.As(err, &no) || !strings.Contains(no.Reason, "$0.03") {
		t.Fatal(err)
	}
	r.Must(undo())
	want(now, 15_000, 30_000)
	r.Must(r.Store.Afford(15_000, now))
	if r.Store.Afford(15_001, now) == nil {
		t.Fatal("over the limit")
	}
	r.Must(r.Store.DeletePost(r.Add(time.Hour, false, "fb").ID)) // deleting never shortens the list
	want(now, 15_000, 30_000)
	want(now.Add(31*time.Minute), 0, 30_000)
	r.Must(r.Store.SetCap(0))
	if r.Store.Afford(1, now.Add(time.Hour)) == nil {
		t.Fatal("a limit of nothing allows something")
	}
}
