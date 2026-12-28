package schedule_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

const day = 24 * time.Hour

func login(r *testkit.Rig, account, who string) {
	r.Helper()
	vault, err := store.NewVault(store.NewKey())
	r.Must(err)
	r.Must(r.Store.SaveLogin(account, post.Login{Token: "t", ID: who, Name: who, Expires: post.Never}, vault))
}

func resultsRig(t *testing.T) *testkit.Rig {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	for _, acc := range []string{"fb", "ig", "th", "x", "li", "lp", "yt"} {
		login(r, acc, "me-"+acc)
	}
	r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) { return post.Stats{post.Views: 5}, nil }
	return r
}

func out(r *testkit.Rig, account string) *post.Post {
	r.Helper()
	p := &post.Post{Text: "hello"}
	if got := r.Goes(account, p); got.Status != store.Published {
		r.Fatal(got)
	}
	return p
}

// after lets time pass, with Tapal looking around every ten minutes, or every two hours if it is long.
func after(r *testkit.Rig, d time.Duration) {
	r.Helper()
	step := 10 * time.Minute
	if d >= 5*day {
		step = 2 * time.Hour
	}
	for end := r.Clock.Add(d); r.Clock.Before(end); r.Tick() {
		r.Clock = r.Clock.Add(step)
	}
}

func TestResultsComeLessAndLessOften(t *testing.T) {
	r := resultsRig(t)
	p := out(r, "fb")
	after(r, 50*time.Minute)
	if len(r.Pub.Measured) != 0 {
		t.Fatal("asked within the hour")
	}
	after(r, 23*time.Hour)
	first := len(r.Pub.Measured)
	if first < 5 || first > 12 || r.Pub.Measured[0].RemoteID != "id-fb" || r.Pub.Measured[0].Sent == nil {
		t.Fatalf("asked %d times on the first day: %+v", first, r.Pub.Measured)
	}
	if got := r.Target("fb", p.ID); got.Stats[post.Views] != 5 || time.UnixMilli(got.StatsAt).Before(r.Clock.Add(-day)) {
		t.Fatalf("%+v", got)
	}
	after(r, 30*day)
	all := len(r.Pub.Measured)
	if all > first+16 {
		t.Error("asked", all, "times in a month")
	}
	if got := r.Target("fb", p.ID); r.Clock.Sub(time.UnixMilli(got.StatsAt)) > 2*day {
		t.Error("the last look was too early:", time.UnixMilli(got.StatsAt))
	}
	after(r, 10*day)
	if len(r.Pub.Measured) != all {
		t.Error("still asked after 30 days")
	}
}

// Instagram has the numbers of a Story for a day, so the last look is just before that.
func TestResultsOfAStory(t *testing.T) {
	r := resultsRig(t)
	p := &post.Post{Options: post.Options{Kind: "story"}}
	r.Goes("ig", p)
	start := r.Clock
	after(r, 2*day)
	if at := time.UnixMilli(r.Target("ig", p.ID).StatsAt).Sub(start); at < 23*time.Hour || at >= 24*time.Hour {
		t.Error("the last look was after", at)
	}
}

func TestWhoIsNeverAsked(t *testing.T) {
	r := resultsRig(t)
	out(r, "x")
	out(r, "li")
	after(r, 3*time.Hour)
	if len(r.Pub.Measured) != 0 {
		t.Fatal(r.Pub.Measured)
	}
	by := func(p post.Publisher) post.Publisher { return schedule.ByHand{Publisher: p, Store: r.Store} }
	live := by(schedule.Live{"fb": r.Pub, "x": r.Pub, "li": r.Pub, "th": struct{ post.Publisher }{r.Pub}})
	for platform, want := range map[string]bool{"fb": true, "x": false, "li": false, "th": false, "ig": false} {
		if got := schedule.Measures(live, platform) != nil; got != want {
			t.Error(platform, got)
		}
	}
	if schedule.Measures(by(schedule.Mock{}), "fb") != nil {
		t.Error("practice mode asks")
	}
}

func TestResultsThatDoNotCome(t *testing.T) {
	r := resultsRig(t)
	p := out(r, "fb")
	after(r, time.Hour)
	answer := func(got post.Stats, err error) {
		r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) { return got, err }
		r.Pub.Measured = nil
	}
	has := func(want post.Stats) {
		t.Helper()
		if got := r.Target("fb", p.ID).Stats; !maps.Equal(got, want) {
			t.Errorf("%v, want %v", got, want)
		}
	}
	has(post.Stats{post.Views: 5})
	// Nothing, or only a part, does not take away what is known.
	answer(nil, nil)
	after(r, 2*time.Hour)
	has(post.Stats{post.Views: 5})
	answer(post.Stats{post.Likes: 0}, nil)
	after(r, 3*time.Hour)
	has(post.Stats{post.Views: 5, post.Likes: 0})
	answer(nil, errors.New("lost"))
	after(r, day)
	if n := len(r.Pub.Measured); n == 0 || n > 10 {
		t.Error("asked", n, "times after an unclear answer")
	}
	answer(nil, post.RetryLater{Reason: "busy", After: 2 * day})
	after(r, 3*day)
	if n := len(r.Pub.Measured); n == 0 || n > 2 {
		t.Error("asked", n, "times after being told to wait")
	}
}

