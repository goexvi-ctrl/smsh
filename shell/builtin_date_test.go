package shell

import (
	"testing"
	"time"
)

func TestDateLayout(t *testing.T) {
	for _, tc := range []struct {
		day  int
		want string
	}{
		{3, "Thu Dec  3 17:04:05 UTC 2026"},
		{31, "Thu Dec 31 17:04:05 UTC 2026"},
	} {
		if got := time.Date(2026, 12, tc.day, 17, 4, 5, 0, time.UTC).Format(dateLayout); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	now := time.Now()
	got := output(New(), "date -u")
	at, err := time.Parse(dateLayout+"\n", got)
	if err != nil || at.Before(now.Add(-time.Second)) || at.After(now.Add(time.Minute)) {
		t.Errorf("date -u: %q, %v", got, err)
	}
}
