package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/testkit"
)

// The result of a post that is being sent is saved afterwards, so its account has to stay until then.
func TestForgetLoginWaits(t *testing.T) {
	r := testkit.New(t)
	for _, column := range []string{"status", "comment_status"} {
		p := &post.Post{Text: column, Acc: []string{"fb"}, Date: r.Clock.Add(time.Hour)}
		r.Must(r.Store.SavePost(p, false))
		_, err := r.Store.DB.Exec(`UPDATE targets SET `+column+` = 'publishing' WHERE post_id = ?`, p.ID)
		r.Must(err)
		if err := r.Store.ForgetLogin("fb"); !errors.Is(err, store.ErrSending) {
			t.Errorf("%s: %v", column, err)
		}
		_, err = r.Store.DB.Exec(`DELETE FROM targets WHERE post_id = ?`, p.ID)
		r.Must(err)
	}
	r.Must(r.Store.ForgetLogin("fb"))
}
