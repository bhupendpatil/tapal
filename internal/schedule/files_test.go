package schedule_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
	"github.com/bhupendpatil/tapal/internal/testkit/pictures"
)

type carouselPub struct {
	testkit.FakePub
	seen map[string]string
	path string
}

func (p *carouselPub) Prepare(_ context.Context, j post.Job) error {
	p.Mu.Lock()
	defer p.Mu.Unlock()
	for _, f := range j.Files {
		b, _ := os.ReadFile(f)
		p.seen[j.Platform] += string(b)
	}
	if j.Platform == "li" {
		p.path = j.Files[0]
	}
	return nil
}

func TestCarouselReachesThePublisher(t *testing.T) {
	r := testkit.New(t)
	if err := store.AddAccounts(r.Store); err != nil {
		t.Fatal(err)
	}
	pub := &carouselPub{seen: map[string]string{}}
	r.S.Pub, r.S.MediaDir = pub, t.TempDir()
	var ids []int64
	for i := range 2 {
		name := fmt.Sprintf("%d.png", i)
		if err := os.WriteFile(filepath.Join(r.S.MediaDir, name), pictures.PngFile(40, 50), 0o600); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := r.Store.DB.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1) RETURNING id`, name, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := r.Store.SavePost(&post.Post{Date: r.Clock.Add(time.Minute), Text: "x", Acc: []string{"li"}, Media: ids, Options: post.Options{Carousel: true, Title: "Soup"}}, false); err != nil {
		t.Fatal(err)
	}
	if err := r.S.Tick(); err != nil {
		t.Fatal(err)
	}
	r.S.Wait()
	if !strings.HasPrefix(pub.seen["li"], "%PDF-") || strings.Count(pub.seen["li"], "/Type /Page ") != 2 {
		t.Errorf("LinkedIn got %.20q", pub.seen["li"])
	}
	if _, err := os.Stat(pub.path); !os.IsNotExist(err) {
		t.Error("the PDF is still there:", err)
	}
}

// A picture that fits is sent as it is, and only the others are converted.
func TestPicturesReachThePublisher(t *testing.T) {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	pub := &carouselPub{seen: map[string]string{}}
	r.S.Pub, r.S.MediaDir = pub, t.TempDir()
	add := func(name string, data []byte, size int64) int64 {
		var id int64
		r.Must(os.WriteFile(filepath.Join(r.S.MediaDir, name), data, 0o600))
		r.Must(r.Store.DB.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', ?) RETURNING id`, name, name, size).Scan(&id))
		return id
	}
	pngData, jpgData := pictures.PngFile(40, 50), pictures.JpegFile(40, 50, 6)
	small := []int64{add("a.png", pngData, 100), add("b.jpg", jpgData, 100)}
	big := []int64{add("c.jpg", jpgData, 9e6)} // says it is 9 MB
	for _, media := range [][]int64{small, big} {
		clear(pub.seen)
		r.Must(r.Store.SavePost(&post.Post{Date: r.Clock.Add(time.Minute), Text: "x", Acc: []string{"fb", "ig", "th", "x", "li"}, Media: media}, false))
		r.Tick()
		for acc, got := range pub.seen {
			keepPNG, keepJPG := acc != "ig", acc == "fb" // 9 MB only fits Facebook
			if len(media) == 2 {
				keepJPG = true
				if strings.Contains(got, string(pngData)) != keepPNG {
					t.Errorf("%s: PNG kept is not %v", acc, keepPNG)
				}
			}
			if strings.Contains(got, string(jpgData)) != keepJPG {
				t.Errorf("%s, %d files: JPEG kept is not %v", acc, len(media), keepJPG)
			}
		}
		if len(pub.seen) != 5 {
			t.Error(fmt.Sprint(len(pub.seen)), "of 5 were prepared")
		}
	}
}
