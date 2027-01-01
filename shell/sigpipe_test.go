package shell

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// timedRun runs src in a shell in dir and returns what it wrote and its
// status. It fails if src does not end, or leaves something running.
func timedRun(t *testing.T, dir, src string) (string, int) {
	t.Helper()
	before := runtime.NumGoroutine()
	sh := inDir(t, dir)
	sh.SetVar("PATH", ".")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sh.SetContext(ctx)
	var out lockedBuilder
	done := make(chan int, 1)
	go func() { done <- sh.Run(src, NewIO(nil, &out, &out)) }()
	var status int
	select {
	case status = <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: still running", src)
	}
	for end := time.Now().Add(10 * time.Second); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: %d goroutines, %d before", src, runtime.NumGoroutine(), before)
		}
	}
	return out.String(), status
}

// A stage of a pipeline ends when it writes to a pipe that nobody reads any
// more. Nothing else does.
func TestClosedPipe(t *testing.T) {
	const loop = "while :; do echo y; done"
	for _, tc := range []struct{ name, src, want string }{
		{"loop", loop + " | head -n 1; echo $?", "y\n0\n"},
		{"until", "until false; do printf 'y\\n'; done | head -n 2", "y\ny\n"},
		{"chain", loop + " | cat | tr y z | head -n 1; echo $?", "z\n0\n"},
		{"tee", loop + " | tee f | head -n 1; [ -s f ] && echo f", "y\nf\n"},
		{"function", "f() { " + loop + "; echo no >&2; }; f | head -n 1", "y\n"},
		{"subshell", "( (" + loop + "); echo no >&2) | head -n 1", "y\n"},
		{"sh", "sh -c '" + loop + "; echo no >&2' | head -n 1", "y\n"},
		{"sh reading", "echo '" + loop + "' | sh | head -n 1", "y\n"},
		{"script", "script | head -n 1", "y\n"},
		{"command", "command script | head -n 1", "y\n"},
		{"eval", "eval '" + loop + "' | head -n 1", "y\n"},
		{"source", ". ./script | head -n 1", "y\n"},
		{"substitution in a stage", "while x=$(echo y); do echo $x; done | head -n 1", "y\n"},
		{"pipeline in a substitution", "x=$(" + loop + " | head -n 1); echo $x $?", "y 0\n"},
		{"pipeline in a stage", "while :; do echo y | cat; done | head -n 1", "y\n"},
		{"stage waiting for its own pipe", "{ sleep 60 | " + loop + "; } | head -n 1", "y\n"},
		{"stage with a reader of its own", "while :; do echo x; done | while read x; do echo $x; done | head -n 1", "x\n"},
		{"errors to the pipe", "while :; do echo y >&2; done 2>&1 | head -n 1", "y\n"},
		{"exec", "{ exec 2>&1 >/dev/null; while :; do echo no; echo y >&2; done; } | head -n 1", "y\n"},
		{"errors past an inner pipe", "{ while :; do echo y >&2; done | cat; } 2>&1 | head -n 1", "y\n"},
		{"errors of a stage in a loop", "while :; do echo y >&2 | cat; done 2>&1 | head -n 1", "y\n"},

		{"what follows", loop + " | head -n 1; echo z | cat; (echo a); x=$(echo b); echo $x", "y\nz\na\nb\n"},
		{"status", loop + " | (exit 3); echo $?", "3\n"},
		{"negated", "! " + loop + " | true; echo $?", "1\n"},
		{"condition", "if " + loop + " | false; then echo a; else echo b; fi", "b\n"},
		{"errexit", "set -e; " + loop + " | true; echo on", "on\n"},
		{"errexit in the stage", "{ set -e; " + loop + "; } | true; echo on", "on\n"},
		{"exit in the last stage", "(" + loop + " | exit 4; echo no); echo $?", "4\n"},
		{"in a stage", "{ " + loop + " | head -n 1; echo z; } | cat", "y\nz\n"},
		{"last stage", "echo x | { cat; " + loop + " | head -n 1; echo z; }", "x\ny\nz\n"},

		{"writing elsewhere", "{ echo a >f; echo b >>f; echo x | cat >>f; } | true; cat f", "a\nb\nx\n"},
		{"until it writes", "{ echo a >f; echo b; echo c >>f; } | true; cat f", "a\n"},
		{"exec elsewhere", "{ exec >f; echo a; echo b; } | true; cat f", "a\nb\n"},
		{"writing nothing", "{ echo -n; printf ''; cat </dev/null; echo a >f; } | true; cat f", "a\n"},
		{"discarded", "{ echo a >&-; echo b >f; } | true; cat f", "b\n"},

		{"job", "{ " + loop + " & } | true; echo z", "z\n"},
		{"job and wait", "{ " + loop + " & wait; echo a >f; } | head -n 1; cat f", "y\na\n"},
		{"job writing elsewhere", "{ { sleep 0.05; echo a >f; } & } | true; wait; cat f", "a\n"},
		{"job that outlives its stage", "{ (sleep 0.05; echo a) & } | cat; echo z", "a\nz\n"},
		{"job in a trap", "(trap '" + loop + " &' EXIT; echo x) | true; echo z", "z\n"},

		{"trap", "(trap 'echo a >f; echo b; echo c >>f' EXIT; " + loop + ") | head -n 1; cat f", "y\na\n"},
		{"trap of sh", "sh -c 'trap \"echo a >f\" EXIT; " + loop + "' | head -n 1; cat f", "y\na\n"},
		{"trap of a script", "trapped | head -n 1; cat f", "y\na\n"},
		{"trap that loops", "(trap '" + loop + "' EXIT; " + loop + ") | head -n 1", "y\n"},
		{"trap in a loop", "while :; do (trap 'echo y' EXIT); done | head -n 1", "y\n"},
		{"trap in a trap", "(trap \"(trap '" + loop + "' EXIT; " + loop + ")\" EXIT; echo x) | true", ""},
		{"trap that reads and writes", "(trap 'echo a | cat; echo z >f' EXIT; :) | cat; cat f", "a\nz\n"},

		{"no message from fmt", "while :; do echo y; done | fmt | true; echo z", "z\n"},
		{"no message from cfmt", "echo '// y' | cfmt | true; echo z", "z\n"},
		{"no message from a stage before", "{ cfmt </dev/zero | " + loop + "; } | head -n 1", "y\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := tempDir(t)
			for name, text := range map[string]string{
				"script":  "#!/bin/sh\n" + loop + "\necho no >&2\n",
				"trapped": "#!/bin/sh\ntrap 'echo a >f' EXIT\n" + loop + "\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o777); err != nil {
					t.Fatal(err)
				}
			}
			if got, _ := timedRun(t, dir, tc.src); got != tc.want {
				t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
			}
		})
	}
}