// A refusal stops the whole account, until a day has passed or the user connects again.
func TestResultsRefused(t *testing.T) {
	r := resultsRig(t)
	reason := func() (why string) {
		r.Must(r.Store.DB.QueryRow(`SELECT stats_error FROM accounts WHERE id = 'fb'`).Scan(&why))
		return why
	}
	p := out(r, "fb")
	out(r, "fb")
	r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) {
		return nil, post.Rejected{Reason: "Connect again."}
	}
	after(r, 5*time.Hour)
	if len(r.Pub.Measured) != 1 || reason() != "Connect again." {
		t.Fatal(len(r.Pub.Measured), reason())
	}
	r.Must(r.S.AskNow(t.Context(), p.ID))
	if len(r.Pub.Measured) != 1 {
		t.Error("asked although it is refused")
	}
	after(r, day)
	if len(r.Pub.Measured) != 2 {
		t.Error("asked", len(r.Pub.Measured), "times, want one more after a day")
	}
	r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) { return post.Stats{post.Views: 7}, nil }
	login(r, "fb", "me-fb")
	after(r, 20*time.Minute)
	if got := r.Target("fb", p.ID).Stats; got[post.Views] != 7 || reason() != "" {
		t.Error(got, reason())
	}

	r.Pub.OnStats, r.Pub.Measured = nil, nil // no results any more
	after(r, 20*day)
	if n := len(r.Pub.Measured); n != 2 { // once for each post
		t.Error("asked", n, "times for posts without results")
	}
	if got := r.Target("fb", p.ID).Stats; got[post.Views] != 7 {
		t.Error("earlier numbers are gone:", got)
	}
}

func TestResultsBelongToTheirAccount(t *testing.T) {
	r := resultsRig(t)
	p, v := out(r, "fb"), out(r, "yt")
	after(r, 70*time.Minute)
	n := len(r.Pub.Measured)
	r.Must(r.Store.ForgetLogin("fb"))
	r.Must(r.Store.ForgetLogin("yt"))
	if r.Target("fb", p.ID).Stats == nil || r.Target("yt", v.ID).Stats != nil {
		t.Error("only YouTube's numbers go with the login")
	}
	after(r, day)
	login(r, "fb", "someone else")
	login(r, "yt", "someone else")
	after(r, day)
	r.Must(r.S.AskNow(t.Context(), p.ID))
	if len(r.Pub.Measured) != n {
		t.Fatal("asked with the wrong login")
	}
	// The same account can come back.
	r.Must(r.Store.ForgetLogin("fb"))
	r.Must(r.Store.ForgetLogin("yt"))
	login(r, "fb", "me-fb")
	login(r, "yt", "me-yt")
	after(r, 20*time.Minute)
	if len(r.Pub.Measured) != n+2 || r.Target("yt", v.ID).Stats == nil {
		t.Error("asked", len(r.Pub.Measured)-n, "times, want 2")
	}
	// An answer that comes after the account is gone is thrown away.
	r.Pub.OnStats = func(_ context.Context, j post.Job) (post.Stats, error) {
		r.Must(r.Store.ForgetLogin(j.Account))
		login(r, j.Account, "someone else")
		return post.Stats{post.Views: 99}, nil
	}
	after(r, 2*day)
	if got := r.Target("fb", p.ID).Stats[post.Views]; got != 5 {
		t.Error("kept", got)
	}
}

// YouTube's rules: ask at least every 30 days, or delete.
func TestResultsOfYouTubeStayFresh(t *testing.T) {
	r := resultsRig(t)
	p := out(r, "yt")
	for range 14 {
		after(r, 7*day)
		if got := r.Target("yt", p.ID); got.Stats == nil || r.Clock.Sub(time.UnixMilli(got.StatsAt)) > 30*day {
			t.Fatalf("%+v", got)
		}
	}
	r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) { return nil, errors.New("lost") }
	after(r, 31*day)
	if got := r.Target("yt", p.ID); got.Stats != nil || got.StatsAt != 0 {
		t.Error("kept too long:", got.Stats)
	}
	r.Pub.OnStats = func(context.Context, post.Job) (post.Stats, error) { return post.Stats{post.Views: 1}, nil }
	after(r, 2*day)
	if r.Target("yt", p.ID).Stats == nil {
		t.Fatal("not asked again")
	}
	r.Pub.OnStats = nil // the video is gone
	r.Must(r.S.AskNow(t.Context(), p.ID))
	if got := r.Target("yt", p.ID); got.Stats != nil {
		t.Error("the video is gone, its numbers are not")
	}
}

