package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A runCase is a script and what it must do, run in an empty directory that
// holds s.sh, which prints its name, arguments and input.
type runCase struct {
	name, cmd, in, out, err string
	status                  int
}

func runCases(t *testing.T, cases []runCase) {
	dir := t.TempDir()
	t.Chdir(dir)
	script := "echo \"$# [$0] [$1] [$2]\"\ncat\n"
	if err := os.WriteFile(filepath.Join(dir, "s.sh"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var out, errs strings.Builder
			sio := NewIO(strings.NewReader(tt.in), &out, &errs)
			sh := New()
			sh.Run(tt.cmd, sio)
			sh.RunExitTrap(sio)
			if out.String() != tt.out || errs.String() != tt.err || sh.Status() != tt.status {
				t.Errorf("%s\n got %q, stderr %q, status %d\nwant %q, stderr %q, status %d", tt.cmd,
					out.String(), errs.String(), sh.Status(), tt.out, tt.err, tt.status)
			}
		})
	}
}

func TestShBuiltin(t *testing.T) {
	runCases(t, []runCase{
		{name: "stdin", cmd: "sh", in: "for i in 1 2; do echo $i; done\n", out: "1\n2\n"},
		{name: "smsh", cmd: "smsh", in: "echo hi\n", out: "hi\n"},
		{name: "stdin name", cmd: "sh", in: "echo $0 $#\n", out: "sh 0\n"},
		{name: "file", cmd: "sh s.sh", out: "0 [s.sh] [] []\n"},
		{name: "file arguments", cmd: "sh s.sh 'a b' -x", out: "2 [s.sh] [a b] [-x]\n"},
		{name: "file input", cmd: "sh s.sh", in: "in\n", out: "0 [s.sh] [] []\nin\n"},
		{name: "missing file", cmd: "sh nope", err: "sh: nope: no such file or directory\n", status: 127},
		{name: "command", cmd: "sh -c 'echo $0 $#'", out: "sh 0\n"},
		{name: "command arguments", cmd: "sh -c 'echo $0 $# [$1]' x 'y z'", out: "x 1 [y z]\n"},
		{name: "command input", cmd: "sh -c cat", in: "in\n", out: "in\n"},
		{name: "empty command", cmd: "sh -c ''", in: "echo no\n"},
		{name: "no command", cmd: "sh -c", err: "sh: -c: option requires an argument\n", status: 2},
		{name: "options", cmd: "sh -ec 'false; echo no'", status: 1},
		{name: "option and file", cmd: "sh -x s.sh a", out: "1 [s.sh] [a] []\n", err: "+ echo 1 [s.sh] [a] []\n+ cat\n"},
		{name: "stdin arguments", cmd: "sh -s a b", in: "echo $# $1 $2\n", out: "2 a b\n"},
		{name: "bad option", cmd: "sh -q", err: "sh: unknown option -q\n", status: 2},
		{name: "status", cmd: "sh -c 'exit 3'", status: 3},
		{name: "syntax error", cmd: "sh -c 'if'", err: "sh: syntax error: unexpected end of file\n", status: 2},
	})
}

// What a nested sh gets from its caller, and what it cannot change there.
func TestShBuiltinState(t *testing.T) {
	runCases(t, []runCase{
		{name: "exported", cmd: "export x=5; sh -c 'echo [$x]'", out: "[5]\n"},
		{name: "not exported", cmd: "x=5; sh -c 'echo [$x]'", out: "[]\n"},
		{name: "exported again", cmd: "export x=5; sh -c \"sh -c 'echo [\\$x]'\"", out: "[5]\n"},
		{name: "unset", cmd: "unset HOME; sh -c 'echo [$HOME]'", out: "[]\n"},
		{name: "for one command", cmd: "x=5 sh -c 'echo [$x]'; echo [$x]; sh -c 'echo [$x]'", out: "[5]\n[]\n[]\n"},
		{name: "for one command, set", cmd: "x=1; x=5 sh -c 'echo [$x]'; sh -c 'echo [$x]'; echo $x", out: "[5]\n[]\n1\n"},
		{name: "env", cmd: "env x=5 sh -c 'echo [$x]'; sh -c 'echo [$x]'", out: "[5]\n[]\n"},
		{name: "env alone", cmd: "env zz=5 | grep '^zz'; env | grep '^zz'", out: "zz=5\n", status: 1},
		{name: "variable stays", cmd: "export x=1; sh -c 'x=2'; echo $x", out: "1\n"},
		{name: "no functions", cmd: "f() { echo f; }; sh -c f",
			err: "sh: f: command not found (external commands are disabled)\n", status: 127},
		{name: "directory", cmd: "mkdir -p d; sh -c 'cd d; basename $PWD'; [ -d d ] && echo here", out: "d\nhere\n"},
	})
}

func TestExitTrap(t *testing.T) {
	runCases(t, []runCase{
		{name: "end", cmd: "trap 'echo bye' EXIT; echo hi", out: "hi\nbye\n"},
		{name: "exit", cmd: "trap 'echo bye $?' EXIT; exit 3", out: "bye 3\n", status: 3},
		{name: "exit in trap", cmd: "trap 'exit 4' EXIT; exit 3", status: 4},
		{name: "sh", cmd: "sh -c 'trap \"echo bye\" EXIT; echo hi'; echo on", out: "hi\nbye\non\n"},
		{name: "sh exit", cmd: "sh -c 'trap \"echo bye\" EXIT; exit 3'", out: "bye\n", status: 3},
		{name: "subshell", cmd: "(trap 'echo bye' EXIT; echo hi); echo on", out: "hi\nbye\non\n"},
		{name: "subshell exit", cmd: "(trap 'echo bye' EXIT; exit 3); echo $?", out: "bye\n3\n"},
		{name: "substitution", cmd: "x=$(trap 'echo bye' EXIT; echo hi); echo [$x]", out: "[hi bye]\n"},
		{name: "not inherited", cmd: "trap 'echo bye' EXIT; (echo in); echo $(echo sub)", out: "in\nsub\nbye\n"},
		{name: "removed", cmd: "trap 'echo bye' EXIT; trap - EXIT", out: ""},
	})
}

// A cd in a command substitution is the substitution's own.
func TestSubstitutionDirectory(t *testing.T) {
	runCases(t, []runCase{
		{name: "cd", cmd: "mkdir -p d; x=$(cd d; basename $(pwd)); echo $x; [ -d d ] && echo here", out: "d\nhere\n"},
		{name: "cd exit", cmd: "mkdir -p d; x=$(cd d; exit 2); echo $?; [ -d d ] && echo here", out: "2\nhere\n"},
	})
}
