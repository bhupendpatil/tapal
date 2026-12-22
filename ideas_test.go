package main

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMoveIdea(t *testing.T) {
	r := newRig(t)
	one, two := r.add(time.Hour, false, "fb"), r.add(26*time.Hour, true, "x")
	other := r.add(time.Hour, false, "fb")
	_, err := r.store.db.Exec(`INSERT INTO ideas VALUES (1, 'i', '', ''); UPDATE posts SET idea_id = 1 WHERE id IN (?, ?)`, one.ID, two.ID)
	r.must(err)
	day := 24 * time.Hour
	r.must(r.store.MoveIdea(1, map[int64]time.Time{one.ID: one.Date.Add(day), two.ID: two.Date.Add(day)}, r.clock))
	if a, b := r.want(one.ID, scheduled, 0), r.want(two.ID, draft, 0); !a.Date.Equal(one.Date.Add(day)) || !b.Date.Equal(two.Date.Add(day)) {
		t.Fatal(a.Date, b.Date)
	}
	for name, c := range map[string]struct {
		to   map[int64]time.Time
		want error
	}{
		"past":       {map[int64]time.Time{two.ID: r.clock.Add(day), one.ID: r.clock.Add(-time.Minute)}, errPast},
		"other idea": {map[int64]time.Time{one.ID: r.clock.Add(day), other.ID: r.clock.Add(day)}, errStale},
		"gone":       {map[int64]time.Time{one.ID: r.clock.Add(day), 99: r.clock.Add(day)}, errStale},
		"none":       {nil, errStale},
	} {
		if err := r.store.MoveIdea(1, c.to, r.clock); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
		if got := r.want(one.ID, scheduled, 0); !got.Date.Equal(one.Date.Add(day)) {
			t.Error(name, "moved half of the idea")
		}
	}
	r.clock = r.clock.Add(27 * time.Hour)
	r.tick()
	r.want(one.ID, missed, 0)
	r.must(r.store.MoveIdea(1, map[int64]time.Time{one.ID: r.clock}, r.clock))
	r.tick()
	r.want(one.ID, published, 1)
	if err := r.store.MoveIdea(1, map[int64]time.Time{one.ID: r.clock.Add(day)}, r.clock); !errors.Is(err, errStale) {
		t.Error("moved a post that is out:", err)
	}
}

func TestIdeaName(t *testing.T) {
	for in, want := range map[string]string{
		"": "Untitled idea", " \n x": "x", "One two\nthree": "One two",
		strings.Repeat("word ", 20): strings.TrimSpace(strings.Repeat("word ", 12)) + "…",
		strings.Repeat("é", 70):     strings.Repeat("é", 60) + "…",
	} {
		if got := ideaName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestImportAndIdeas(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"2027-01-15-soup/x/caption.md":"When: 10:30\n\n> Soup","2027-01-15-soup/x/a.png":"","notes/x/caption.md":"> no date"}}`), 200, `"at":"2027-01-15T10:30:00+05:30"`)
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"../x":"y"}}`), 400, "could not read")
	c.want(c.do("POST", "/import", `{"zone":"Nowhere","files":{}}`), 400, "time zone")

	past := `{"date":"2026-01-01T10:00:00Z","text":"old","acc":["x"],"options":{"topic":"Food"}}`
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["fb"],"media":[99]}]}`), 400, "missing")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["nobody"]}]}`), 500, "")
	if posts, _ := w.store.Posts(); len(posts) != 0 {
		t.Fatal("half an idea was saved", posts)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[]}`), 400, "no posts")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`]}`), 200, `"source":"2027-01-15-soup"`)
	posts, err := w.store.Posts()
	if err != nil || len(posts) != 1 || posts[0].Status != draft || posts[0].Idea == 0 || posts[0].Options.Topic != "Food" {
		t.Fatalf("%+v %v", posts, err)
	}
	c.want(c.do("DELETE", "/posts/"+strconv.FormatInt(posts[0].ID, 10), ""), 200, `"ideas":[]`)
}

func TestEditIdea(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/ideas/1", `{"name":"x"}`), 401, "")
	c.login("correct horse")
	if err := addMockAccounts(w.store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"folder","posts":[{"date":"2027-01-15T10:00:00Z","text":"a","acc":["fb"]}]}`), 200, `"name":"Soup"`)
	c.want(c.do("POST", "/ideas/1", `{"name":" Winter soup ","notes":"Reply fast\n","source":"other"}`), 200, `"name":"Winter soup","notes":"Reply fast","source":"folder"`)
	c.want(c.do("POST", "/ideas/1", `{"name":"  ","notes":"x"}`), 400, "name")
	c.want(c.do("POST", "/ideas/1", `{"name":"a","notes":"`+strings.Repeat("x", maxTextBytes)+`"}`), 400, "")
	c.want(c.do("POST", "/ideas/99", `{"name":"a"}`), 409, "changed")
	c.want(c.do("GET", "/state", ""), 200, `"name":"Winter soup","notes":"Reply fast"`)
}
