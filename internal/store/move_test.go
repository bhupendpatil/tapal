package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestMoveIdea(t *testing.T) {
	r := testkit.New(t)
	one, two := r.Add(time.Hour, false, "fb"), r.Add(26*time.Hour, true, "x")
	other := r.Add(time.Hour, false, "fb")
	_, err := r.Store.DB.Exec(`INSERT INTO ideas (id, name, notes, source) VALUES (1, 'i', '', ''); UPDATE posts SET idea_id = 1 WHERE id IN (?, ?)`, one.ID, two.ID)
	r.Must(err)
	day := 24 * time.Hour
	r.Must(r.Store.MoveIdea(1, map[int64]time.Time{one.ID: one.Date.Add(day), two.ID: two.Date.Add(day)}, r.Clock))
	if a, b := r.Want(one.ID, store.Scheduled, 0), r.Want(two.ID, store.Draft, 0); !a.Date.Equal(one.Date.Add(day)) || !b.Date.Equal(two.Date.Add(day)) {
		t.Fatal(a.Date, b.Date)
	}
	for name, c := range map[string]struct {
		to   map[int64]time.Time
		want error
	}{
		"past":       {map[int64]time.Time{two.ID: r.Clock.Add(day), one.ID: r.Clock.Add(-time.Minute)}, store.ErrPast},
		"other idea": {map[int64]time.Time{one.ID: r.Clock.Add(day), other.ID: r.Clock.Add(day)}, store.ErrStale},
		"gone":       {map[int64]time.Time{one.ID: r.Clock.Add(day), 99: r.Clock.Add(day)}, store.ErrStale},
		"none":       {nil, store.ErrStale},
	} {
		if err := r.Store.MoveIdea(1, c.to, r.Clock); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
		if got := r.Want(one.ID, store.Scheduled, 0); !got.Date.Equal(one.Date.Add(day)) {
			t.Error(name, "moved half of the idea")
		}
	}
	r.Clock = r.Clock.Add(27 * time.Hour)
	r.Tick()
	r.Want(one.ID, store.Missed, 0)
	r.Must(r.Store.MoveIdea(1, map[int64]time.Time{one.ID: r.Clock}, r.Clock))
	r.Tick()
	r.Want(one.ID, store.Published, 1)
	if err := r.Store.MoveIdea(1, map[int64]time.Time{one.ID: r.Clock.Add(day)}, r.Clock); !errors.Is(err, store.ErrStale) {
		t.Error("moved a post that is out:", err)
	}
}
