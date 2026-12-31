package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShBuiltin(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(file, []byte("echo file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ cmd, in, out string }{
		{"sh", "for i in 1 2; do echo $i; done\n", "1\n2\n"},
		{"smsh", "echo hi\n", "hi\n"},
		{"sh -c 'echo hi'", "", "hi\n"},
		{"sh '" + file + "'", "", "file\n"},
		{"x=1; sh -c 'x=2'; echo $x", "", "1\n"},
	} {
		var out, errs strings.Builder
		status := New().Run(tt.cmd, NewIO(strings.NewReader(tt.in), &out, &errs))
		if out.String() != tt.out || errs.String() != "" || status != 0 {
			t.Errorf("%s: got %q, stderr %q, status %d; want %q", tt.cmd, out.String(), errs.String(), status, tt.out)
		}
	}
}
