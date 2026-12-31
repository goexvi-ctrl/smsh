package shell

import (
	"os"
	"path/filepath"
	"testing"
)

// An exec changes the shell it is in, whatever runs it there, and not the one
// around that.
func TestExecRedirects(t *testing.T) {
	for _, tc := range []struct{ name, src, want, file string }{
		{"output", "(exec >f; echo a); echo b", "b\n", "a\n"},
		{"errors", "(exec 2>f; echo a >&2); echo b >&2", "b\n", "a\n"},
		{"input", "echo a >f; echo b >g; { (exec <f; read x; echo $x); read x; echo $x; } <g", "a\nb\n", "a\n"},
		{"nested", "(exec >f; (exec >g; echo a); echo b); echo c", "c\n", "b\n"},
		{"trap", "(trap 'echo bye' EXIT; exec >f); echo b", "b\n", "bye\n"},
		{"substitution", "x=$(exec >f; echo a); echo b$x", "b\n", "a\n"},
		{"stage", "{ exec >f; echo a; } | cat; echo b", "b\n", "a\n"},
		{"eval", "eval 'exec >f'; echo a", "", "a\n"},
		{"eval in a subshell", "(eval 'exec >f'; echo a); echo b", "b\n", "a\n"},
		{"eval in a stage", "{ eval 'exec >f'; echo a; } | cat; echo b", "b\n", "a\n"},
		{"eval with a redirection", "eval 'exec >f; echo a' >g; echo b", "b\n", "a\n"},
		{"eval for input", "echo a >f; eval 'exec <f'; read x; echo $x", "a\n", "a\n"},
		{"source", "echo 'exec >f' >r; . ./r; echo a", "", "a\n"},
		{"source in eval", "echo 'exec >f' >r; eval 'source ./r'; echo a", "", "a\n"},
		{"command", "command exec >f; echo a", "", "a\n"},
		{"command eval", "command eval 'exec >f'; echo a", "", "a\n"},
		{"script", "echo '#!' >r; echo 'exec >f; echo a' >>r; ./r; echo b", "b\n", "a\n"},
		{"group", "{ exec >f; }; echo a", "", "a\n"},
	} {
		dir := tempDir(t)
		got, _ := timedRun(t, dir, tc.src)
		file, _ := os.ReadFile(filepath.Join(dir, "f"))
		if got != tc.want || string(file) != tc.file {
			t.Errorf("%s: got %q and %q in f, want %q and %q", tc.name, got, file, tc.want, tc.file)
		}
	}
}

// Whatever runs in a copy of the shell runs its EXIT trap, once.
func TestExitTrapOfCopy(t *testing.T) {
	const trap = "trap 'echo bye $?' EXIT; "
	for _, tc := range []struct{ name, src, want string }{
		{"stage", "{ " + trap + "echo x; } | cat; echo end", "x\nbye 0\nend\n"},
		{"stage that exits", "{ " + trap + "exit 3; } | cat; echo end $?", "bye 3\nend 0\n"},
		{"middle stage", "echo x | { " + trap + "cat; } | cat", "x\nbye 0\n"},
		{"function", "f() { " + trap + "echo x; }; f | cat; echo end", "x\nbye 0\nend\n"},
		{"subshell as a stage", "(" + trap + "echo x) | cat", "x\nbye 0\n"},
		{"job", "{ " + trap + "echo x; } & wait; echo end", "x\nbye 0\nend\n"},
		{"job that exits", "{ " + trap + "exit 3; } & wait; echo end", "bye 3\nend\n"},
		{"stage without a reader", "{ trap 'echo bye >&2' EXIT; while :; do echo y; done; } | head -n 1", "y\nbye\n"},
		{"not that of the shell", trap + "echo x | cat; : & wait; echo end", "x\nend\n"},
		{"last stage", "echo x | { " + trap + "cat; }; echo end", "x\nend\n"},
	} {
		if got, _ := timedRun(t, tempDir(t), tc.src); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
