// Package testkit runs the scheduler against a pretend platform, for tests.
package testkit

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
)

type FakePub struct {
	Mu           sync.Mutex
	Sent         []post.Job
	Reply        func(post.Job) error
	Comments     []post.Job
	CommentReply func(post.Job) error
	Prepared     []post.Job
	OnPrepare    func(context.Context, post.Job) error
	Checked      []post.Job
	OnCheck      func(post.Job) (post.Receipt, error)
	Measured     []post.Job
	OnStats      func(context.Context, post.Job) (post.Stats, error)
}

func (f *FakePub) Prepare(ctx context.Context, j post.Job) error {
	f.Mu.Lock()
	f.Prepared = append(f.Prepared, j)
	f.Mu.Unlock()
	if f.OnPrepare != nil {
		return f.OnPrepare(ctx, j)
	}
	return nil
}

func (f *FakePub) Check(_ context.Context, j post.Job) (post.Receipt, error) {
	f.Mu.Lock()
	f.Checked = append(f.Checked, j)
	f.Mu.Unlock()
	if f.OnCheck != nil {
		return f.OnCheck(j)
	}
	return post.Receipt{}, post.ErrCannotCheck
}

func (f *FakePub) Publish(_ context.Context, j post.Job) (post.Receipt, error) {
	f.Mu.Lock()
	f.Sent = append(f.Sent, j)
	f.Mu.Unlock()
	if f.Reply != nil {
		if err := f.Reply(j); err != nil {
			return post.Receipt{}, err
		}
	}
	return post.Receipt{ID: "id-" + j.Account, URL: "https://example.com/" + j.Account}, nil
}

func (f *FakePub) Comment(_ context.Context, j post.Job) error {
	f.Mu.Lock()
	f.Comments = append(f.Comments, j)
	f.Mu.Unlock()
	if f.CommentReply != nil {
		return f.CommentReply(j)
	}
	return nil
}

// Stats has numbers only if a test gives them.
func (f *FakePub) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	f.Mu.Lock()
	f.Measured = append(f.Measured, j)
	f.Mu.Unlock()
	if f.OnStats != nil {
		return f.OnStats(ctx, j)
	}
	return nil, post.ErrNoStats
}

type Rig struct {
	*testing.T
	Path  string
	Store *store.Store
	Pub   *FakePub
	S     *schedule.Scheduler
	Clock time.Time
}

func New(t *testing.T) *Rig {
	r := &Rig{T: t, Path: filepath.Join(t.TempDir(), "a folder #1", "..", "tapal test.db"), Pub: &FakePub{}, Clock: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	r.Path = filepath.Clean(r.Path)
	r.Open()
	for _, a := range []string{"fb", "x"} {
		if _, err := r.Store.DB.Exec(`INSERT INTO accounts (id, platform, name) VALUES (?, ?, ?)`, a, a, a); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { r.Store.Close() })
	return r
}

func (r *Rig) Must(err error) {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
}

func (r *Rig) Open() {
	st, err := store.Open(r.Path)
	r.Must(err)
	r.Store = st
	r.S = &schedule.Scheduler{Store: st, Pub: r.Pub, Now: func() time.Time { return r.Clock }}
}

func (r *Rig) Add(in time.Duration, asDraft bool, acc ...string) *post.Post {
	r.Helper()
	p := &post.Post{Date: r.Clock.Add(in), Text: "hello", Acc: acc}
	r.Must(r.Store.SavePost(p, asDraft))
	return p
}

func (r *Rig) Tick() {
	r.Helper()
	r.Must(r.S.Tick())
	r.S.Wait()
}

func (r *Rig) Want(id int64, status string, sent int) *post.Post {
	r.Helper()
	posts, err := r.Store.Posts()
	r.Must(err)
	for _, p := range posts {
		if p.ID == id {
			if p.Status != status || sent >= 0 && len(r.Pub.Sent) != sent {
				r.Fatalf("got status %q after %d sends, want %q after %d", p.Status, len(r.Pub.Sent), status, sent)
			}
			return p
		}
	}
	r.Fatalf("post %d not found", id)
	return nil
}

// DataDir moves the rig's store into a data folder like the real one.
func DataDir(t *testing.T) (*Rig, string) {
	r := New(t)
	dir := filepath.Dir(r.Path)
	r.Must(r.Store.Close())
	r.Must(os.Rename(r.Path, filepath.Join(dir, "tapal.db")))
	r.Path = filepath.Join(dir, "tapal.db")
	r.Open()
	r.Must(os.MkdirAll(filepath.Join(dir, "media"), 0o700))
	return r, dir
}

func (r *Rig) File(dir, name string) int64 {
	r.Helper()
	r.Must(os.WriteFile(filepath.Join(dir, "media", name), []byte("data of "+name), 0o600))
	var id int64
	r.Must(r.Store.DB.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, 'image', 1) RETURNING id`, name, name).Scan(&id))
	return id
}

func (r *Rig) Media(name, kind string, data []byte) int64 {
	r.Helper()
	r.Must(os.WriteFile(filepath.Join(r.S.MediaDir, name), data, 0o600))
	var id int64
	r.Must(r.Store.DB.QueryRow(`INSERT INTO media (file, name, kind, size) VALUES (?, ?, ?, ?) RETURNING id`, name, name, kind, len(data)).Scan(&id))
	return id
}

// Goes saves a post for now, lets the scheduler work, and returns how it ended.
func (r *Rig) Goes(account string, p *post.Post) post.Target {
	r.Helper()
	p.Date, p.Acc = r.Clock, []string{account}
	r.Must(r.Store.SavePost(p, false))
	r.Tick()
	r.Tick() // the comment
	return r.Target(account, p.ID)
}

func (r *Rig) Target(account string, id int64) post.Target {
	r.Helper()
	posts, err := r.Store.Posts()
	r.Must(err)
	i := slices.IndexFunc(posts, func(q *post.Post) bool { return q.ID == id })
	return posts[i].Targets[account]
}
