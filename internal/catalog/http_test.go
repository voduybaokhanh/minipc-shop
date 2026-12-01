package catalog

import (
	"net/url"
	"testing"
)

func TestParsePage(t *testing.T) {
	cases := []struct {
		q          string
		limit, off int
		bad        bool
	}{
		{"", 20, 0, false},
		{"limit=500&offset=5", 100, 5, false},
		{"limit=0", 0, 0, true},
		{"limit=abc", 0, 0, true},
		{"offset=-1", 0, 0, true},
	}
	for _, c := range cases {
		q, _ := url.ParseQuery(c.q)
		l, o, err := parsePage(q)
		if (err != nil) != c.bad || l != c.limit || o != c.off {
			t.Errorf("%q: got %d,%d,%v", c.q, l, o, err)
		}
	}
}
