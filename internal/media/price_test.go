package media

import (
	"encoding/json"
	"os"
	"testing"
)

func TestXCost(t *testing.T) {
	data, err := os.ReadFile("testdata/prices.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text, Reply string
		Files, Alts int
		Cost        int64
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) < 10 {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := XCost(c.Text, c.Reply, c.Files, c.Alts); got != c.Cost {
			t.Errorf("%+v: %d", c, got)
		}
	}
}
