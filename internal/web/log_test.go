package web

import (
	"bytes"
	"encoding/csv"
	"errors"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

func logClient(t *testing.T) (*client, *Web, *testkit.Rig) {
	r := testkit.New(t)
	r.Must(store.AddAccounts(r.Store))
	r.S.MediaDir = t.TempDir()
	w := &Web{Store: r.Store, Password: "correct horse", MediaDir: r.S.MediaDir, Live: true}
	c := &client{T: t, h: w.Handler()}
	c.login("correct horse")
	return c, w, r
}

func (c *client) log() (*httptest.ResponseRecorder, [][]string) {
	c.Helper()
	rec := c.do("GET", "/log.csv", "")
	c.want(rec, 200, "")
	text, ok := strings.CutPrefix(rec.Body.String(), "\ufeff")
	if !ok {
		c.Fatal("Excel needs the mark at the start")
	}
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		c.Fatal(err)
	}
	return rec, rows
}

func TestPostedLog(t *testing.T) {
	c, w, r := logClient(t)
	r.Must(r.Store.SaveSettings("Asia/Kolkata", nil))
	r.Clock = time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC) // already the 23rd in Kolkata
	var picture bytes.Buffer
	r.Must(jpeg.Encode(&picture, image.NewGray(image.Rect(0, 0, 9, 9)), nil))
	photo, film := r.Media("a.jpg", "image", picture.Bytes()), r.Media("b.mp4", "video", []byte("x"))
	idea, err := r.Store.AddIdea(store.IdeaRow{Name: "Spring menu"}, []*post.Post{{Date: r.Clock.Add(time.Hour), Acc: []string{"fb"}}})
	r.Must(err)
	first := &post.Post{Text: "नमस्ते, \"you\"\nand you", Media: []int64{photo}, Comment: "=1+1", Idea: idea}
	if got := r.Goes("fb", first); got.Status != store.Published {
		t.Fatal(got)
	}
	// The post is edited afterwards, for another place. The log keeps what went out.
	first.Text, first.Comment, first.Acc, first.Date, first.Revision = "changed", "changed", []string{"fb", "x"}, r.Clock.Add(time.Hour), 0
	r.Must(r.Store.SavePost(first, false))
	for _, p := range []struct {
		acc string
		p   post.Post
	}{
		{"li", post.Post{Text: "me", Media: []int64{photo, photo}, Options: post.Options{Carousel: true, Title: "t"}}},
		{"lp", post.Post{Text: "page"}},
		{"ig", post.Post{Text: "film", Media: []int64{film}}},
		{"ig", post.Post{Text: "left out", Comment: "left out", Media: []int64{photo}, Options: post.Options{Kind: "story"}}},
		{"th", post.Post{Text: "one", Media: []int64{photo}, More: []post.Part{{Text: "two", Media: []int64{film}}}}},
	} {
		r.Clock = r.Clock.Add(time.Minute)
		r.Goes(p.acc, &p.p)
		r.Tick()
	}
	r.Add(time.Hour, false, "fb") // still to come
	_, err = r.Store.DB.Exec(`UPDATE targets SET stats = '{"views":120,"likes":0}', stats_at = ? WHERE account_id = 'fb' AND status = 'published'`, r.Clock.UnixMilli())
	r.Must(err)
	rec, rows := c.log()
	if h := rec.Header(); h.Get("Content-Type") != "text/csv; charset=utf-8" || !strings.HasPrefix(h.Get("Content-Disposition"), `attachment; filename="tapal-posted-2`) {
		t.Error(h)
	}
	want := [][]string{
		{"Date", "Time (Asia/Kolkata)", "Idea", "Platform", "Kind", "Text", "Files", "Link", "First comment", "Is the comment out?", "Note", "Views", "Likes", "Comments", "Shares", "Saves", "Counted on"},
		{"2026-12-23", "01:35", "", "Threads", "Chain, 2 parts", "one\n\ntwo", "a.jpg, b.mp4", "https://example.com/th", "", "", ""},
		{"2026-12-23", "01:34", "", "Instagram", "Story", "", "a.jpg", "https://example.com/ig", "", "", ""},
		{"2026-12-23", "01:33", "", "Instagram", "Reel", "film", "b.mp4", "https://example.com/ig", "", "", ""},
		{"2026-12-23", "01:32", "", "LinkedIn Page", "Post", "page", "", "https://example.com/lp", "", "", ""},
		{"2026-12-23", "01:31", "", "LinkedIn profile", "Carousel", "me", "a.jpg, a.jpg", "https://example.com/li", "", "", ""},
		{"2026-12-23", "01:30", "Spring menu", "Facebook", "Post", "नमस्ते, \"you\"\nand you", "a.jpg", "https://example.com/fb", "'=1+1", "Yes", ""},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d: %q", len(rows), len(want), rows)
	}
	for i := range want {
		switch i {
		case 0:
		case 6:
			want[i] = append(want[i], "120", "0", "", "", "", "2026-12-23")
		default:
			want[i] = append(want[i], "", "", "", "", "", "")
		}
		if !slices.Equal(rows[i], want[i]) {
			t.Errorf("row %d:\n got %q\nwant %q", i, rows[i], want[i])
		}
	}

	// Practice posts say so. Files and posts that are gone do not break it.
	w.Live = false
	if _, err := r.Store.DB.Exec(`DELETE FROM post_media; DELETE FROM media`); err != nil {
		t.Fatal(err)
	}
	r.Must(r.Store.DeletePost(first.ID))
	rec, rows = c.log()
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "tapal-practice-posts-") || len(rows) != 6 || rows[0][17] != "Practice mode" || rows[1][6] != "a deleted file, a deleted file" {
		t.Error(rec.Header(), rows)
	}
	for _, row := range rows[1:] {
		if row[17] != "Practice post, not really posted" {
			t.Error(row)
		}
	}
}

