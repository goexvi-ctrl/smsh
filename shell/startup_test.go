package shell

import (
	"strings"
	"testing"
	"time"
)

func TestStartup(t *testing.T) {
	for _, tc := range []struct{ name, rc, src, want string }{
		{"sets", "PATH=$HOME/tools; f() { echo f $v; }; v=1; set -u; false\n", "echo $?; f; t; echo [$-]", "0\nf 1\nt\n[u]\n"},
		{"exit", "v=1; exit 3; v=2\n", "echo $? $v", "0 1\n"},
		{"return", "v=1; return 3; v=2\n", "echo $? $v", "0 1\n"},
		{"syntax", "if true\n", "echo on", "smsh: HOME/.smshrc: syntax error: unexpected end of file\non\n"},
		{"error", "nope; v=1\n", "echo $v", "smsh: nope: command not found (external commands are disabled)\n1\n"},
		{"endless", "f() { f; }; f\n", "echo on", "smsh: f: nested too deeply\non\n"},
		{"none", "", "echo on", "on\n"},
	} {
		files := map[string]string{"tools/t": "#!/bin/sh\necho t\n"}
		if tc.rc != "" {
			files[".smshrc"] = tc.rc
		}
		dir := scriptDir(t, files)
		sh := New()
		sh.SetVar("HOME", dir)
		sh.Unset("v")
		var out lockedBuilder
		sio := NewIO(nil, &out, &out)
		if !sh.RunStartup(sio) || sh.Exited() {
			t.Errorf("%s: interrupted or ended", tc.name)
		}
		sh.Run(tc.src, sio)
		if want := strings.ReplaceAll(tc.want, "HOME", dir); out.String() != want {
			t.Errorf("%s: got %q, want %q", tc.name, out.String(), want)
		}
	}
}

func TestInterruptStartup(t *testing.T) {
	sh := New()
	sh.SetVar("HOME", scriptDir(t, map[string]string{".smshrc": "while :; do :; done\n"}))
	done := make(chan bool)
	go func() { done <- sh.RunStartup(NewIO(nil, nil, nil)) }()
	time.Sleep(50 * time.Millisecond)
	sh.Interrupt()
	select {
	case ok := <-done:
		if ok || sh.Status() != 130 {
			t.Errorf("%v, status %d", ok, sh.Status())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	if got := output(sh, "echo ok"); got != "ok\n" {
		t.Errorf("then %q", got)
	}
}
