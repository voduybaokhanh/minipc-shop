package ordersvc

import (
	"testing"
	"time"
)

// expirePending needs a live Postgres and the repo has no DB test infra; only env parsing is covered.
func TestDurationFromEnv(t *testing.T) {
	const k = "TEST_DUR"
	cases := []struct {
		val     string
		want    time.Duration
		wantErr bool
	}{
		{"", 15 * time.Minute, false},
		{"30s", 30 * time.Second, false},
		{"abc", 0, true},
		{"0s", 0, true},
		{"-5m", 0, true},
	}
	for _, c := range cases {
		t.Setenv(k, c.val)
		got, err := DurationFromEnv(k, 15*time.Minute)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("%q: got %v, %v", c.val, got, err)
		}
	}
}