func TestPostedLogLeavesOutWhatIsUnsure(t *testing.T) {
	c, _, r := logClient(t)
	r.Pub.Reply = func(j post.Job) error {
		switch j.Text {
		case "refused", "three":
			return post.Rejected{Reason: "No."}
		case "lost":
			return errors.New("lost")
		}
		return nil
	}
	r.Goes("fb", &post.Post{Text: "refused"})
	lost := &post.Post{Text: "lost", Comment: "a link"}
	r.Goes("fb", lost)
	r.Clock = r.Clock.Add(time.Minute)
	chain := &post.Post{Text: "one", More: []post.Part{{Text: "two"}, {Text: "three"}}}
	r.Goes("th", chain)
	r.Tick()
	_, rows := c.log()
	if len(rows) != 2 || rows[1][4] != "Chain, 2 of 3 parts" || rows[1][5] != "one\n\ntwo" || rows[1][10] != "Only the first 2 of 3 parts went out so far. No." {
		t.Fatalf("%q", rows)
	}
	// The time is when it was sent, not when it was due.
	_, err := r.Store.DB.Exec(`UPDATE posts SET run_at = run_at - 7200000 WHERE id = ?`, lost.ID)
	r.Must(err)
	// The user looked: one is there after all, and the chain stays as it is.
	r.Must(r.Store.Resolve(lost.ID, "fb", true))
	r.Must(r.Store.Resolve(chain.ID, "th", true))
	var sent string
	r.Must(r.Store.DB.QueryRow(`SELECT json_extract(sent, '$.at') FROM targets WHERE post_id = ?`, lost.ID).Scan(&sent))
	if at, err := time.Parse(time.RFC3339, sent); err != nil || r.Clock.Sub(at) > 5*time.Minute {
		t.Error("sent at", sent, err)
	}
	lost.Text, lost.Acc, lost.Date = "changed", []string{"x"}, r.Clock.Add(time.Hour)
	r.Must(r.Store.SavePost(lost, false))
	_, rows = c.log()
	if len(rows) != 3 || rows[1][4] != "Chain, 2 parts" || rows[1][10] != "Only the first 2 of 3 parts went out." || rows[2][5] != "lost" || rows[2][8] != "a link" || rows[2][9] != "No" {
		t.Fatalf("%q", rows)
	}
}

// Before Tapal kept a copy when the user said "Yes, it is there", such a post had none.
func TestPostedLogWithoutACopy(t *testing.T) {
	c, _, r := logClient(t)
	p := &post.Post{Text: "old", Comment: "more"}
	r.Goes("fb", p)
	_, err := r.Store.DB.Exec(`UPDATE targets SET sent = ''`)
	r.Must(err)
	_, rows := c.log()
	if len(rows) != 2 || rows[1][5] != "old" || rows[1][8] != "more" || !strings.HasPrefix(rows[1][10], "Tapal kept no copy") {
		t.Fatalf("%q", rows)
	}
}

func TestSafeCell(t *testing.T) {
	for _, s := range []string{"=1", "+1", "-1", "@a", "\t1", "\r1", " =1", "\n=1", "＝1"} {
		if safeCell(s) != "'"+s {
			t.Errorf("%q can run as a formula", s)
		}
	}
	for _, s := range []string{"", " ", "a=1", "https://example.com", "#tag", "'=1", "नमस्ते"} {
		if safeCell(s) != s {
			t.Errorf("%q was changed", s)
		}
	}
}
