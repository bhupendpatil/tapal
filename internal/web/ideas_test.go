package web

import (
	"strconv"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/store"
)

func TestImportAndIdeas(t *testing.T) {
	c, w := newClient(t)
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"2027-01-15-soup/x/caption.md":"When: 10:30\n\n> Soup","2027-01-15-soup/x/a.png":"","notes/x/caption.md":"> no date"}}`), 200, `"at":"2027-01-15T10:30:00+05:30"`)
	c.want(c.do("POST", "/import", `{"zone":"Asia/Kolkata","files":{"../x":"y"}}`), 400, "could not read")
	c.want(c.do("POST", "/import", `{"zone":"Nowhere","files":{}}`), 400, "time zone")

	past := `{"date":"2026-01-01T10:00:00Z","text":"old","acc":["x"],"options":{"topic":"Food"}}`
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["fb"],"media":[99]}]}`), 400, "missing")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[`+past+`,{"date":"2027-01-15T10:00:00Z","text":"b","acc":["nobody"]}]}`), 500, "")
	if posts, _ := w.Store.Posts(); len(posts) != 0 {
		t.Fatal("half an idea was saved", posts)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","posts":[]}`), 400, "no posts")
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"2027-01-15-soup","posts":[`+past+`]}`), 200, `"source":"2027-01-15-soup"`)
	posts, err := w.Store.Posts()
	if err != nil || len(posts) != 1 || posts[0].Status != store.Draft || posts[0].Idea == 0 || posts[0].Options.Topic != "Food" {
		t.Fatalf("%+v %v", posts, err)
	}
	c.want(c.do("DELETE", "/posts/"+strconv.FormatInt(posts[0].ID, 10), ""), 200, `"ideas":[]`)
}

func TestEditIdea(t *testing.T) {
	c, w := newClient(t)
	c.want(c.do("POST", "/ideas/1", `{"name":"x"}`), 401, "")
	c.login("correct horse")
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	c.want(c.do("POST", "/ideas", `{"name":"Soup","notes":"n","source":"folder","posts":[{"date":"2027-01-15T10:00:00Z","text":"a","acc":["fb"]}]}`), 200, `"name":"Soup"`)
	c.want(c.do("POST", "/ideas/1", `{"name":" Winter soup ","notes":"Reply fast\n","source":"other"}`), 200, `"name":"Winter soup","notes":"Reply fast","source":"folder"`)
	c.want(c.do("POST", "/ideas/1", `{"name":"  ","notes":"x"}`), 400, "name")
	c.want(c.do("POST", "/ideas/1", `{"name":"a","notes":"`+strings.Repeat("x", maxTextBytes)+`"}`), 400, "")
	c.want(c.do("POST", "/ideas/99", `{"name":"a"}`), 409, "changed")
	c.want(c.do("GET", "/state", ""), 200, `"name":"Winter soup","notes":"Reply fast"`)
}
