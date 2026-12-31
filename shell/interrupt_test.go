package shell

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// interruptRun runs src in a shell in dir, interrupts it after a moment, and
// returns what it wrote and its status.
func interruptRun(t *testing.T, dir, src string) (string, int) {
	t.Helper()
	sh := inDir(t, dir)
	var out lockedBuilder
	done := make(chan int, 1)
	go func() {
		sio := NewIO(nil, &out, &out)
		sh.Run(src, sio)
		sh.RunExitTrap(sio)
		done <- sh.Status()
	}()
	time.Sleep(50 * time.Millisecond)
	if !sh.Interrupt() {
		t.Errorf("%s: over before the interrupt: %q", src, out.String())
	}
	select {
	case status := <-done:
		return out.String(), status
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: still running", src)
		return "", 0
	}
}

// Commands that read a file by name have to stop as well as those that read
// their input.
func TestInterruptFiles(t *testing.T) {
	dir := tempDir(t)
	for _, src := range []string{
		"wc /dev/zero",
		"wc -l </dev/zero",
		"cat /dev/zero >/dev/null",
		"cat /dev/zero | wc -c",
		"tr a b </dev/zero | tail",
		"sh /dev/zero",
		". /dev/zero",
		"fmt /dev/zero",
	} {
		if out, status := interruptRun(t, dir, src); status != 130 || out != "" {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
	}
}

// Nothing runs after the command interrupted, and nothing runs with the
// arguments that an interrupted expansion came to.
func TestInterruptRunsNoMore(t *testing.T) {
	for _, src := range []string{
		"sleep 60 || rm -r keep",
		"sleep 60; rm -r keep",
		"! sleep 60 && rm -r keep",
		"rm -r keep/$(sleep 60)",
		"rm -r keep$(sleep 60; echo /old)",
		"rm -r keep/`sleep 60`",
		"x=$(sleep 60) rm -r keep",
		"rm -r keep >$(sleep 60; echo f)",
		"while ! sleep 60; do :; done; rm -r keep",
		"sh -c 'sleep 60 || rm -r keep'",
		"(sleep 60) || rm -r keep",
		"{ rm -r keep; } <<!\n$(sleep 60)\n!",
	} {
		dir := tempDir(t)
		os.MkdirAll(filepath.Join(dir, "keep", "old"), 0o777)
		if out, status := interruptRun(t, dir, src); status != 130 || out != "" {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "keep", "old")); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}

// An EXIT trap cleans up after an interrupt, wherever it was set.
func TestInterruptTrap(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"trap 'echo $?; rm f' EXIT; sleep 60", "130\n"},
		{"(trap 'echo $?; rm f' EXIT; sleep 60; echo no); echo no", "130\n"},
		{"sh -c \"trap 'echo \\$?; rm f' EXIT; sleep 60; echo no\"; echo no", "130\n"},
	} {
		dir := tempDir(t)
		f := filepath.Join(dir, "f")
		os.WriteFile(f, nil, 0o666)
		out, status := interruptRun(t, dir, tc.src)
		if out != tc.want || status != 130 {
			t.Errorf("%s: status %d, output %q, want %q", tc.src, status, out, tc.want)
		}
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s: the trap did not remove f", tc.src)
		}
	}

	// A second interrupt stops the trap.
	sh := inDir(t, tempDir(t))
	done := make(chan bool)
	go func() {
		sh.Run("(trap 'sleep 60' EXIT; sleep 60)", NewIO(nil, nil, nil))
		close(done)
	}()
	for i := 0; i < 2; i++ {
		time.Sleep(50 * time.Millisecond)
		sh.Interrupt()
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the trap is still running")
	}
}

// A background job started by a nested shell outlives an interrupt too.
func TestInterruptNestedBackground(t *testing.T) {
	dir := tempDir(t)
	interruptRun(t, dir, "sh -c '(sleep 0.3; echo done >f) & sleep 60'")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "f")); err == nil {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the background job did not finish")
		}
	}
}

