package media

import "testing"

func TestXCost(t *testing.T) {
	for _, c := range []struct {
		text, reply string
		alts        int
		want        int64
	}{
		{"hello", "", 0, 15_000}, {"", " ", 0, 15_000}, {"hello", "more", 0, 30_000}, {"photos", "", 4, 35_000},
		{"see example.com", "", 0, 200_000}, {"hello", "https://example.com/a", 1, 220_000},
	} {
		if got := XCost(c.text, c.reply, c.alts); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}
