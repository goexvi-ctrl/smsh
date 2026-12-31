package shell

import (
	"testing"
)

// read fails when its input does, or a loop around it would never end.
func TestReadError(t *testing.T) {
	const want = "read: standard input: is a directory\ndone\n"
	if got, _ := timedRun(t, tempDir(t), "mkdir d; while read x; do :; done <d; echo done"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
