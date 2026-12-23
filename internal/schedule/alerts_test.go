package schedule_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestAlerts(t *testing.T) {
	r := testkit.New(t)
	var got []string
	var broken error
	r.S.Alert = func(_ context.Context, text string) error { got = append(got, text); return broken }
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil))
	want := func(n int, has ...string) {
		t.Helper()
		r.Tick()
		r.Tick()
		if len(got) != n {
			t.Fatalf("%d alerts, want %d: %q", len(got), n, got)
		}
		for _, h := range has {
			if !strings.Contains(got[n-1], h) {
				t.Fatalf("no %q in %q", h, got[n-1])
			}
		}
	}
	r.Add(time.Hour, false, "fb")
	want(0)

	// A failure is told once, and again only after another try.
	r.S.Pub = schedule.Live{} // refuses everything
	secret := &post.Post{Date: r.Clock, Text: "secret plan", Acc: []string{"x"}}
	r.Must(r.Store.SavePost(secret, false))
	want(1, "X, 22 Dec 14:30: the post did not go out")
	if strings.Contains(got[0], "secret") {
		t.Fatal("the alert gives the post away")
	}
	want(1)
	secret.Revision = 0
	r.Must(r.Store.SavePost(secret, false))
	want(2, "did not go out")

	// Several at once make one message. One that does not arrive is sent again later, not at once.
	for range 7 {
		r.Must(r.Store.SavePost(&post.Post{Date: r.Clock, Text: "y", Acc: []string{"x"}}, false))
	}
	broken = errors.New("offline")
	want(3, "And 2 more.")
	broken = nil
	want(3)
	r.Clock = r.Clock.Add(11 * time.Minute)
	want(4, "And 2 more.")

	// The schedule is over an hour behind now.
	r.Clock = r.Clock.Add(2 * time.Hour)
	want(5, "Facebook, 22 Dec 15:30: the post was missed")

	// Only once Tapal has stopped looking for itself.
	_, err := r.Store.DB.Exec(`UPDATE targets SET status = 'unknown', check_at = ? WHERE id = 1`, r.Clock.Add(time.Hour).UnixMilli())
	r.Must(err)
	want(5)
	_, err = r.Store.DB.Exec(`UPDATE targets SET check_at = 0 WHERE id = 1`)
	r.Must(err)
	want(6, "may or may not be out")
	_, err = r.Store.DB.Exec(`UPDATE targets SET status = 'published', comment_status = 'failed' WHERE id = 1`)
	r.Must(err)
	want(7, "but not its first comment")

	// A login is told a week before it ends, and when it has ended.
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	r.Must(r.Store.SaveLogin("fb", post.Login{Token: "T", ID: "5", Name: "Fern", Expires: r.Clock.Add(8 * 24 * time.Hour)}, vault))
	want(7)
	r.Clock = r.Clock.Add(2 * 24 * time.Hour)
	want(8, "Your Facebook login ends on 30 Dec")
	r.Clock = r.Clock.Add(7 * 24 * time.Hour)
	want(9, "Your Facebook login has ended")
	r.Must(r.Store.SaveLogin("fb", post.Login{Token: "T", ID: "5", Name: "Fern", Expires: post.Never}, vault))
	want(9)
}