// Work that neither reads nor writes: matching.
func TestInterruptExpansion(t *testing.T) {
	sh := inDir(t, tempDir(t))
	sh.SetVar("x", strings.Repeat("a", 1<<20))
	done := make(chan bool)
	go func() {
		sh.Run("y=${x##*b}; echo ${#y}", NewIO(nil, nil, nil))
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	sh.Interrupt()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
}

func TestRemoveAll(t *testing.T) {
	top := tempDir(t)
	dir := filepath.Join(top, "in")
	os.MkdirAll(filepath.Join(top, "out", "d"), 0o777)
	os.MkdirAll(filepath.Join(top, "x", "sub"), 0o777)
	os.MkdirAll(dir, 0o777)
	sh := inDir(t, dir)
	for _, tc := range []struct{ src, want string }{
		{"mkdir -p a/b/c a/d; echo x >a/b/f; ln -s ../../out a/l; ln -s nowhere a/b/m; rm -r a; ls", ""},
		{"ls ../out", "d\n"},
		{"mkdir a; echo x >a/f; rm -r a/; ls", ""},
		{"ln -s ../x/sub l; mkdir ../x/y y; rm -r l/../y; ls; ls ../x", "l\ny\nsub\n"},
		{"rm -r l; ls; ls ../x", "y\nsub\n"},
		{"rm -r y/. y/..; ls", "rm: y/.: invalid argument\nrm: y/..: invalid argument\ny\n"},
		{"rm -r nope; rm -rf nope; ls", "rm: nope: no such file or directory\ny\n"},
		{"mkdir z; echo x >z/f; chmod 500 z; rm -r z; chmod 700 z; rm -r z; ls", "rm: z: permission denied\ny\n"},
	} {
		if got := output(sh, tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}

	// Interrupted, it leaves what it has not come to.
	os.MkdirAll(filepath.Join(dir, "a", "b"), 0o777)
	os.WriteFile(filepath.Join(dir, "a", "b", "f"), nil, 0o666)
	defer sh.begin(sh.base)()
	sh.Interrupt()
	if err := sh.removeAll(filepath.Join(dir, "a")); !interrupted(err) {
		t.Errorf("interrupted removal: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "b", "f")); err != nil {
		t.Error(err)
	}
}

// slowMatch is the definition of matching.
func slowMatch(p, s string) bool {
	switch {
	case p == "":
		return s == ""
	case p[0] == '*':
		return slowMatch(p[1:], s) || s != "" && slowMatch(p, s[1:])
	case s == "":
		return false
	case strings.HasPrefix(p, "[ab]"):
		return (s[0] == 'a' || s[0] == 'b') && slowMatch(p[4:], s[1:])
	case p[0] == '\\' && len(p) > 1:
		return p[1] == s[0] && slowMatch(p[2:], s[1:])
	}
	return (p[0] == '?' || p[0] == s[0]) && slowMatch(p[1:], s[1:])
}

func TestMatchPat(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pick := func(from []string, n int) string {
		var b strings.Builder
		for i := r.Intn(n); i > 0; i-- {
			b.WriteString(from[r.Intn(len(from))])
		}
		return b.String()
	}
	matched := 0
	for i := 0; i < 100000; i++ {
		p := pick([]string{"a", "b", "*", "*", "?", "[ab]", "[", `\*`, `\a`, `\`}, 7)
		s := pick([]string{"a", "a", "b", "*", "[", `\`}, 9)
		want := slowMatch(p, s)
		if want {
			matched++
		}
		// "[" followed by a "]" further on is a class slowMatch does not know.
		if strings.Contains(strings.ReplaceAll(p, "[ab]", ""), "[") && strings.Contains(p, "]") {
			continue
		}
		if got := matchPat(p, s); got != want {
			t.Fatalf("%q against %q: %v", p, s, got)
		}
	}
	if matched < 1000 {
		t.Errorf("only %d matched", matched)
	}
	// This one would not end if every * were tried with every length.
	if matchPat(strings.Repeat("*a", 40)+"b", strings.Repeat("a", 200)) {
		t.Error("matched")
	}
}
