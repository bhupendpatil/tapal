package web

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/store"
)

func aiClient(t *testing.T) (*client, *Web, func(tool, args string) (string, bool)) {
	c, w := newClient(t)
	w.Base = "https://tapal.example"
	if err := store.AddAccounts(w.Store); err != nil {
		t.Fatal(err)
	}
	c.login("correct horse")
	c.want(c.do("POST", "/settings", `{"zone":"Asia/Kolkata","usual":{}}`), 200, `"ai":false`)
	rec := c.do("POST", "/settings/ai", `{"on":true}`)
	c.want(rec, 200, `"ai":true`)
	var got struct{ Key, Address string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Address != "https://tapal.example/mcp" || len(got.Key) < 30 {
		t.Fatal(got, err)
	}
	c.cookie = nil
	return c, w, func(tool, args string) (string, bool) {
		t.Helper()
		rec := c.do("POST", "/mcp", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`, "Authorization", "Bearer "+got.Key)
		var out struct {
			ID     int
			Result struct {
				Content []struct{ Text string }
				IsError bool
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || out.ID != 7 || len(out.Result.Content) != 1 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return out.Result.Content[0].Text, !out.Result.IsError
	}
}

func TestAIKey(t *testing.T) {
	c, w := newClient(t)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	c.want(c.do("POST", "/settings/ai", `{"on":true}`), 401, "")
	for _, key := range []string{"", "Bearer ", "Bearer x"} { // off: nothing gets in, not even an empty key
		c.want(c.do("POST", "/mcp", list, "Authorization", key), 401, "")
	}
	c.login("correct horse")
	c.want(c.do("POST", "/mcp", list), 401, "") // the login of the page is not enough
	key := func() string {
		var got struct{ Key string }
		json.Unmarshal(c.do("POST", "/settings/ai", `{"on":true}`).Body.Bytes(), &got)
		return "Bearer " + got.Key
	}
	first := key()
	c.want(c.do("POST", "/mcp", list, "Authorization", first), 200, "save_post")
	second := key()
	c.want(c.do("POST", "/mcp", list, "Authorization", first), 401, "")
	c.want(c.do("POST", "/mcp", list, "Authorization", second), 200, "")
	if hash, _ := w.Store.AIKey(); strings.Contains(second, hash) || strings.Contains(c.do("GET", "/state", "").Body.String(), hash) {
		t.Error("the key or its hash can be read")
	}
	c.want(c.do("POST", "/settings/ai", `{"on":false}`), 200, `"ai":false`)
	c.want(c.do("POST", "/mcp", list, "Authorization", second), 401, "")
	third := key()
	c.cookie = nil
	c.want(c.do("GET", "/state", "", "Authorization", third), 401, "") // the key opens nothing else
	c.want(c.do("DELETE", "/posts/1", "", "Authorization", third), 401, "")
	c.want(c.do("GET", "/mcp", "", "Authorization", third), 405, "")
	c.want(c.do("POST", "/mcp", list, "Authorization", third, "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"), 403, "")

	do := func(body string, code int, want string, header ...string) {
		t.Helper()
		c.want(c.do("POST", "/mcp", body, append(header, "Authorization", third)...), code, want)
	}
	do(`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, 200, `"protocolVersion":"2025-06-18"`)
	do(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`, 200, `"protocolVersion":"2025-11-25"`)
	do(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202, "")
	do(`{"jsonrpc":"2.0","id":1,"method":"nope"}`, 200, "-32601")
	do(`[]`, 400, "-32700")
	do(list, 400, "-32022", "MCP-Protocol-Version", "2099-01-01")
	do(list, 400, "-32020", "MCP-Protocol-Version", "2026-07-28")
	do(list, 200, "save_post", "MCP-Protocol-Version", "2026-07-28", "Mcp-Method", "tools/list")
	do(`{"jsonrpc":"2.0","id":1,"method":"server/discover"}`, 200, `"supportedVersions":["2026-07-28"`, "MCP-Protocol-Version", "2026-07-28", "Mcp-Method", "server/discover")
	do(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_post"}}`, 200, "-32602")
	var tools []struct{ Name string }
	if err := json.Unmarshal([]byte(aiTools), &tools); err != nil || len(tools) != 4 {
		t.Error(tools, err)
	}
}

func TestAIPlansPosts(t *testing.T) {
	c, w, call := aiClient(t)
	ok := func(tool, args, want string) {
		t.Helper()
		if text, ok := call(tool, args); !ok || !strings.Contains(text, want) {
			t.Fatalf("%v %s", ok, text)
		}
	}
	no := func(args, want string) {
		t.Helper()
		if text, ok := call("save_post", args); ok || !strings.Contains(text, want) {
			t.Fatalf("%v %s", ok, text)
		}
	}
	ok("get_status", `{}`, `"time_zone":"Asia/Kolkata"`)
	ok("save_post", `{"text":"An idea","places":["facebook","x"],"own_texts":{"x":"Short"}}`, `"status":"draft`)
	day := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	ok("save_post", `{"id":1,"when":"`+day+` 18:30","schedule":true,"first_comment":"More"}`, `"status":"scheduled"`)
	posts, _ := w.Store.Posts()
	want, _ := time.Parse("2006-01-02 15:04 -0700", day+" 18:30 +0530")
	if p := posts[0]; p.Status != store.Scheduled || !p.Date.Equal(want) || p.Text != "An idea" || p.Per["x"] != "Short" || p.Comment != "More" || len(p.Acc) != 2 {
		t.Fatalf("%+v", p)
	}
	ok("save_post", `{"id":1,"text":"Better"}`, `"status":"scheduled"`) // a change does not stop it
	ok("save_post", `{"id":1,"own_texts":{"x":""},"options":{"link":"https://example.com"}}`, `scheduled`)
	ok("save_post", `{"id":1,"options":{"topic":"Tea"}}`, `scheduled`)
	ok("list_posts", `{"status":"scheduled"}`, `"text":"Better","first_comment":"More","options":{"topic":"Tea","link":"https://example.com"}`)
	ok("save_post", `{"id":1,"schedule":false}`, `"status":"draft`)
	ok("list_posts", `{"status":"scheduled"}`, `"posts":[]`)
	ok("save_post", `{"text":"One","places":["threads"],"thread":["Two","Three"],"when":"`+day+`T09:00","schedule":true}`, "scheduled")

	soon := time.Now().UTC().Add(330*time.Minute + 5*time.Minute).Format(aiWhen)
	no(`{"text":"x","places":["facebook"],"when":"`+soon+`","schedule":true}`, "at least 10 minutes")
	no(`{"text":"x","places":["facebook"],"schedule":true}`, "Say when")
	no(`{"text":"x","places":["facebook"],"when":"tomorrow"}`, "looks like")
	no(`{"text":"x","places":["myspace"]}`, "does not know the place")
	no(`{"text":"x","now":true}`, "could not read")
	no(`{"text":"x","options":{"nope":1}}`, "could not read")
	no(`{"id":99,"text":"x"}`, "no longer exists")
	no(`{"text":"No picture","places":["instagram"],"when":"`+day+` 09:00","schedule":true}`, "Instagram")

	// One file for each address, without the key.
	text, _ := call("add_file", `{}`)
	var to struct {
		Address string `json:"send_to"`
	}
	json.Unmarshal([]byte(text), &to)
	path := strings.TrimPrefix(to.Address, "https://tapal.example") + "?name=clip.mp4"
	rec := c.do("PUT", path, "\x00\x00\x00\x18ftypmp42"+strings.Repeat("\x00", 600))
	c.want(rec, 200, `"kind":"video"`)
	c.want(c.do("PUT", path, "again"), 404, "used already")
	c.want(c.do("PUT", "/mcp/files/nope", "x"), 404, "")
	var file Media
	json.Unmarshal(rec.Body.Bytes(), &file)
	clip := fmt.Sprintf(`"text":"Clip","places":["youtube"],"files":[%d],"options":{"title":"Clip"},"when":"%s 09:00"`, file.ID, day)
	no(`{`+clip+`,"schedule":true}`, "terms")
	ok("save_post", `{`+clip+`}`, "draft")
	ok("list_posts", `{"status":"draft"}`, `"name":"clip.mp4"`)
	no(`{"files":[12345]}`, "missing")

	// What is out stays as it is.
	if _, err := w.Store.DB.Exec(`UPDATE posts SET draft = 0 WHERE id = 1; UPDATE targets SET status = 'published' WHERE post_id = 1`); err != nil {
		t.Fatal(err)
	}
	no(`{"id":1,"text":"x"}`, "out already")
	ok("list_posts", `{}`, `"status":"published"`)
}
