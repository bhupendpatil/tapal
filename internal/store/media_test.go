package store_test

import (
	"os"
	"path/filepath"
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
