package youtube

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

// Stats asks how a video is doing. YouTube leaves out what is hidden, such as likes or comments that are turned off.
func (p Publisher) Stats(ctx context.Context, j post.Job) (post.Stats, error) {
	login, _, err := p.app.login(ctx)
	if err != nil {
		return nil, err
	}
	if !videoID.MatchString(j.RemoteID) {
		return nil, post.ErrNoStats
	}
	v, err := p.look(ctx, j.RemoteID, "snippet,status,statistics")
	var no answered
	switch {
	case errors.As(err, &no) && (no.kind == "quotaExceeded" || no.kind == "dailyLimitExceeded"): // nothing the user has to do
		return nil, post.RetryLater{Reason: "Your app has used up what YouTube allows in a day.", After: untilReset(time.Now())}
	case err != nil:
		return nil, err
	case v == nil || v.gone():
		return nil, post.ErrNoStats
	case v.Snippet.ChannelID != login.ID: // YouTube's rules allow keeping numbers only with the permission of the video's owner
		return nil, post.Rejected{Reason: "This video is on another YouTube channel. Connect that channel again in Accounts to see how it does."}
	}
	out := post.Stats{}
	for theirs, ours := range map[string]string{"viewCount": post.Views, "likeCount": post.Likes, "commentCount": post.Comments} {
		if n, err := strconv.ParseInt(v.Statistics[theirs], 10, 64); err == nil {
			out[ours] = n
		}
	}
	return out, nil
}
