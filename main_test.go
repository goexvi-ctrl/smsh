package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// What smsh takes its commands from.
func TestCommandSource(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "smsh")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for name, text := range map[string]string{"script": "echo script $*", ".smshrc": "echo startup"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{nil, "echo input", "input\n"},
		{[]string{"script", "a"}, "echo input", "script a\n"},
		{[]string{"-c", "echo $0 $1", "x", "y"}, "echo input", "x y\n"},
		{[]string{"-c", ""}, "echo input", ""},
		{[]string{"-c", "", "script"}, "echo input", ""},
		{nil, "", ""}, // from /dev/null, which is a device but no terminal
	} {
		cmd := exec.Command(bin, tc.args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HOME="+dir)
		if tc.stdin != "" {
			cmd.Stdin = strings.NewReader(tc.stdin)
		}
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != tc.want {
			t.Errorf("smsh %q of %q: %q, %v, not %q", tc.args, tc.stdin, out, err, tc.want)
		}
	}
}
