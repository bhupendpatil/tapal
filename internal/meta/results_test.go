package meta

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
)

var _, _ post.Measurer = Publisher{}, InstagramPublisher{}

// insightsOf answers like Meta's insights: a value for each name.
func insightsOf(pairs ...string) string {
	var all []string
	for i := 0; i < len(pairs); i += 2 {
		all = append(all, fmt.Sprintf(`{"name":%q,"period":"lifetime","values":[{"value":%s}]}`, pairs[i], pairs[i+1]))
	}
	return `{"data":[` + strings.Join(all, ",") + `]}`
}

func TestFacebookResults(t *testing.T) {
	const counts = `{"id":"5_100","shares":{"count":2},"reactions":{"data":[],"summary":{"total_count":7}},"comments":{"data":[],"summary":{"total_count":0}}}`
	comments := `{"id":"300","comments":{"data":[],"summary":{"total_count":3}}}`
	no := func(code, sub int) string {
		return fmt.Sprintf(`{"error":{"code":%d,"error_subcode":%d,"message":"for developers"}}`, code, sub)
	}
	type stats = post.Stats
	for name, c := range map[string]struct {
		id, kind      string
		node, results string
		status        int // of the results
		want          stats
	}{
		"post":              {"5_100", "", counts, insightsOf("post_media_view", "90"), 200, stats{post.Views: 90, post.Likes: 7, post.Comments: 0, post.Shares: 2}},
		"small Page":        {"5_100", "", counts, `{"data":[]}`, 200, stats{post.Likes: 7, post.Comments: 0, post.Shares: 2}},
		"no such metric":    {"5_100", "", counts, no(100, 0), 400, stats{post.Likes: 7, post.Comments: 0, post.Shares: 2}},
		"no shares told":    {"5_100", "", `{"reactions":{"summary":{"total_count":1}}}`, `{"data":[]}`, 200, stats{post.Likes: 1}},
		"Reel":              {"300", "reel", comments, insightsOf("fb_reels_total_plays", "50", "post_video_likes_by_reaction_type", `{"REACTION_LIKE":4,"REACTION_LOVE":1}`, "post_video_social_actions", `{"COMMENT":3,"SHARE":2}`, "post_video_retention_graph", `{"0":0.5}`), 200, stats{post.Views: 50, post.Likes: 5, post.Comments: 3, post.Shares: 2}},
		"video":             {"400", "", comments, insightsOf("total_video_views", "40", "total_video_reactions_by_type_total", `{}`, "total_video_stories_by_action_type", `{"like":4,"share":1}`), 200, stats{post.Views: 40, post.Likes: 0, post.Comments: 3, post.Shares: 1}},
		"video, empty list": {"400", "", comments, insightsOf("total_video_reactions_by_type_total", `[]`), 200, stats{post.Likes: 0, post.Comments: 3}},
		"Story":             {"1234", "story", "", insightsOf("story_media_view", "12"), 200, stats{post.Views: 12}},
	} {
		_, f, p := liveRig(t)
		f.on("/"+c.id, 200, c.node)
		f.on("/"+c.id+"/insights", c.status, c.results)
		f.on("/"+c.id+"/video_insights", c.status, c.results)
		got, err := p.Stats(t.Context(), post.Job{Account: "fb", RemoteID: c.id, Options: post.Options{Kind: c.kind}, Sent: &post.Sent{At: time.Now()}})
		if err != nil || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: got %v %v, want %v", name, got, err, c.want)
		}
	}

	for name, c := range map[string]struct {
		path, answer string
		status       int
		says         string // of a Rejected
		none         bool
	}{
		"no permission": {"/5_100/insights", no(200, 0), 403, "read_insights", false},
		"deleted":       {"/5_100", no(100, 33), 400, "", true},
		"login ended":   {"/5_100", no(190, 0), 400, "login has ended", false},
		"trouble":       {"/5_100/insights", "", 502, "", false},
		"busy":          {"/5_100", no(4, 0), 400, "", false},
	} {
		_, f, p := liveRig(t)
		f.on("/5_100", 200, counts)
		f.on("/5_100/insights", 200, `{"data":[]}`)
		f.on(c.path, c.status, c.answer)
		_, err := p.Stats(t.Context(), post.Job{Account: "fb", RemoteID: "5_100"})
		var no post.Rejected
		if err == nil || errors.Is(err, post.ErrNoStats) != c.none || errors.As(err, &no) != (c.says != "") || !strings.Contains(no.Reason, c.says) || strings.Contains(err.Error(), "TOKEN") {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, f, p := liveRig(t)
	if _, err := p.Stats(t.Context(), post.Job{Account: "fb", RemoteID: "5_100", Sent: &post.Sent{At: time.Now().AddDate(-3, 0, 0)}}); err != post.ErrNoStats || len(f.asked) != 0 {
		t.Error("asked about something too old:", err)
	}
}

func TestInstagramResults(t *testing.T) {
	for name, c := range map[string]struct {
		kind   string
		ago    time.Duration
		status int
		answer string
		want   post.Stats
		says   string
		none   bool
	}{
		"post":            {"", 0, 200, insightsOf("views", "80", "likes", "9", "comments", "0", "shares", "2", "reposts", "1", "saved", "4"), post.Stats{post.Views: 80, post.Likes: 9, post.Comments: 0, post.Shares: 3, post.Saves: 4}, "", false},
		"only some":       {"reel", 0, 200, insightsOf("views", "80"), post.Stats{post.Views: 80}, "", false},
		"Story":           {"story", time.Hour, 200, insightsOf("views", "8", "shares", "0"), post.Stats{post.Views: 8, post.Shares: 0}, "", false},
		"old Story":       {"story", 25 * time.Hour, 200, insightsOf("views", "8"), nil, "", true},
		"few viewers":     {"story", 0, 400, `{"error":{"code":10,"message":"(#10) Not enough viewers for the media to show insights"}}`, nil, "", false},
		"nothing yet":     {"", 0, 200, `{"data":[]}`, nil, "", false},
		"no permission":   {"", 0, 400, `{"error":{"code":10,"message":"(#10) Application does not have permission for this action"}}`, nil, "instagram_manage_insights", false},
		"deleted":         {"", 0, 400, `{"error":{"code":100,"error_subcode":33,"message":"does not exist"}}`, nil, "", true},
		"no answer":       {"", 0, 502, ``, nil, "", false},
		"far in the past": {"", 3 * 365 * 24 * time.Hour, 200, insightsOf("views", "8"), nil, "", true},
	} {
		_, f, p := instagramRig(t)
		f.fail["/900/insights"] = func() (int, string) { return c.status, c.answer }
		got, err := p.Stats(t.Context(), post.Job{Account: "ig", RemoteID: "900", Options: post.Options{Kind: c.kind}, Sent: &post.Sent{At: time.Now().Add(-c.ago)}})
		var no post.Rejected
		if fmt.Sprint(got) != fmt.Sprint(c.want) || (err == nil) != (c.want != nil) || errors.Is(err, post.ErrNoStats) != c.none || errors.As(err, &no) != (c.says != "") || !strings.Contains(no.Reason, c.says) {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}

func TestTagsAreSpread(t *testing.T) {
	for n := 1; n <= 20; n++ {
		list := tags(make([]string, n), true)
		seen := map[string]bool{}
		for _, one := range strings.Split(list, "},{") {
			seen[strings.Trim(one, "[{}]")] = true
		}
		if len(seen) != n {
			t.Errorf("%d people share places: %s", n, list)
		}
	}
}
