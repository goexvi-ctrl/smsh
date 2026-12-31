package shell

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// scriptDir returns a directory with these files in it.
func scriptDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := tempDir(t)
	for name, text := range files {
		f := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScriptOnPath(t *testing.T) {
	dir := scriptDir(t, map[string]string{
		"here.sh":      "#!/bin/sh\necho \"here $0 $# [$1]\"\n",
		"a/both":       "#!/bin/sh\necho a/both\n",
		"a/both.sh":    "#!/bin/sh\necho a/both.sh\n",
		"a/later":      "no script\n",
		"b/later.sh":   "#! /usr/bin/env -S ksh -e\necho b/later.sh\n",
		"b/both":       "#!/bin/sh\necho b/both\n",
		"b/echo":       "#!/bin/sh\nprintf no\n",
		"b/bare":       "#!\necho bare\n",
		"b/text":       "echo no\n",
		"b/python":     "#!/usr/bin/env python3\necho no\n",
		"b/csh":        "#!/bin/csh\necho no\n",
		"b/short":      "#",
		"b/dir.sh/x":   "",
		"b/syntax":     "#!/bin/sh\nif true\n",
		"b/in":         "#!/bin/sh\nread x; echo \"[$x]\"\n",
		"home/bin/h":   "#!/bin/sh\necho h\n",
		"b/loops":      "#!/bin/sh\nbreak; echo on\n",
		"b/opt":        "#!/bin/sh\nwhile getopts ab: o; do echo $o $OPTARG; done; shift $((OPTIND - 1)); echo $*\n",
		"b/err":        "#!/bin/sh\nset -e\nfalse\necho no\n",
		"b/trap":       "#!/bin/sh\ntrap 'echo bye; exit 4' EXIT\necho hi; exit 3\n",
		"b/set":        "#!/bin/sh\nv=1; f() { echo f; }; cd /; export w=2; set -- x y; set -fu; return 5\n",
		"b/out":        "#!/bin/sh\nexec >out.txt\necho hidden\n",
		"b/nested":     "#!/bin/sh\nboth; echo after\n",
		"b/self":       "#!/bin/sh\nself\n",
		"b/unset":      "#!/bin/sh\nset -u\necho $nope\necho no\n",
		"b/say":        "#!/bin/sh\necho \"$V\"\n",
		"b/localizing": "#!/bin/sh\nlocal q=1\n",
	})
	if err := syscall.Mkfifo(filepath.Join(dir, "b", "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	no := " (external commands are disabled)\n"
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"here", "here ./here.sh 0 []\n", 0},
		{"set -- x; here 'p q' r; echo $0 $1", "here ./here.sh 2 [p q]\nsmsh x\n", 0},
		{"here.sh", "here ./here.sh 0 []\n", 0},
		{"./here; a/both; " + dir + "/a/both.sh", "here ./here.sh 0 []\na/both\na/both.sh\n", 0},
		{"both; PATH=b:a; both; PATH=; both", "a/both\nb/both\nsmsh: both: command not found" + no, 127},
		{"PATH=a:; here", "here ./here.sh 0 []\n", 0},
		{"unset PATH; here", "smsh: here: command not found" + no, 127},
		{"unset PATH; ./here", "here ./here.sh 0 []\n", 0},
		{"HOME=" + dir + "/home PATH=a:~/bin h", "h\n", 0},
		{"later", "b/later.sh\n", 0}, // past the file that is no script
		{"echo builtin; both() { echo function; }; both; command both", "builtin\nfunction\na/both\n", 0},
		{"bare", "bare\n", 0},
		{"text", "smsh: text: b/text: not a shell script" + no, 126},
		{"b/text", "smsh: b/text: not a shell script" + no, 126},
		{"python; csh", "smsh: python: b/python: not a shell script" + no + "smsh: csh: b/csh: not a shell script" + no, 126},
		{"short", "smsh: short: b/short: not a shell script" + no, 126},
		{"fifo", "smsh: fifo: command not found" + no, 127},
		{"dir", "smsh: dir: command not found" + no, 127},
		{"''; none; ./none", "smsh: : command not found" + no + "smsh: none: command not found" + no + "smsh: ./none: command not found" + no, 127},
		{"syntax; echo on", "b/syntax: syntax error: unexpected end of file\non\n", 0},
		{"echo one | in; printf 'two\\n' | in | cat", "[one]\n[two]\n", 0},
		{"for i in 1 2; do loops; done", "on\non\n", 0},
		{"opt -a -b x y; opt -a z; echo ${OPTIND-none}", "a\nb x\ny\na\nz\nnone\n", 0},
		{"err; echo $?; false; echo on", "1\non\n", 0},
		{"err || echo failed", "failed\n", 0},
		{"set -e; err; echo no", "", 1},
		{"set -- 1; b/set; echo $? $v $w $PWD $1 [$-]; f", "5 1 2 / 1 []\nf\n", 0},
		{"cd " + dir + "; out; echo shown; cat out.txt", "shown\nhidden\n", 0},
		{"nested; echo $?", "a/both\nafter\n0\n", 0},
		{"V=1 say; echo [$V]; env V=2 say; command say", "1\n[]\n2\n\n", 0},
		{"type here both cd; which here cd; command -v here none", "here is ./here.sh\nboth is a/both\ncd is a shell builtin\n./here.sh\ncd\n./here.sh\n", 1},
		{"type text none", "text: not found\nnone: not found\n", 1},
		{"env none; command none", "env: none: command not found" + no + "command: none: command not found" + no, 127},
		{"sh -c both; (both); x=$(both); echo $x", "a/both\na/both\na/both\n", 0},
	} {
		sh := inDir(t, dir)
		sh.Unset("V")
		sh.Unset("OPTIND")
		sh.Export("PATH", ".:a:b")
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, sh.Status(), tc.want, tc.status)
		}
		if sh.Exited() && !strings.Contains(tc.src, "set -e") {
			t.Errorf("%s: ended the shell", tc.src)
		}
	}

	// An interactive shell has the same after a script that fails or traps.
	sh := inDir(t, dir)
	sh.SetInteractive(true)
	sh.Export("PATH", "b")
	if got := output(sh, "trap 'echo mine' EXIT; trap; echo $?; command b/trap; echo $?; trap"); got !=
		"trap -- 'echo mine' EXIT\n0\nhi\nbye\n4\ntrap -- 'echo mine' EXIT\n" {
		t.Errorf("trap: %q", got)
	}
	if got := output(sh, "b/unset; echo $?; echo $nope; self 2>&1 | tail -n 1"); !strings.Contains(got, "nope") ||
		!strings.Contains(got, "\n1\n\n") || !strings.Contains(got, "nested too deeply") {
		t.Errorf("unset: %q", got)
	}
}

// A shell without PATH looks in ~/bin and the current directory.
func TestDefaultPath(t *testing.T) {
	home := scriptDir(t, map[string]string{"bin/h": "#!/bin/sh\necho h\n"})
	t.Setenv("HOME", home)
	t.Setenv("PATH", "") // to have it restored
	os.Unsetenv("PATH")
	sh := inDir(t, scriptDir(t, map[string]string{"x.sh": "#!/bin/sh\necho x\n"}))
	if got := output(sh, "x; h; echo $PATH; sh -c x"); got != "x\nh\n"+home+"/bin:.\nx\n" {
		t.Errorf("got %q", got)
	}
}

func TestInterruptScript(t *testing.T) {
	dir := scriptDir(t, map[string]string{"s": "#!/bin/sh\ntrap 'echo bye' EXIT\nsleep 60\necho no\n"})
	if out, status := interruptRun(t, dir, "PATH=.; s; echo no"); out != "bye\n" || status != 130 {
		t.Errorf("got %q, status %d", out, status)
	}
	start := time.Now()
	if out, status := interruptRun(t, dir, "PATH=.; s || s"); out != "bye\n" || status != 130 || time.Since(start) > 3*time.Second {
		t.Errorf("got %q, status %d", out, status)
	}
}
