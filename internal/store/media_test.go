package store_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func TestCleanMedia(t *testing.T) {
	r, dir := testkit.DataDir(t)
	media := filepath.Join(dir, "media")
	used, cover := r.File(dir, "used.png"), r.File(dir, "cover.png")
	r.File(dir, "unused.png")
	r.File(dir, "new.png")
	r.Must(os.WriteFile(filepath.Join(media, "halfupload.png"), nil, 0o600))
	r.Must(r.Store.SavePost(&post.Post{Date: r.Clock, Text: "x", Acc: []string{"fb"}, Media: []int64{used}, Options: post.Options{Cover: cover}}, true))
	old := time.Now().Add(-25 * time.Hour)
	for _, n := range []string{"used.png", "cover.png", "unused.png", "halfupload.png"} {
		r.Must(os.Chtimes(filepath.Join(media, n), old, old))
	}
	r.Must(store.CleanMedia(r.Store, media, time.Now()))
	left, _ := os.ReadDir(media)
	if len(left) != 3 || left[0].Name() != "cover.png" || left[1].Name() != "new.png" || left[2].Name() != "used.png" {
		t.Fatal(left)
	}
}

func TestCleanMediaAfterPosting(t *testing.T) {
	r, dir := testkit.DataDir(t)
	media, now := filepath.Join(dir, "media"), time.Now()
	id := map[string]int64{}
	for _, n := range []string{"out", "just", "half", "failed", "unsure", "again", "draft", "cover", "waiting", "swapped"} {
		id[n] = r.File(dir, n+".png")
		r.Must(os.Chtimes(filepath.Join(media, n+".png"), now.Add(-72*time.Hour), now.Add(-72*time.Hour)))
	}
	save := func(asDraft bool, o post.Options, files ...string) int64 {
		p := post.Post{Date: now.Add(-48 * time.Hour), Text: "x", Acc: []string{"fb", "x"}, Options: o}
		for _, n := range files {
			p.Media = append(p.Media, id[n])
		}
		r.Must(r.Store.SavePost(&p, asDraft))
		return p.ID
	}
	set := func(post int64, account, status string, ago time.Duration) {
		_, err := r.Store.DB.Exec(`UPDATE targets SET status = ?, attempt_at = ? WHERE post_id = ? AND account_id = ?`, status, now.Add(-ago).UnixMilli(), post, account)
		r.Must(err)
	}
	for _, x := range []struct {
		status string
		ago    time.Duration
		o      post.Options
		files  []string
	}{
		{store.Published, 25 * time.Hour, post.Options{Cover: id["cover"]}, []string{"out", "again"}},
		{store.Published, 23 * time.Hour, post.Options{}, []string{"just"}},
		{store.Scheduled, 0, post.Options{}, []string{"half"}},
		{store.Failed, 40 * time.Hour, post.Options{}, []string{"failed"}},
		{store.Unknown, 40 * time.Hour, post.Options{}, []string{"unsure"}},
	} {
		p := save(false, x.o, x.files...)
		set(p, "fb", store.Published, 40*time.Hour)
		set(p, "x", x.status, x.ago)
	}
	save(true, post.Options{}, "draft", "again")
	save(false, post.Options{}, "waiting")
	// This one went out, and the user has changed the post since.
	p := save(false, post.Options{}, "draft")
	_, err := r.Store.DB.Exec(`UPDATE targets SET status = 'published', sent = json_object('media', json_array(?)) WHERE post_id = ?`, id["swapped"], p)
	r.Must(err)

	for range 2 { // the second time finds nothing more to do
		r.Must(store.CleanMedia(r.Store, media, now))
	}
	left, _ := os.ReadDir(media)
	var names []string
	for _, f := range left {
		names = append(names, f.Name())
	}
	if want := []string{"again.png", "draft.png", "failed.png", "half.png", "just.png", "unsure.png", "waiting.png"}; !slices.Equal(names, want) {
		t.Errorf("left %v, want %v", names, want)
	}
	var gone int
	r.Must(r.Store.DB.QueryRow(`SELECT count(*) FROM media WHERE gone = 1`).Scan(&gone))
	if gone != 3 {
		t.Errorf("%d rows say their file is gone, want 3", gone)
	}
}
