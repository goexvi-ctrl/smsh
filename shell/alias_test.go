package shell

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAlias(t *testing.T) {
	runTable(t, []shTest{
		{"next-line", "alias ll='echo L'\nll a; ll b | cat", "L a\nL b\n", 0},
		{"same-line", "alias ll='echo L'; ll", "smsh: ll: command not found (external commands are disabled)\n", 127},
		{"in-group", "{ alias ll='echo L'\nll; }", "smsh: ll: command not found (external commands are disabled)\n", 127},
		{"itself", "alias echo='echo pre'\necho z; \\echo q; 'echo' r", "pre z\nq\nr\n", 0},
		{"over-function", "alias f='echo alias'\nf() { echo func; }\nf; \\f", "alias\nfunc\n", 0},
		{"in-function", "alias ll='echo L'\nf() { ll; }\nunalias ll\nf", "L\n", 0},
		{"after-assignment", "alias ll='echo L'\nX=1 ll; </dev/null ll", "L\nL\n", 0},
		{"control", "alias ll='echo L'\nif ll; then ll; fi; ! ll; (ll); { ll; }; case ll in ll) ll ;; esac; for x in ll; do echo $x; done", "L\nL\nL\nL\nL\nL\nll\n", 0},
		{"eval", "alias ll='echo L'\nx=$(ll a); echo $x; eval ll b", "L a\nL b\n", 0},
		{"blank", "alias s='command ' t=command ll='echo L'\ns ll\necho ll\nt ll", "L\nll\ncommand: ll: command not found (external commands are disabled)\n", 127},
		{"blank-once", "alias s='echo ' ll=L\ns ll ll; echo ll", "L ll\nll\n", 0},
		{"blank-other-command", "alias s='echo ' b=c\ns; echo b", "\nb\n", 0},
		{"empty", "alias e= \ne\ne; echo x\ne echo y", "x\ny\n", 0},
		{"io-number", "alias one='echo 1'\none>/dev/null\necho done", "done\n", 0},
		{"syntax", "alias loop='for i in 1 2; do' end=done\nloop echo $i; end", "1\n2\n", 0},
		{"bang", "alias not='! '\nnot true; echo $?", "1\n", 0},
		{"two-lines", "alias m='echo 1\necho 2'\nm x", "1\n2 x\n", 0},
		{"list", "alias ll='ls -l' q=\"it's\" e=\nalias; alias ll; alias -p e", "e=''\nll='ls -l'\nq='it'\\''s'\nll='ls -l'\nalias e=''\n", 0},
		{"signs", "alias ..='echo up' '?=echo Q'\n..\n?", "up\nQ\n", 0},
		{"dash", "alias -- -='echo dash'\n-", "dash\n", 0},
		{"bad", "alias a/b=c 'x y=z' =d if=e", "alias: \"a/b\": not a valid name\nalias: \"x y\": not a valid name\nalias: \"\": not a valid name\nalias: \"if\": a word of the shell language cannot be an alias\n", 1},
		{"missing", "alias nope; unalias nope", "alias: nope: not found\nunalias: nope: not found\n", 1},
		{"unalias", "alias a=b c=d\nunalias a; alias; unalias -a; alias", "c=d\n", 0},
		{"unalias-usage", "unalias", "unalias: usage: unalias name ... or unalias -a\n", 2},
		{"describe", "alias ll='ls -l'\ntype ll; command -v ll; which ll", "ll is an alias for 'ls -l'\nalias ll='ls -l'\nalias ll='ls -l'\n", 0},
		{"no-split", "x='a b'; alias p=$x; alias p", "p='a b'\n", 0},
		{"subshell", "(alias ll='echo L'\n)\nalias ll='echo M'\n(alias ll='echo N')\nll", "M\n", 0},
		{"nested-sh", "alias ll='echo L'\nsh -c ll", "sh: ll: command not found (external commands are disabled)\n", 127},
		{"heredoc", "alias c=cat\nc <<E; alias c='echo c'\nc\nE\nc", "c\nc\n", 0},
		{"line-number", "\nalias a='echo x'\n\necho 1\nalias b=a\n\nfi", "smsh: line 7: syntax error: unexpected \"fi\"\n", 2},
		{"error-made", "alias x='fi'\necho 1\nx\necho 2", "smsh: line 3: syntax error: unexpected \"fi\"\n", 2},
		{"open-made", "alias x='if'\nx true", "smsh: syntax error: unexpected end of file\n", 2},
		{"errexit", "set -e; alias x='false'\nx\necho no", "", 1},
		{"nested-loop", "alias a='b;b' b='a;echo b'\na", "smsh: a: command not found (external commands are disabled)\nb\nsmsh: a: command not found (external commands are disabled)\nb\n", 0},
	})
}

