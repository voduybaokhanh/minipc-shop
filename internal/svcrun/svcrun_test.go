package svcrun

import "testing"

func TestParseFailRate(t *testing.T) {
	for s, ok := range map[string]bool{"0": true, "0.5": true, "1": true, "1.1": false, "-1": false, "x": false} {
		if _, err := ParseFailRate(s); (err == nil) != ok {
			t.Errorf("%q: err=%v", s, err)
		}
	}
}

func TestParseLatencyMS(t *testing.T) {
	for s, ok := range map[string]bool{"0": true, "250": true, "-1": false, "x": false} {
		if _, err := ParseLatencyMS(s); (err == nil) != ok {
			t.Errorf("%q: err=%v", s, err)
		}
	}
}

func TestRequire(t *testing.T) {
	t.Setenv("A_SET", "v")
	t.Setenv("B_EMPTY", "")
	if _, err := Require("A_SET", "B_EMPTY"); err == nil {
		t.Fatal("want error for empty var")
	}
	m, err := Require("A_SET")
	if err != nil || m["A_SET"] != "v" {
		t.Fatalf("got %v %v", m, err)
	}
}
