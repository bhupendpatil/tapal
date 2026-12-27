package schedule_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

// With X connected, a thread for X and Threads that is split leaves X with its first text only.
func TestSplitThreadLeavesFirstTextOnX(t *testing.T) {
	r := testkit.New(t)
	r.S.MediaDir = t.TempDir()
	r.Must(store.AddAccounts(r.Store))
	_, err := r.Store.DB.Exec(`UPDATE accounts SET token = x'01', expires_at = 9999999999999 WHERE id = 'x'`)
	r.Must(err)
	r.S.Pub = schedule.ByHand{Publisher: r.Pub, Store: r.Store}
	p := &post.Post{Date: r.Clock.Add(2 * time.Hour), Text: "one", More: []post.Part{{Text: "two", Media: []int64{r.Media("two.jpg", "image", nil)}}}, Acc: []string{"x", "th"}}
	r.Must(r.Store.SavePost(p, false))
	other, err := r.Store.SplitPost(p.ID, "th", r.Clock)
	r.Must(err)
	r.Clock = r.Clock.Add(2 * time.Hour)
	for range 4 {
		r.Tick()
	}
	if x, th := r.Target("x", p.ID), r.Target("th", other); x.Status != store.Published || th.Status != store.Published || len(th.Sent.More) != 1 {
		t.Fatalf("%+v\n%+v", x, th)
	}
}

// The comment goes with what went out, not with what the post was turned into for another place.
func TestCommentAfterStoryEdit(t *testing.T) {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	no := func(post.Job) error { return post.Rejected{Reason: "no"} }
	r.Pub.Reply = func(j post.Job) error {
		if j.Platform == "ig" {
			return no(j)
		}
		return nil
	}
	r.Pub.CommentReply = no
	p := &post.Post{Date: r.Clock, Text: "hi", Comment: "link", Acc: []string{"fb", "ig"}}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Tick()
	p.Options.Kind, p.Date, p.Acc = "story", r.Clock.Add(5*time.Hour), []string{"ig"}
	r.Must(r.Store.SavePost(p, false))
	r.Pub.CommentReply = nil
	r.Must(r.Store.ResolveComment(p.ID, "fb", false))
	r.Tick()
	if c := r.Pub.Comments[len(r.Pub.Comments)-1]; c.Comment != "link" {
		t.Fatalf("sent %q", c.Comment)
	}
}

// A version made while the post waits for another try must not go out while it is being written.
func TestSplitWhileWaitingIsADraft(t *testing.T) {
	r := testkit.New(t)
	r.Pub.Reply = func(post.Job) error { return post.RetryLater{Reason: "limit", After: 3 * time.Hour} }
	p := r.Add(0, false, "fb", "x")
	r.Tick()
	n := len(r.Pub.Sent)
	r.Clock = r.Clock.Add(5 * time.Minute)
	id, err := r.Store.SplitPost(p.ID, "x", r.Clock)
	r.Must(err)
	r.Tick()
	var draft bool
	r.Must(r.Store.DB.QueryRow(`SELECT draft FROM posts WHERE id = ?`, id).Scan(&draft))
	if len(r.Pub.Sent) != n || !draft {
		t.Fatal("sent at once, or not a draft:", draft)
	}
}

// A result that the database did not take, as on a full disk, is saved as soon as it can be.
func TestResultIsSavedLater(t *testing.T) {
	for _, on := range []string{`NEW.prep = 'ready'`, `NEW.status = 'published' AND OLD.status = 'publishing'`, `NEW.comment_status = 'published'`} {
		r := testkit.New(t)
		p := &post.Post{Date: r.Clock.Add(30 * time.Minute), Text: "hi", Comment: "c", Acc: []string{"fb"}}
		r.Must(r.Store.SavePost(p, false))
		_, err := r.Store.DB.Exec(`CREATE TRIGGER full BEFORE UPDATE ON targets WHEN ` + on + ` BEGIN SELECT RAISE(FAIL, 'database or disk is full'); END`)
		r.Must(err)
		r.Tick()
		r.Clock = r.Clock.Add(30 * time.Minute)
		for range 3 {
			r.Tick()
		}
		_, err = r.Store.DB.Exec(`DROP TRIGGER full`)
		r.Must(err)
		for range 3 {
			r.Tick()
		}
		if got := r.Target("fb", p.ID); got.Status != store.Published || got.Comment != store.Published || len(r.Pub.Sent) != 1 || len(r.Pub.Comments) != 1 {
			t.Errorf("%s: %+v after %d sends and %d comments", on, got, len(r.Pub.Sent), len(r.Pub.Comments))
		}
	}
}

func TestUndoDeleteAfterCleaning(t *testing.T) {
	r, dir := testkit.DataDir(t)
	files := filepath.Join(dir, "media")
	id := r.File(dir, "a.jpg")
	old := time.Now().Add(-48 * time.Hour)
	r.Must(os.Chtimes(filepath.Join(files, "a.jpg"), old, old))
	p := &post.Post{Date: time.Now().Add(time.Hour), Text: "x", Media: []int64{id}, Acc: []string{"fb"}}
	r.Must(r.Store.SavePost(p, false))
	r.Must(errors.Join(r.Store.Touch(files, p.ID), r.Store.DeletePost(p.ID), store.CleanMedia(r.Store, files, time.Now())))
	p.ID = 0
	r.Must(r.Store.SavePost(p, false))
}
