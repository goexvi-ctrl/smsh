package shell

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// completing returns a shell in a directory with some files.
func completing(t *testing.T) *Shell {
	t.Helper()
	sh := inDir(t, tempDir(t))
	if got := output(sh, `
		mkdir -p 'My Documents/old' src/lib bin .hidden
		touch notes.txt notes.bak src/main.go src/mail.go 'My Documents/a b.txt' "it's" .profile 'x$y' '#1' été
		ln -s src link; ln -s nowhere dead
		printf '#!/bin/sh\n' >bin/greeting; printf '#!/bin/sh\n' >bin/grab.sh; printf '#!/bin/awk\n' >bin/grawk; echo >bin/grey
	`); got != "" {
		t.Fatal(got)
	}
	sh.vars = map[string]string{}
	sh.SetVar("PATH", "bin:/nowhere")
	sh.SetVar("HOME", sh.Dir())
	sh.SetVar("HOST", "ipad")
	sh.SetVar("docs", "My Documents")
	return sh
}

func TestComplete(t *testing.T) {
	sh := completing(t)
	output(sh, "grumble() { :; }")
	for _, tc := range []struct{ line, insert, names string }{
		{"man ma", "n ", "man"},
		{"man nothing", "", ""},
		{"man [", " ", "["},
		{"man typ", "e", "type typeset"},
		{"man colo", "", ""},
		{"man ./notes.t", "xt ", "notes.txt"},

		// Files.
		{"cat no", "tes.", "notes.bak notes.txt"},
		{"cat notes.", "", "notes.bak notes.txt"},
		{"cat notes.t", "xt ", "notes.txt"},
		{"cat notes.txt", " ", "notes.txt"},
		{"cat nothing", "", ""},
		{"cat src/ma", "i", "mail.go main.go"},
		{"cat src/", "", "lib/ mail.go main.go"},
		{"cat sr", "c/", "src/"},
		{"cat src", "/", "src/"},
		{"cat lin", "k/", "link/"},
		{"cat link/main", ".go ", "main.go"},
		{"cat ./src/mai", "", "mail.go main.go"},
		{"cat src/../no", "tes.", "notes.bak notes.txt"},
		{"cat de", "ad ", "dead"},
		{"cat a b no", "tes.", "notes.bak notes.txt"},
		{"cat .", "", ".hidden/ .profile"},
		{"cat .p", "rofile ", ".profile"},
		{"cat ..", "/", "../"},
		{"cat nowhere/x", "", ""},
		{"cat é", "té ", "été"},
		{"cat <no", "tes.", "notes.bak notes.txt"},
		{"cat 2> no", "tes.", "notes.bak notes.txt"},
		{">src/li", "b/", "lib/"},
		{"cat <<<no", "tes.", "notes.bak notes.txt"},
		{"src/li", "b/", "lib/"},

		// Quotes.
		{"cat My", `\ Documents/`, "My Documents/"},
		{`cat My\ D`, "ocuments/", "My Documents/"},
		{`cat My\ Documents/a`, `\ b.txt `, "a b.txt"},
		{`cat "My`, " Documents/", "My Documents/"},
		{`cat "My Documents/a`, ` b.txt" `, "a b.txt"},
		{`cat 'My Documents/a b`, `.txt' `, "a b.txt"},
		{`cat $'My Documents/a`, ` b.txt' `, "a b.txt"},
		{`cat "My Documents"/a`, `\ b.txt `, "a b.txt"},
		{"cat it", `\'s `, "it's"},
		{"cat 'it", `'\''s' `, "it's"},
		{"cat $'it", `\'s' `, "it's"},
		{`cat "it`, `'s" `, "it's"},
		{"cat x", `\$y `, "x$y"},
		{`cat "x`, `\$y" `, "x$y"},
		{`cat \#`, "1 ", "#1"},
		{`cat no\`, "", ""},
		{`cat "no\`, "", ""},
		{`cat $'no\`, "", ""},

		// The home directory and variables.
		{"cat ~", "/", "~/"},
		{"cat ~/no", "tes.", "notes.bak notes.txt"},
		{"cat ~nobod", "", ""},
		{"cat $HOME/no", "tes.", "notes.bak notes.txt"},
		{`cat "$HOME/My`, " Documents/", "My Documents/"},
		{`cat "${HOME}/My`, " Documents/", "My Documents/"},
		{`cat "$docs/a`, ` b.txt" `, "a b.txt"},
		{"echo $HO", "", "HOME HOST"},
		{"echo $HOM", "E/", "HOME"},
		{"echo $HOS", "T", "HOST"},
		{"echo ${HOS", "T}", "HOST"},
		{`echo "a $d`, "ocs/", "docs"},
		{"echo $", "", "HOME HOST PATH docs"},
		{"echo '$HO", "", ""},
		{"$HOS", "T", "HOST"},
		{"cat ${HOME:-x}/no", "", ""},
		{"cat ${x:-no", "", ""},
		{"echo $((HO", "", ""},
		{"export HOS", "T ", "HOST"},
		{"unset HO", "", "HOME HOST"},

		// Commands.
		{"unexp", "and ", "unexpand"},
		{"gr", "", "grab.sh greeting grep grumble"},
		{"gree", "ting ", "greeting"},
		{"  gru", "mble ", "grumble"},
		{"cat a | gree", "ting ", "greeting"},
		{"cat a|gree", "ting ", "greeting"},
		{"true && gree", "ting ", "greeting"},
		{"true; gree", "ting ", "greeting"},
		{"true\ngree", "ting ", "greeting"},
		{"if gree", "ting ", "greeting"},
		{"if true; then gree", "ting ", "greeting"},
		{"! gree", "ting ", "greeting"},
		{"( gree", "ting ", "greeting"},
		{"{ gree", "ting ", "greeting"},
		{"X=1 gree", "ting ", "greeting"},
		{">f gree", "ting ", "greeting"},
		{"case a in a) gree", "ting ", "greeting"},
		{"echo $(gree", "ting ", "greeting"},
		{`echo "$(gree`, "ting ", "greeting"},
		{"echo `gree", "ting ", "greeting"},
		{`echo "$(cat "My`, " Documents/", "My Documents/"},
		{"echo $(true) no", "tes.", "notes.bak notes.txt"},
		{"echo $(true)no", "", ""},
		{"type gree", "ting ", "greeting"},
		{"find . | xargs -0 gree", "ting ", "greeting"},
		{"xargs cat no", "tes.", "notes.bak notes.txt"},
		{"echo gree", "", ""},

		// Commands that want one kind of thing.
		{"cd ", "", "My Documents/ bin/ link/ src/"},
		{"cd no", "", ""},
		{"cd s", "rc/", "src/"},

		// Assignments.
		{"x=no", "tes.", "notes.bak notes.txt"},
		{"PATH=bin:sr", "c/", "src/"},
		{"x=~", "/", "~/"},
		{"echo x=no", "", ""},

		// Nothing to complete.
		{"# no", "", ""},
		{"cat # no", "", ""},
		{"cat#no", "", ""},
		{"cat <<E\nno", "", ""},
		{"cat <<no", "", ""},
		{"cat <<E\nno\nE\ncat no", "tes.", "notes.bak notes.txt"},
	} {
		got := sh.Complete(tc.line)
		if names := strings.Join(got.Names, " "); got.Insert != tc.insert || names != tc.names {
			t.Errorf("%q\n got %q %q\nwant %q %q", tc.line, got.Insert, names, tc.insert, tc.names)
		}
	}
}

func TestCompleteNothing(t *testing.T) {
	sh := completing(t)
	got := sh.Complete("")
	if got.Insert != "" || !slices.Contains(got.Names, "greeting") || !slices.Contains(got.Names, "cat") {
		t.Errorf("%q", got)
	}
	if got := sh.Complete("cat "); got.Insert != "" || slices.Contains(got.Names, ".profile") || !slices.Contains(got.Names, "notes.txt") {
		t.Errorf("%q", got)
	}
}

// The lines typed before count.
func TestLineREPLComplete(t *testing.T) {
	r := completing(t).LineREPL()
	feed(r, "for i in a; do")
	if got := r.Complete("gree"); got.Insert != "ting " {
		t.Errorf("in a loop: %q", got)
	}
	r.Reset()
	feed(r, "cat <<E")
	if got := r.Complete("no"); got.Names != nil {
		t.Errorf("in a here document: %q", got)
	}
	r.Reset()
	if got := r.Complete("cat no"); got.Insert != "tes." {
		t.Errorf("%q", got)
	}
	if r.Continued() {
		t.Error("Complete has started a command")
	}
}

// Apps for iOS write an é in a file name as an e and an accent.
func TestCompleteAccents(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only the file systems of Apple take both for the same")
	}
	sh := inDir(t, tempDir(t))
	output(sh, `echo found >$'e\u0301t e\u0301.txt'`)
	if got := output(sh, "ls"); got != "e\u0301t e\u0301.txt\n" {
		t.Fatalf("ls: %q", got)
	}
	line := "cat \u00e9"
	got := sh.Complete(line)
	if got.Insert != "t\\ \u00e9.txt " {
		t.Errorf("%q", got)
	}
	if got := output(sh, line+got.Insert); got != "found\n" {
		t.Errorf("cat: %q", got)
	}
}

// Whatever is in a name, the completed line has to stand for that file.
func TestCompleteOddNames(t *testing.T) {
	sh := inDir(t, tempDir(t))
	rnd := rand.New(rand.NewSource(1))
	parts := []string{"a", "b", " ", "'", `"`, `\`, "$", "`", "*", "?", "[", "]", "{", "}", "(", ")", ";", "&", "|",
		"<", ">", "#", "~", "=", ":", "!", "%", "-", "é", "日", "\n", "\t", "\x01", "\x7f", "$x", "0"}
	var names []string
	for len(names) < 300 {
		name := ""
		for range 1 + rnd.Intn(5) {
			name += parts[rnd.Intn(len(parts))]
		}
		if name[0] == '-' || slices.Contains(names, name) {
			continue
		}
		if err := os.WriteFile(filepath.Join(sh.Dir(), name), nil, 0o666); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	for _, name := range names {
		chars := []rune(name)
		for n := range len(chars) + 1 {
			prefix := string(chars[:n])
			for _, quote := range []string{"", `"`, "'", "$'"} {
				typed := quote
				if quote == "" {
					typed += quoteTyped(prefix, 0)
				} else {
					typed += quoteTyped(prefix, quote[0])
				}
				got := sh.Complete("printf %s " + typed)
				if prefix != "" && !slices.Contains(got.Names, name) {
					t.Fatalf("%q: %q is not in %q", typed, name, got.Names)
				}
				if len(got.Names) == 0 {
					continue
				}
				line := typed + got.Insert
				if len(got.Names) > 1 {
					// Close the quote: what is there now has to be the start of all.
					line += strings.TrimPrefix(quote, "$")
				}
				out := output(sh, "printf %s "+line)
				ok := len(got.Names) == 1 && out == name
				if len(got.Names) > 1 {
					ok = true
					for _, other := range got.Names {
						ok = ok && strings.HasPrefix(other, out)
					}
				}
				if !ok {
					t.Fatalf("%q and %q: got %q for %q", typed, got.Insert, out, got.Names)
				}
			}
		}
	}
}

// Nothing may be run, or changed, to complete a word.
func TestCompleteRunsNothing(t *testing.T) {
	sh := completing(t)
	before := len(sh.vars)
	for _, line := range []string{
		"cat $(touch ran)/n", "cat `touch ran`/n", "cat $(touch ran", "cat ${x:=ran}/n", "cat ${x:=ran", "cat $((x=1))/n", "cat ${docs:$((x=1))}/n",
		"touch ran; cat no", "cat >ran no", "x=1 cat no",
	} {
		sh.Complete(line)
	}
	if _, err := os.Stat(sh.Path("ran")); err == nil {
		t.Error("a command was run")
	}
	if len(sh.vars) != before {
		t.Errorf("the variables are %q", sh.vars)
	}
}

func TestCompleteManyFiles(t *testing.T) {
	sh := inDir(t, tempDir(t))
	for i := range 5000 {
		if err := os.WriteFile(filepath.Join(sh.Dir(), "file"+strings.Repeat("x", i%50)+string(rune('a'+i%26))+strings.Repeat("y", i/50)), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	if got := sh.Complete("cat f"); got.Insert != "ile" {
		t.Errorf("%q", got.Insert)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("it took %v", took)
	}
	start = time.Now()
	sh.Complete(strings.Repeat("echo $(", 20000))
	sh.Complete(strings.Repeat(`"$(`, 20000))
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a deep line took %v", took)
	}
}

func FuzzComplete(f *testing.F) {
	for _, s := range []string{"cat no", `cat "My D`, "echo ${HO", "$'\\x", "a=~/b:", "x=$(cat 'a", "cat <<E\nx\nE\n", "if ! {", "`\\`", "~a/", "cat .."} {
		f.Add(s)
	}
	sh := New()
	f.Fuzz(func(t *testing.T, line string) {
		got := sh.Complete(line)
		if got.Insert != "" && len(got.Names) == 0 {
			t.Errorf("%q: %q without a name", line, got.Insert)
		}
	})
}
