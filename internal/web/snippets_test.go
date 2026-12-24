package web

import (
	"strings"
	"testing"
)

func TestSavedTexts(t *testing.T) {
	c, _ := newClient(t)
	const path = "/snippets"
	c.want(c.do("POST", path, `{"name":"a","text":"b"}`), 401, "")
	c.want(c.do("DELETE", path+"/1", ""), 401, "")
	c.login("correct horse")
	c.want(c.do("GET", "/state", ""), 200, `"snippets":[]`)
	c.want(c.do("POST", path, `{"name":" Shop \n address ","text":"\n12 Hill Road\nPune </script> \n"}`), 200, `"snippets":[{"id":1,"name":"Shop address","text":"12 Hill Road\nPune \u003c/script\u003e"}]`)
	c.want(c.do("GET", "/", ""), 200, `Pune \u003c/script\u003e`)
	c.want(c.do("POST", path, `{"name":"coffee tags","text":"#coffee"}`), 200, `"snippets":[{"id":2,"name":"coffee tags","text":"#coffee"},{"id":1,`)

	// Names are unique, also against capitals. A text can keep its own name, or change its capitals.
	c.want(c.do("POST", path, `{"name":"Coffee  Tags","text":"x"}`), 409, "already has this name")
	c.want(c.do("POST", path, `{"id":1,"name":"Coffee tags","text":"x"}`), 409, "already has this name")
	c.want(c.do("POST", path, `{"id":2,"name":"Coffee tags","text":"#coffee #tea"}`), 200, `"name":"Coffee tags","text":"#coffee #tea"},{"id":1,`)

	for body, want := range map[string]string{
		`{"name":" \n","text":"x"}`: "name", `{"text":"x"}`: "name", `{"name":"x"}`: "no text", `{"name":"x","text":" \n "}`: "no text",
		`{"name":"` + strings.Repeat("é", 61) + `","text":"x"}`:   "at most 60",
		`{"name":"x","text":"` + strings.Repeat("é", 3001) + `"}`: "at most 3,000",
		`{"name":1}`: "could not read", `{`: "could not read",
	} {
		c.want(c.do("POST", path, body), 400, want)
	}
	c.want(c.do("POST", path, `{"id":99,"name":"x","text":"x"}`), 409, "saved text no longer exists")
	c.want(c.do("DELETE", path+"/99", ""), 409, "saved text no longer exists")
	c.want(c.do("DELETE", path+"/x", ""), 409, "")
	c.want(c.do("DELETE", path+"/2", ""), 200, `"snippets":[{"id":1,"name":"Shop address"`)
	c.want(c.do("POST", path, `{"name":"`+strings.Repeat("é", 60)+`","text":"`+strings.Repeat("é", 3000)+`"}`), 200, "")
}