// The first stage of a pipeline inside a stage leaves the pipe it reads open
// for the commands after it.
func TestInnerPipelineInput(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"seq 3 | while read x; do echo $x | cat; done", "1\n2\n3\n"},
		{"seq 3 | { head -n 1 | cat; echo z; head -n 1; }", "1\nz\n2\n"},
		{"seq 3 | { head -n 1 | cat; echo z; head -n 1; } | cat", "1\nz\n2\n"},
	} {
		if got, status := timedRun(t, tempDir(t), tc.src); got != tc.want || status != 0 {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, status, got, tc.want)
		}
	}
}

// An interrupt stops a stage that is ending, and everything else.
func TestInterruptClosedPipe(t *testing.T) {
	const loop = "while :; do echo y; done"
	src := "(trap 'sleep 60' EXIT; " + loop + ") | head -n 1; echo no"
	if out, status := interruptRun(t, tempDir(t), src); status != 130 || out != "y\n" {
		t.Errorf("%s: status %d, output %q", src, status, out)
	}

	// At any moment of it.
	for i := 0; i < 50; i++ {
		sh := inDir(t, tempDir(t))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		sh.SetContext(ctx)
		done := make(chan int, 1)
		go func() {
			done <- sh.Run("while :; do "+loop+" | cat | head -n 1; done", NewIO(nil, nil, nil))
		}()
		time.Sleep(time.Duration(i) * 50 * time.Microsecond)
		if i%2 == 0 {
			cancel()
		} else {
			for !sh.Interrupt() {
				time.Sleep(time.Millisecond)
			}
		}
		select {
		case status := <-done:
			if status != 130 {
				t.Errorf("status %d", status)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("still running")
		}
	}
}

type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// A writer of the host is not a pipe of the shell, whatever it returns.
func TestHostClosedPipe(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	for _, out := range []io.Writer{closedWriter{}, w} {
		for _, src := range []string{
			"echo a; echo b; echo done >f",
			"echo a | cat; echo done >f",
			"echo a | { cat; echo b; echo done >f; }",
			"(trap 'echo a; echo done >f' EXIT; echo b; :)",
		} {
			dir := tempDir(t)
			sh := inDir(t, dir)
			done := make(chan int, 1)
			go func() { done <- sh.Run(src, NewIO(nil, out, out)) }()
			select {
			case status := <-done:
				if status != 0 {
					t.Errorf("%s: status %d", src, status)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: still running", src)
			}
			if data, err := os.ReadFile(filepath.Join(dir, "f")); string(data) != "done\n" {
				t.Errorf("%s: f is %q, %v", src, data, err)
			}
		}
	}
}
