package shell

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// inDir returns a shell with a directory of its own.
func inDir(t *testing.T, dir string) *Shell {
	t.Helper()
	sh := New()
	if err := sh.SetDir(dir); err != nil {
		t.Fatal(err)
	}
	return sh
}

// The stages of a pipeline write errors at the same time.
type lockedBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuilder) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuilder) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func output(sh *Shell, src string) string {
	var b lockedBuilder
	sh.Run(src, NewIO(nil, &b, &b))
	return b.String()
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestOwnDirectories(t *testing.T) {
	was, _ := os.Getwd()
	a, b := tempDir(t), tempDir(t)
	sa, sb := inDir(t, a), inDir(t, b)
	output(sa, "echo in-a >f; mkdir d; echo deep >d/g")
	output(sb, "echo in-b >f")
	for _, tc := range []struct {
		sh        *Shell
		src, want string
	}{
		{sa, "pwd; echo $PWD; cat f; cat <f", a + "\n" + a + "\nin-a\nin-a\n"},
		{sb, "pwd; cat f", b + "\nin-b\n"},
		{sa, "cd d; pwd; cat g; cat ../f; echo $OLDPWD; cd -", a + "/d\ndeep\nin-a\n" + a + "\n" + a + "\n"},
		{sa, "(cd d; pwd); pwd", a + "/d\n" + a + "\n"},
		{sa, "x=$(cd d; pwd); echo $x; pwd", a + "/d\n" + a + "\n"},
		{sa, "echo *; echo d/*; [ -f f ] && [ -d d ] && [ ! -e g ] && echo ok", "d f\nd/g\nok\n"},
		{sa, "cp f h; mv h d/h; ls d; grep in d/h f; rm -r d; ls", "g\nh\nd/h:in-a\nf:in-a\nf\n"},
		{sa, "echo 'cat f' >s; sh s; . ./s; sh -c pwd; fmt f; echo x | tee t; wc -l <t", "in-a\nin-a\n" + a + "\nin-a\nx\n       1\n"},
		{sa, "touch u; chmod 600 u; ln -s u l; ls l; rmdir u", "l\nrmdir: u: not a directory\n"},
		{sa, "cat nope; cat <nope; cd nope; cd ''; cd f", "cat: nope: no such file or directory\nsmsh: open nope: no such file or directory\ncd: nope: no such file or directory\ncd: : no such file or directory\ncd: f: not a directory\n"},
	} {
		if got := output(tc.sh, tc.src); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(tc.want, " ", "") {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
	if now, _ := os.Getwd(); now != was {
		t.Errorf("the directory of the process went from %s to %s", was, now)
	}
}

// Without SetDir the shell is in the directory of the process, wherever its
// host moves that.
func TestProcessDirectory(t *testing.T) {
	was, _ := os.Getwd()
	defer os.Chdir(was)
	sh := New()
	dir := tempDir(t)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	output(sh, "mkdir d; (cd d; echo x >f); cd d")
	if got := output(sh, "pwd; cat f"); got != dir+"/d\nx\n" {
		t.Errorf("got %q", got)
	}
	if now, _ := os.Getwd(); now != dir+"/d" {
		t.Errorf("cd left the process in %s", now)
	}
}

func TestNestedShellEnvironment(t *testing.T) {
	sh := inDir(t, tempDir(t))
	sh.Export("HOME", "/somewhere")
	if got := output(sh, "a=1; export b=2; sh -c 'echo $HOME $a-$b'"); got != "/somewhere -2\n" {
		t.Errorf("got %q", got)
	}
}

// blocked is a terminal nobody types at, until it is closed.
func blocked(t *testing.T) io.Reader {
	r, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	return r
}

func TestInterrupt(t *testing.T) {
	dir := tempDir(t)
	for _, src := range []string{
		"sleep 60",
		"while :; do :; done",
		"while true; do sleep 0; done; echo after",
		"for i in 1 2 3; do sleep 60; done",
		"seq 1 100000000000 >/dev/null",
		"seq 1 100000000000 | wc -l",
		"seq 1 100000000000 | while read x; do :; done",
		"x=$(sleep 60); echo after",
		"(sleep 60); echo after",
		"{ sleep 60; echo after; } | cat",
		"f() { sleep 60; }; f; echo after",
		"eval 'sleep 60'; echo after",
		"sh -c 'sleep 60; echo after'; echo after",
		"sleep 60 & wait; echo after",
		"until false; do cat /dev/null; done",
		"if sleep 60; then echo after; else echo after; fi",
		"sleep 60 || echo after",
		"! sleep 60; echo after",
	} {
		sh := inDir(t, dir)
		sh.SetInteractive(true)
		ctx, cancel := context.WithCancel(context.Background())
		sh.SetContext(ctx)
		var out lockedBuilder
		done := make(chan int, 1)
		go func() { done <- sh.Run(src, NewIO(nil, &out, nil)) }()
		time.Sleep(30 * time.Millisecond)
		sh.Interrupt()
		select {
		case status := <-done:
			if status != 130 || sh.Status() != 130 || sh.Exited() {
				t.Errorf("%s: status %d, exited %v", src, status, sh.Exited())
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: still running", src)
		}
		if strings.Contains(out.String(), "after") {
			t.Errorf("%s: went on: %q", src, out.String())
		}
		if got := output(sh, "echo ok"); got != "ok\n" {
			t.Errorf("%s: then %q", src, got)
		}
		cancel()
	}
}

func TestInterruptNothing(t *testing.T) {
	sh := New()
	sh.Interrupt()
	if got := output(sh, "echo ok"); got != "ok\n" {
		t.Errorf("got %q", got)
	}
}

// The context ends the background jobs too, which ^C leaves alone.
func TestContext(t *testing.T) {
	sh := New()
	ctx, cancel := context.WithCancel(context.Background())
	sh.SetContext(ctx)
	go func() {
		time.Sleep(30 * time.Millisecond)
		sh.Interrupt()
	}()
	sh.Run("sleep 60 & sleep 60", NewIO(nil, nil, nil))
	over := make(chan struct{})
	go func() {
		sh.bgWG.Wait()
		close(over)
	}()
	select {
	case <-over:
		t.Fatal("^C ended the background job")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Fatal("the background job outlived the context")
	}
	if got := output(sh, "echo ok"); got != "" {
		t.Errorf("ran %q after the context was done", got)
	}
}

func TestNesting(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "s"), []byte(". ./s\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "n"), []byte("sh n\n"), 0o600)
	for _, src := range []string{"f() { f; }; f", "f() { x=$(f); }; f", "f() { f | cat; }; f", ". ./s", "sh n"} {
		sh := inDir(t, dir)
		if got := output(sh, src); !strings.Contains(got, "nested too deeply") {
			t.Errorf("%s: %q", src, got)
		}
		if got := output(sh, "echo ok"); got != "ok\n" {
			t.Errorf("%s: then %q", src, got)
		}
	}
}

func TestPanicInPipeline(t *testing.T) {
	RegisterBuiltin("test-panic", "", func(*Shell, *IO, []string) int { panic("boom") })
	defer delete(builtinTab, "test-panic")
	for _, src := range []string{"test-panic | cat", "echo | test-panic", "test-panic & wait"} {
		sh := New()
		if got := output(sh, src+"; echo ok"); !strings.Contains(got, "panic: boom") || !strings.HasSuffix(got, "ok\n") {
			t.Errorf("%s: %q", src, got)
		}
	}
}

// A host's builtin sees the streams it gave the shell.
func TestHostStreams(t *testing.T) {
	var out strings.Builder
	in := blocked(t)
	var same, value bool
	type key struct{}
	RegisterBuiltin("test-streams", "", func(s *Shell, sio *IO, _ []string) int {
		same = sio.In() == in && sio.Out() == io.Writer(&out)
		value = s.Context().Value(key{}) == "host"
		return 0
	})
	defer delete(builtinTab, "test-streams")
	sh := New()
	sh.SetContext(context.WithValue(context.Background(), key{}, "host"))
	for _, src := range []string{"test-streams", "eval test-streams", "f() { command test-streams; }; f", "(test-streams)"} {
		same, value = false, false
		sh.Run(src, NewIO(in, &out, nil))
		if !same || !value {
			t.Errorf("%s: its own streams %v, the host's context %v", src, same, value)
		}
	}
	// The streams that exec leaves behind outlast the command that ran it.
	if got := output(sh, "exec 2>&1; eval 'exec 2>&1'; echo ok >&2"); got != "ok\n" {
		t.Errorf("exec: %q", got)
	}
	if got := output(sh, "eval 'exec >/dev/null'; echo no"); got != "" {
		t.Errorf("exec in eval: %q", got)
	}
}

func TestLineREPLReset(t *testing.T) {
	r := New().LineREPL()
	r.Feed("if true", NewIO(nil, nil, nil))
	if !r.Continued() {
		t.Fatal("not continued")
	}
	r.Reset()
	if r.Continued() {
		t.Fatal("still continued")
	}
}