func TestResultsLeaveLinkedInRoomForPosts(t *testing.T) {
	r := resultsRig(t)
	var last *post.Post
	for range 60 {
		last = out(r, "lp")
	}
	after(r, day)
	if n := len(r.Pub.Measured); n < 20 || n > 24 {
		t.Error("asked", n, "times in a day")
	}
	for range 60 {
		r.Clock = r.Clock.Add(5 * time.Minute)
		r.Must(r.S.AskNow(t.Context(), last.ID))
	}
	if n := len(r.Pub.Measured); n < 40 || n > 50 { // the first ones are more than a day ago by now
		t.Error("asked", n, "times in 29 hours")
	}
	r.Must(r.Store.DropOldStats(r.Clock.AddDate(1, 0, 1)))
	if r.Target("lp", last.ID).Stats != nil {
		t.Error("kept for over a year")
	}
}

func TestAskNow(t *testing.T) {
	r := resultsRig(t)
	p := &post.Post{Date: r.Clock, Text: "hello", Acc: []string{"fb", "x", "th"}}
	r.Must(r.Store.SavePost(p, false))
	r.Must(r.S.AskNow(t.Context(), p.ID)) // nothing is out yet
	r.Tick()
	for range 3 {
		r.Must(r.S.AskNow(t.Context(), p.ID))
	}
	r.Must(r.S.AskNow(t.Context(), 999))
	if len(r.Pub.Measured) != 2 || r.Target("fb", p.ID).Stats == nil || r.Target("th", p.ID).Stats == nil {
		t.Fatalf("%+v", r.Pub.Measured)
	}
	r.Clock = r.Clock.Add(5 * time.Minute)
	r.Must(r.S.AskNow(t.Context(), p.ID))
	if len(r.Pub.Measured) != 4 {
		t.Error("not asked again after five minutes")
	}
}

func TestResultsNeverHoldAnythingUp(t *testing.T) {
	r := resultsRig(t)
	p := out(r, "fb")
	stop, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.S.Stop = stop
	asked := make(chan bool)
	r.Pub.OnStats = func(ctx context.Context, _ post.Job) (post.Stats, error) {
		close(asked)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	r.Clock = r.Clock.Add(2 * time.Hour)
	r.Must(r.S.Tick())
	<-asked
	other := r.Add(0, false, "fb")
	for start := time.Now(); r.Target("fb", other.ID).Status != store.Published; time.Sleep(time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("a post waits for results")
		}
		r.Must(r.S.Tick())
	}
	start := time.Now()
	cancel()
	r.S.Wait()
	if time.Since(start) > 2*time.Second {
		t.Error("results hold up a stop")
	}
	var next int64
	r.Must(r.Store.DB.QueryRow(`SELECT stats_next FROM targets WHERE post_id = ?`, p.ID).Scan(&next))
	if next > r.Clock.UnixMilli() {
		t.Error("a look that was cut off counts")
	}
}

func TestChainHasPollAndResultsInItsFirstPart(t *testing.T) {
	r, p := chainRig(t, "one", "two")
	login(r, "th", "me")
	p.Options.Poll = &post.Poll{Choices: []string{"a", "b"}}
	r.S.Pub = schedule.Live{"th": numbered{r.Pub}}
	r.Must(r.Store.SavePost(p, false))
	ticks(r, 4)
	if len(r.Pub.Sent) != 2 || r.Pub.Sent[0].Options.Poll == nil || r.Pub.Sent[1].Options.Poll != nil || r.Target("th", p.ID).Sent.Options.Poll == nil {
		t.Fatalf("%+v", r.Pub.Sent)
	}
	after(r, 2*time.Hour)
	if len(r.Pub.Measured) == 0 || r.Pub.Measured[0].RemoteID != "id-one" || r.Pub.Comments[0].RemoteID != "id-two" {
		t.Fatalf("%+v", r.Pub.Measured)
	}
}

// numbered gives every part an id of its own.
type numbered struct{ *testkit.FakePub }

func (p numbered) Publish(ctx context.Context, j post.Job) (post.Receipt, error) {
	got, err := p.FakePub.Publish(ctx, j)
	got.ID = "id-" + j.Text
	return got, err
}

// The picture of a link goes to LinkedIn. Elsewhere, even a broken one does no harm.
func TestPictureOfALink(t *testing.T) {
	r := resultsRig(t)
	r.S.MediaDir = t.TempDir()
	broken := r.Media("a.png", "image", []byte("not a picture"))
	good := r.Media("b.mp4", "video", []byte("x")) // so nothing is converted
	for _, x := range []struct {
		acc    string
		cover  int64
		status string
		file   bool
	}{{"li", good, store.Published, true}, {"lp", good, store.Published, true}, {"li", broken, store.Failed, false}, {"fb", broken, store.Published, false}, {"th", broken, store.Published, false}} {
		r.Pub.Prepared = nil
		got := r.Goes(x.acc, &post.Post{Text: "look", Options: post.Options{Link: "https://example.com", Title: "t", Cover: x.cover}})
		if got.Status != x.status || x.status == store.Published && (len(r.Pub.Prepared) != 1 || (r.Pub.Prepared[0].CoverFile != "") != x.file) {
			t.Errorf("%s: %+v %+v", x.acc, got, r.Pub.Prepared)
		}
	}
}
