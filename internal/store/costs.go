package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// X charges for every post, and its API does not say how much was spent, so Tapal keeps its own list.
// Amounts are in millionths of a dollar.

const firstCap = 5_000_000 // a month, until the user picks something else

// monthStart is the first moment of this month where the user is.
func monthStart(tx *sql.Tx, now time.Time) (time.Time, error) {
	var zone string
	if err := tx.QueryRow(`SELECT coalesce((SELECT value FROM settings WHERE key = 'zone'), '')`).Scan(&zone); err != nil {
		return now, err
	}
	place := time.Local
	if zone != "" {
		var err error
		if place, err = time.LoadLocation(zone); err != nil {
			return now, err
		}
	}
	y, m, _ := now.In(place).Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, place), nil
}

func costs(tx *sql.Tx, now time.Time) (spent, limit int64, err error) {
	from, err := monthStart(tx, now)
	if err != nil {
		return 0, 0, err
	}
	err = tx.QueryRow(`SELECT coalesce((SELECT sum(amount) FROM costs WHERE at >= ?), 0),
		coalesce((SELECT CAST(value AS INTEGER) FROM settings WHERE key = 'x_cap'), ?)`, from.UnixMilli(), firstCap).Scan(&spent, &limit)
	return spent, limit, err
}

// Costs returns what X has cost this month, and the most it may cost.
func (s *Store) Costs(now time.Time) (spent, limit int64, err error) {
	err = s.tx(func(tx *sql.Tx) error { spent, limit, err = costs(tx, now); return err })
	return spent, limit, err
}

func (s *Store) SetCap(limit int64) error {
	_, err := s.DB.Exec(`INSERT INTO settings (key, value) VALUES ('x_cap', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, fmt.Sprint(limit))
	return err
}

// Afford refuses what would cost more than the user allows this month. It writes nothing down.
func (s *Store) Afford(amount int64, now time.Time) error {
	return s.tx(func(tx *sql.Tx) error { return afford(tx, amount, now) })
}

func afford(tx *sql.Tx, amount int64, now time.Time) error {
	spent, limit, err := costs(tx, now)
	if err != nil {
		return err
	}
	if spent+amount > limit {
		return post.Rejected{Reason: fmt.Sprintf("This was not sent, because X would cost more than your limit of $%.2f this month. Raise the limit in Settings, or wait for next month.", float64(limit)/1e6)}
	}
	return nil
}

// Spend writes down a charge just before X is asked, so a crash can only make the list too high, never too low.
// It refuses what goes over the limit. Call undo if X certainly charged nothing.
func (s *Store) Spend(what string, id, amount int64, now time.Time) (undo func() error, err error) {
	add := `INSERT INTO costs (at, what, post_id, amount) VALUES (?, ?, ?, ?)`
	err = s.tx(func(tx *sql.Tx) error {
		if err := afford(tx, amount, now); err != nil {
			return err
		}
		_, err := tx.Exec(add, now.UnixMilli(), what, id, amount)
		return err
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		_, err := s.DB.Exec(add, now.UnixMilli(), what+", not charged", id, -amount)
		return err
	}, nil
}