// Scripts look the same however they are written: those of others must not
// change with the aliases of the user.
func TestAliasScripts(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/s", []byte("#!/bin/sh\necho hi\nalias echo='echo own'\necho hi\n"), 0o777)
	os.WriteFile(dir+"/inc", []byte("echo hi\nalias new='echo new'\nnew\n"), 0o666)
	sh := New()
	var out strings.Builder
	sh.SetDir(dir)
	sh.Run("PATH=.; alias echo='echo my'\ns; echo b; . ./inc\nnew", NewIO(nil, &out, &out))
	if want := "hi\nown hi\nmy b\nmy hi\nmy new\nmy new\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestAliasStartup(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/.smshrc", []byte("alias e='echo E'\nf() { e \"$@\"; }\nalias open='echo \"'\n"), 0o666)
	sh := New()
	sh.SetVar("HOME", dir)
	sh.RunStartup(NewIO(nil, nil, nil))
	r := sh.LineREPL()
	if out, _, _ := feed(r, "e 1; f 2"); out != "E 1\nE 2\n" {
		t.Errorf("after the startup file: %q", out)
	}
	if out, ran, _ := feed(r, "open"); ran {
		t.Errorf("a quotation mark in an alias is not open: %q", out)
	}
	if out, _, _ := feed(r, `x"`); out != " \nx\n" {
		t.Errorf("a string begun in an alias: %q", out)
	}
	sh.Run("alias go='cd ' gone=x", NewIO(nil, nil, nil))
	os.Mkdir(dir+"/sub", 0o777)
	os.WriteFile(dir+"/sun", nil, 0o666)
	sh.SetDir(dir)
	for line, want := range map[string]string{"go su": "b/", "gon": "e ", "unalias op": "en ", "type gon": "e "} {
		if got := sh.Complete(line).Insert; got != want {
			t.Errorf("completion of %q: %q, want %q", line, got, want)
		}
	}
}

// 2 to the 40th commands.
func TestAliasBomb(t *testing.T) {
	var src strings.Builder
	for i := range 40 {
		fmt.Fprintf(&src, "alias a%d='a%d;a%d'\n", i, i+1, i+1)
	}
	start := time.Now()
	got, status := run(t, src.String()+"a0")
	if status != 2 || got != "smsh: too many aliases\n" {
		t.Errorf("got %.200q, status %d", got, status)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestAliasLikeKsh(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs the ksh of macOS")
	}
	rnd := rand.New(rand.NewSource(4))
	pick := func(from ...string) string { return from[rnd.Intn(len(from))] }
	word := func() string { return pick("a", "b", "c", "d", "echo", "echo x", "x", "'a'", `\b`, `"c"`) }
	text := func() string {
		s := word()
		for rnd.Intn(2) == 0 {
			s += pick(" ", " ", ";", "; ", " | ", " && ", " || ") + word()
		}
		return s + pick("", "", " ")
	}
	var scripts, got []string
	for range 1500 {
		src := "a() { echo fa \"$@\"; }; b() { echo fb \"$@\"; }; c() { echo fc; false; }; d() { echo fd; }; x() { echo fx \"$@\"; }\n"
		for range 1 + rnd.Intn(4) {
			src += pick("alias ", "alias ", "alias ", "unalias ") + pick("a", "b", "c", "d", "echo")
			if strings.HasPrefix(src[strings.LastIndexByte(src, '\n')+1:], "alias") {
				src += "=" + quoteVal(text())
			}
			src += pick("\n", "\n", "; ")
			src += pick(text(), "X=1 "+text(), "! "+text(), "{ X=1 "+text()+"\n}", "("+text()+")", "if "+text()+"; then a; else b; fi") + "\n"
		}
		// ksh runs what comes before a syntax error, and here nothing is.
		var out, errs strings.Builder
		sh := New()
		sh.Run(src+"\\echo \"st $?\"", NewIO(nil, &out, &errs))
		if !strings.Contains(errs.String(), "syntax error") {
			scripts = append(scripts, src)
			got = append(got, out.String())
		}
	}
	// One ksh for each: not in eval or ( ), where ksh does not see a new alias,
	// and "unalias -a" confuses it.
	var wg sync.WaitGroup
	var ran atomic.Int32
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				cmd := exec.Command("/bin/ksh", "-c", scripts[i]+"\\echo \"st $?\"")
				cmd.Env = []string{"LC_ALL=en_US.UTF-8", "PATH=/nowhere"}
				var errs strings.Builder
				cmd.Stderr = &errs
				want, _ := cmd.Output()
				if strings.Contains(errs.String(), "syntax error") {
					continue // such as for a second "!"
				}
				ran.Add(1)
				if got[i] != string(want) {
					t.Errorf("%s\n got %q\n ksh %q", scripts[i], got[i], want)
				}
			}
		})
	}
	for i := range scripts {
		next <- i
	}
	close(next)
	wg.Wait()
	if n := ran.Load(); n < 900 {
		t.Errorf("compared only %d scripts", n)
	}
}

// Whatever aliases stand for, a script with them is parsed in the end, and the
// rest of it can be parsed again after each line.
func FuzzAlias(f *testing.F) {
	f.Add("a x; b\nc", "b ", "c <<E", "if a;b\nE\n")
	f.Add("a a\n(b)|c", "a b ", "'", "$(a) #")
	f.Fuzz(func(t *testing.T, src, a, b, c string) {
		if len(src)+len(a)+len(b)+len(c) > 1000 {
			return
		}
		sh := New()
		sh.aliases = map[string]string{"a": a, "b": b, "c": c}
		list, err := sh.parse(src)
		if err != nil {
			return
		}
		for _, ao := range list.AndOrs {
			if ao.rest >= 0 {
				if ao.rest > len(src) || 0 < ao.rest && ao.rest < len(src) && src[len(src)-ao.rest-1] != '\n' {
					t.Fatalf("%q with a=%q b=%q c=%q: %d left after a line", src, a, b, c, ao.rest)
				}
				sh.parseRest(list, ao)
			}
		}
	})
}
