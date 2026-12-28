package linkedin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Stats works for Pages only: the numbers of a profile need a permission that comes with an approved app.
// Each call is one of the 100 requests that a new Page app has in a day, for posting too.
func (p Publisher) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	// LinkedIn counts the last 12 months only, and would answer an older post with nothing, which means 0.
	if !p.app.page || !postID.MatchString(j.RemoteID) || j.Sent == nil || j.Sent.At.Before(time.Now().AddDate(-1, 0, 0)) {
		return nil, post.ErrNoStats
	}
	login, err := p.store.Login(j.Account, p.vault)
	if err != nil {
		return nil, err
	}
	kind := "shares"
	if strings.HasPrefix(j.RemoteID, "urn:li:ugcPost:") {
		kind = "ugcPosts"
	}
	var got struct {
		Elements []struct {
			Share, UgcPost       string
			TotalShareStatistics struct{ ImpressionCount, LikeCount, CommentCount, ShareCount int64 }
		}
	}
	_, err = p.call(ctx, login, "GET", "/rest/organizationalEntityShareStatistics?q=organizationalEntity&organizationalEntity="+url.QueryEscape(login.ID)+
		"&"+kind+"=List("+url.QueryEscape(j.RemoteID)+")", nil, &got)
	var no refused
	if errors.As(err, &no) && no.status == http.StatusForbidden {
		return nil, post.Rejected{Reason: "LinkedIn shows how posts did only to a super admin of the Page. Ask for that role on LinkedIn, then connect again in Accounts."}
	}
	if err != nil {
		return nil, err
	}
	for _, e := range got.Elements {
		if e.Share+e.UgcPost == j.RemoteID {
			n := e.TotalShareStatistics
			// Likes can go below 0, when people take back the ones that an ad got.
			return post.Stats{post.Views: n.ImpressionCount, post.Likes: max(0, n.LikeCount), post.Comments: n.CommentCount, post.Shares: n.ShareCount}, nil
		}
	}
	if len(got.Elements) > 0 {
		return nil, errors.New("LinkedIn answered about another post")
	}
	return post.Stats{post.Views: 0, post.Likes: 0, post.Comments: 0, post.Shares: 0}, nil // LinkedIn leaves out posts that nobody has seen yet
}
