package shell

import (
	"math/rand"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSetNames(t *testing.T) {
	runTable(t, []shTest{
		{"names", "set -o noglob; echo * $-; set +o noglob; echo $-.", "* f\n.\n", 0},
		{"with letters", "set -euo pipefail; echo $-; false | true; echo no", "eu\n", 1},
		{"with parameters", "set -o errexit a b; echo $# $-", "2 e\n", 0},
		{"unknown", "set -o vi; echo $?", "set: unknown option name \"vi\"\n1\n", 0},
		{"list", "set -eo pipefail; set -o", "errexit    on\nnoglob     off\nnounset    off\npipefail   on\nxtrace     off\n", 0},
		{"as commands", "set -u; set +o",
			"set +o errexit\nset +o noglob\nset -o nounset\nset +o pipefail\nset +o xtrace\n", 0},
		{"restore", `was=$(set +o); set -fo pipefail; eval "$was"; echo $-.; false | true`, ".\n", 0},
		{"sh -o", "sh -euo pipefail -c 'echo $-; false | true; echo no'", "eu\n", 1},
		{"sh -o unknown", "sh -o vi -c :", "sh: unknown option name \"vi\"\n", 2},
		{"sh -o alone", "sh -o", "sh: -o: option requires an argument\n", 2},
	})
}

func TestPipefail(t *testing.T) {
	runTable(t, []shTest{
		{"off", "false | true; echo $?", "0\n", 0},
		{"first", "set -o pipefail; false | true; echo $?", "1\n", 0},
		{"last failure", "set -o pipefail; (exit 3) | (exit 4) | true; echo $?", "4\n", 0},
		{"last command", "set -o pipefail; (exit 3) | (exit 5); echo $?", "5\n", 0},
		{"none", "set -o pipefail; true | true; echo $?", "0\n", 0},
		{"negated", "set -o pipefail; ! false | true; echo $?", "0\n", 0},
		{"exit in a stage", "set -o pipefail; { exit 7; } | cat; echo $?", "7\n", 0},
		{"reader gone", "set -o pipefail; while :; do echo y; done | head -n 1; echo $?", "y\n0\n", 0},
		{"reader gone at once", "set -eo pipefail; printf '%s\\n' a b c | grep -q a; echo ok", "ok\n", 0},
		{"in a subshell", "set -o pipefail; (false | true); echo $?", "1\n", 0},
		{"substitution", "set -eo pipefail; x=$(false | cat); echo no", "", 1},
	})
}

// What the real shells agree on. TestErrexitLikeKsh compares more.
func TestErrexitLists(t *testing.T) {
	runTable(t, []shTest{
		{"left of and", "set -e; false && true; echo ok", "ok\n", 0},
		{"right of and", "set -e; true && false; echo no", "", 1},
		{"left of and, or", "set -e; false && true || false; echo no", "", 1},
		{"in a loop", "set -e; for i in 1 2; do [ $i = 3 ] && echo no; done; echo ok", "ok\n", 0},
		{"in a group", "set -e; { false && true; }; echo ok", "ok\n", 0},
		{"in a subshell", "set -e; (false && true); echo no", "", 1},
		{"in a function", "set -e; f() { false && true; }; f; echo no", "", 1},
		{"loop", "set -e; for i in 1; do false; done; echo no", "", 1},
		{"subshell in a condition", "set -e; (false; echo in) || true; echo ok", "in\nok\n", 0},
		{"pipe in a condition", "set -e; if { false; echo in; } | cat; then echo ok; fi", "in\nok\n", 0},
		{"substitution in a condition", "set -e; x=$(false; echo in) || true; echo $x", "in\n", 0},
		{"negated", "set -e; ! { false; echo in; }; echo ok", "in\nok\n", 0},
		{"a script in a condition", "set -e; sh -ec 'false; echo no' || echo ok", "ok\n", 0},
	})
}

func TestNounset(t *testing.T) {
	const unset = "smsh: x: parameter not set\n"
	runTable(t, []shTest{
		{"remove", "set -u; echo ${x%a}", unset, 1},
		{"replace", "set -u; echo ${x/a/b}", unset, 1},
		{"substring", "set -u; echo ${x:1}", unset, 1},
		{"length", "set -u; echo ${#x}", unset, 1},
		{"parameter", "set -u; set -- a; echo $1; echo $2", "a\nsmsh: 2: parameter not set\n", 1},
		{"parameter length", "set -u; echo ${#1}", "smsh: 1: parameter not set\n", 1},
		{"with a word", "set -u; echo ${x-a}${x:-b}${x+c}${x:+d}${x:=e}$x", "abee\n", 0},
		{"all parameters", `set -u; echo "$@" $* ${@:1} ${@/a/b} $#`, "0\n", 0},
		{"off", "echo [$1][${x/a/b}][${x:1}][${#x}]", "[][][][0]\n", 0},
	})
}

func TestHereString(t *testing.T) {
	runTable(t, []shTest{
		{"word", "cat <<<word", "word\n", 0},
		{"not split", `x='*  y'; cat <<< $x`, "*  y\n", 0},
		{"quoted", `cat <<<"a  $((1+1))"'$x'`, "a  2$x\n", 0},
		{"empty", "cat <<<''", "\n", 0},
		{"read", `read -r a b <<<"1 2 3"; echo "$b/$a"`, "2 3/1\n", 0},
		{"loop", "while read -r l; do echo \"<$l>\"; done <<<$'1\\n2'", "<1>\n<2>\n", 0},
		{"last counts", "cat <<<a <<<b", "b\n", 0},
		{"with a here document", "cat <<E; cat <<<b\na\nE", "a\nb\n", 0},
		{"fd", "cat 3<<<a", "smsh: input redirection for fd 3 not supported\n", 1},
		{"fd of a here document", "cat 3<<E\na\nE", "smsh: input redirection for fd 3 not supported\n", 1},
		{"no word", "cat <<<", "smsh: syntax error: unexpected end of file\n", 2},
	})
}

func TestAnsiQuotes(t *testing.T) {
	runTable(t, []shTest{
		{"escapes", `printf %s $'a\tb\n\\\'\"\?'`, "a\tb\n\\'\"?", 0},
		{"numbers", `printf %s $'\x41\101\x9\u00e9\U1F600\u41z'`, "AA\té😀Az", 0},
		{"bytes make a character", `printf %s $'\303\251\xc3\xa9'`, "éé", 0},
		{"control", `printf %s $'\e\E\a\b\f\v\r\cA\c?'`, "\x1b\x1b\a\b\f\v\r\x01\x7f", 0},
		{"unknown", `echo $'\q\é\x\u'`, "qéxu\n", 0},
		{"NUL ends it", `x=$'a\0b'c; echo "$x"`, "ac\n", 0},
		{"no split, no glob", `echo $'*  ?'`, "*  ?\n", 0},
		{"empty", `set -- $'' a; echo $#`, "2\n", 0},
		{"with others", `echo a$'b c'"d"$'e'`, "ab cde\n", 0},
		{"in double quotes", `echo "$'a\tb'"`, "$'a\\tb'\n", 0},
		{"in a here document", "cat <<E\n$'a'\nE", "$'a'\n", 0},
		{"after $$", `x=$$'a\'; echo ${x#$$}`, "a\\\n", 0},
		{"in a substitution", `echo $(echo $'a\')b')`, "a')b\n", 0},
		{"in braces", `echo ${x:-$'a\'}b'}`, "a'}b\n", 0},
		{"assignment", `IFS=$'\n'; x=$'a b\nc'; printf '<%s>' $x`, "<a b><c>", 0},
		{"pattern", `case 'a*' in $'a\x2a') echo yes;; esac; case ab in $'a*') echo no;; esac`, "yes\n", 0},
		{"unterminated", `echo $'a`, "smsh: syntax error: unexpected end of file\n", 2},
		{"unterminated escape", `echo $'a\`, "smsh: syntax error: unexpected end of file\n", 2},
	})
}

func TestReplace(t *testing.T) {
	runTable(t, []shTest{
		{"first and all", `x=abcabc; echo ${x/b/X} ${x//b/X} ${x/b} ${x//b/}`, "aXcabc aXcaXc acabc acac\n", 0},
		{"ends", `x=abcabc; echo ${x/#a/X} ${x/#b/X} ${x/%c/X} ${x/%b/X}`, "Xbcabc abcabc abcabX abcabc\n", 0},
		{"insert", `x=abc; echo ${x/#/P} ${x/%/S} ${x//} ${x///X}`, "Pabc abcS abc abc\n", 0},
		{"longest", `x=aXbXc; echo ${x/X*/-} ${x/*X/-} ${x//*/-} ${x//?/-}`, "a- -c - -----\n", 0},
		{"empty value", `x=; echo "[${x/*/X}][${x//*/X}][${x/a/X}]"`, "[X][X][]\n", 0},
		{"slash", `x=a/b/c; echo ${x//\//-} ${x////-} ${x//"/"/-} ${x//[\/]/-}`, "a-b-c a-b-c a-b-c a-b-c\n", 0},
		{"slash in an expansion", `x=a/b; echo ${x/$(echo a/)/z} ${x/${x%b}/z}`, "zb zb\n", 0},
		{"slash in the text", `x=ab; echo ${x/a/c/d}`, "c/db\n", 0},
		{"quoted pattern", `x='a?*b'; p='?'; echo ${x/"$p"/_} ${x/'*'/_} ${x/\*/_} ${x/$p/_}`, "a_*b a?_b a?_b _?*b\n", 0},
		{"text is not a pattern", `x=abc; r='&\1*'; echo "${x/b/$r}" "${x/b/&}"`, "a&\\1*c a&c\n", 0},
		{"blanks", `x='a  b'; echo "${x//[[:space:]]/_}" "${x/  /$'\n'}"`, "a__b a\nb\n", 0},
		{"home", `HOME=/h; x=/h/f; echo ${x/#$HOME/'~'} ${x/#~/H}`, "~/f H/f\n", 0},
		{"parameters", `set -- ab 'b b'; printf '<%s>' "${@/b/x y}" "${*//b/c}"`, "<ax y><x y b><ac c c>", 0},
		{"characters", `x=été; echo ${x/é/e} ${x//[[:alpha:]]/L} ${x//t/$x}`, "eté LLL éétéé\n", 0},
		{"bytes", `x=$'\xe9a\xff'; echo "${x/a/$'\xc3'}" "${x%$'\xe9'}" "${x/$'\xff'/b}"`, "\xe9\xc3\xff \xe9a\xff \xe9ab\n", 0},
		{"alone it is a comment", `x=a#b; echo ${x/\#/-} ${x//#/-}`, "a-b a-b\n", 0},
	})
}

func TestSubstring(t *testing.T) {
	runTable(t, []shTest{
		{"start", `x=abcdef; echo "${x:2} ${x:0} [${x:6}] [${x:9}]"`, "cdef abcdef [] []\n", 0},
		{"length", `x=abcdef; echo "${x:1:2} [${x:1:0}] ${x:4:9} ${x::2}"`, "bc [] ef ab\n", 0},
		{"from the end", `x=abcdef; echo "${x: -2} ${x:(-3):2} ${x:1:-1} [${x: -9}] [${x:3:-4}]"`, "ef de bcde [] []\n", 0},
		{"expressions", `x=abcdef n=2; echo ${x:n} ${x:$n:1} ${x:n+1:n} ${x:n>1?1:0:2} ${x:$((n)):$(echo 1)}`, "cdef c de bc c\n", 0},
		{"characters", `x=日本語; echo ${x:1:1} ${x: -1}`, "本 語\n", 0},
		{"huge", `x=abc; echo "[${x:9223372036854775807}][${x:1:9223372036854775807}][${x: -9223372036854775807}]"`, "[][bc][]\n", 0},
		{"parameters", `set -- a "b c" d; printf '<%s>' "${@:2}" - "${@:1:1}" - "${@: -1}" - "${*:1:2}"`, "<b c><d><-><a><-><d><-><a b c>", 0},
		{"no parameters", `set -- a; set -- "${@:2}"; echo $#`, "0\n", 0},
		{"name", `echo ${@:0}`, "smsh\n", 0},
		{"parameter", `set -- abc; echo ${1:1}`, "bc\n", 0},
		{"nothing", `x=a; echo ${x:}`, "smsh: bad substitution: ${x:}\n", 1},
		{"not a number", `x=a; echo ${x:1 1}`, "smsh: x: unexpected \"1\"\n", 1},
		{"not this", `x=a; echo ${x:-b} ${x:+b}`, "a b\n", 0},
	})
}

func TestPatternClasses(t *testing.T) {
	runTable(t, []shTest{
		{"case", `for c in 5 a é _ ' '; do case $c in
			[[:digit:]]) echo digit;; [[:alpha:]]) echo letter;; [_[:upper:]]) echo other;; [![:graph:]]) echo blank;; esac; done`,
			"digit\nletter\nletter\nother\nblank\n", 0},
		{"unknown", `case a in [[:odd:]]) echo no;; [[:odd:]a]) echo a;; esac`, "a\n", 0},
		{"not a class", `case : in [:alpha:]) echo list;; esac; case a] in [[:a]]) echo pair;; esac`, "list\npair\n", 0},
		{"quoted", `case '[:alpha:]' in "[:alpha:]") echo text;; esac`, "text\n", 0},
		{"remove", `x=abc123; echo ${x%%[[:digit:]]*} ${x##*[[:alpha:]]}`, "abc 123\n", 0},
	})
	// They are the same as those of sed and tr.
	for _, name := range []string{"alpha", "digit", "alnum", "lower", "upper", "punct", "graph", "print", "blank", "space", "cntrl", "xdigit"} {
		class := "[:" + name + ":]"
		re := regexp.MustCompile("[" + sedClass(class) + "]")
		for c := rune(0); c <= 0x1ffff; c++ {
			if 0xd800 <= c && c <= 0xdfff {
				continue
			}
			if inClass(class, c) != re.MatchString(string(c)) {
				t.Fatalf("%s: %U: sed does not agree", class, c)
			}
		}
		if inClass(class, trByte+0xe9) {
			t.Errorf("%s has a byte that is not a character", class)
		}
	}
}

// randomPattern returns a pattern and a text that are likely to match.
func randomPattern(rnd *rand.Rand) (pat, text string) {
	parts := []string{"a", "b", "c", "*", "?", "[ab]", "[!a]", "[b-c]", "é", `\*`, "[[:alpha:]]", "ab"}
	for range rnd.Intn(5) {
		pat += parts[rnd.Intn(len(parts))]
	}
	for range rnd.Intn(9) {
		text += string([]rune("aabbcé*")[rnd.Intn(7)])
	}
	return pat, text
}

// The matcher for prefixes has to agree with the one for whole texts.
func TestLongestPrefix(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for range 50000 {
		pat, text := randomPattern(rnd)
		rs, want := []rune(text), -1
		for i := range len(rs) + 1 {
			if matchRunes([]rune(pat), rs[:i]) {
				want = i
			}
		}
		m := newPrefixMatcher(pat)
		if got := m.longest(rs); got != want {
			t.Fatalf("%q in %q: got %d, want %d", pat, text, got, want)
		}
		if got := m.longest(rs); got != want {
			t.Fatalf("%q in %q: the second time got %d, want %d", pat, text, got, want)
		}
	}
}

// Quotes in the word of ${x:-word}.
func TestQuotesInWord(t *testing.T) {
	runTable(t, []shTest{
		{"apostrophe", `echo "${x:-it's}" "${x-a'}" "${y=b'}$y"`, "it's a' b'b'\n", 0},
		{"message", `echo "${1:?can't read it}"`, "smsh: 1: can't read it\n", 1},
		{"in double quotes", `echo "${x:-'q'}" "${x:-"d  q"}" "${x:-""}" "${x:-~}"`, "'q' d  q  ~\n", 0},
		{"escapes in double quotes", `echo "${x:-a\b\$\"\\\}c\'}"`, "a\\b$\"\\}c\\'\n", 0},
		{"set", `x=1; echo "${x:-it's}" "${x:+it's}"`, "1 it's\n", 0},
		{"nested", `echo "${x:-${y:-it's}}" "${x:-$(echo 'a}b')}"`, "it's a}b\n", 0},
		{"pattern", `x="a'b}c"; echo "${x#a"'"}" "${x%'}c'}" "${x//\'}"`, "b}c a'b ab}c\n", 0},
		{"brace", `x=1; echo "${x:-{a}}" "${y:-{a}}"`, "1} {a}\n", 0},
		{"fields", `for i in ${x:-"a b" c d'e f'}; do echo "<$i>"; done`, "<a b>\n<c>\n<de f>\n", 0},
		{"parameters", `set -- "a b" ''; for i in ${1+"$@"} "${x:-$@}"; do echo "<$i>"; done`, "<a b>\n<>\n<a b>\n<>\n", 0},
		{"no parameters", `set -- ${1+"$@"}; echo $#`, "0\n", 0},
		{"no file names", `(cd /; echo ${x:-'*'} ${x:-"?"*nothere})`, "* ?*nothere\n", 0},
		{"empty field", `set -- ${x:-""} ${x:-} ${x:-''}; echo $#`, "2\n", 0},
		{"home", `HOME=/h; echo ${x:-~} ${x:-"~"} ${x:-~/a}`, "/h ~ /h/a\n", 0},
		{"assigned", `echo ${x:="a  b"} "$x"`, "a b a  b\n", 0},
		{"assignment", `x=${y:-'a  b'}; echo "$x"`, "a  b\n", 0},
		{"case", `case 'a*' in ${x:-'a*'}) echo yes;; esac; case ab in ${x:-"a*"}) echo no;; ${x:-a*}) echo ab;; esac`, "yes\nab\n", 0},
		{"here document", "cat <<E\n${x:-it's} ${x:-\"a b\"} ${x:-\\}}\nE", "it's a b }\n", 0},
		{"line of a here document", "cat <<E\na\\\nb\nE\ncat <<'E'\na\\\nb\nE", "ab\na\\\nb\n", 0},
		{"open", `echo "${x:-it's"`, "smsh: syntax error: unexpected end of file\n", 2},
	})
}

func TestQuotesInWordLikeKsh(t *testing.T) {
	rnd := rand.New(rand.NewSource(4))
	bare := []string{"a", " ", "b c", "'q  r'", `"d  e"`, "$v", `"$v"`, `\ `, "'*'", `"$@"`, "''", "${n-'x  y'}", `$(echo "s  t")`}
	quoted := []string{"a", " ", "b  c", "'q  r'", "'", "$v", `\"`, `\}`, `\n`, "$@", "${n-it's}", `$(echo "s  t")`, "{"}
	var scripts []string
	for i := range 3000 {
		word := ""
		parts, q := bare, ""
		if i%2 == 1 {
			parts, q = quoted, `"`
		}
		for range 1 + rnd.Intn(4) {
			word += parts[rnd.Intn(len(parts))]
		}
		op := []string{"n-", "n:-", "v+", "v:+", "n:=", "v-"}[rnd.Intn(6)]
		if op == "n:=" && strings.Contains(word, "$@") {
			continue
		}
		scripts = append(scripts, "set -f; set -- '1  2' 3; v='V  W'; for i in p"+q+"${"+op+word+"}"+q+"s; do echo \"<$i>\"; done; echo \"$n\"")
	}
	compareWithKsh(t, scripts)
}

// compareWithKsh runs each script here and in ksh.
func compareWithKsh(t *testing.T, scripts []string) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("needs the ksh of macOS")
	}
	// One ksh for all of them: they are started in subshells.
	const end = "\n=====\n"
	var all strings.Builder
	for _, src := range scripts {
		all.WriteString("(" + src + "\n)\necho \"st $?\"; echo; echo =====\n")
	}
	cmd := exec.Command("/bin/ksh", "-c", all.String())
	cmd.Env = []string{"LC_ALL=en_US.UTF-8", "PATH=/bin:/usr/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("ksh: %v", err)
	}
	want := strings.Split(string(out), end)
	if len(want) != len(scripts)+1 {
		t.Fatalf("ksh ran %d of %d scripts", len(want)-1, len(scripts))
	}
	for i, src := range scripts {
		var got strings.Builder
		New().Run("("+src+"\n)\necho \"st $?\"\n", NewIO(nil, &got, nil))
		if got.String() != want[i]+"\n" && got.String() != want[i] {
			t.Errorf("%s\n got %q\n ksh %q", src, got.String(), want[i])
		}
	}
}

func TestReplaceLikeKsh(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	var scripts []string
	for len(scripts) < 3000 {
		pat, text := randomPattern(rnd)
		if pat == "" || strings.Trim(pat, "*") == "" {
			continue // an empty match: bash and ksh do not agree
		}
		op := []string{"/", "//", "/#", "/%"}[rnd.Intn(4)]
		scripts = append(scripts, "x='"+text+"'; echo \"[${x"+op+pat+"/<>}]\"")
	}
	compareWithKsh(t, scripts)
}

// randomList returns commands in which some fail.
func randomList(rnd *rand.Rand, depth int) string {
	simple := []string{"true", "false", "echo a", "(exit 3)", "f", "g"}
	if depth == 0 {
		return simple[rnd.Intn(len(simple))]
	}
	sub := func() string { return randomList(rnd, depth-1) }
	switch rnd.Intn(10) {
	case 0:
		return sub() + " && " + sub()
	case 1:
		return sub() + " || " + sub()
	case 2:
		return "{ " + sub() + "; }"
	case 3:
		return "( " + sub() + " )"
	case 4:
		return "if " + sub() + "; then " + sub() + "; else " + sub() + "; fi"
	case 5:
		return "for i in 1 2; do " + sub() + "; done"
	case 6:
		return "! { " + sub() + "; }"
	case 7:
		return "case a in a) " + sub() + ";; esac"
	default:
		return "{ " + sub() + "\n" + sub() + "; }"
	}
}

func TestErrexitLikeKsh(t *testing.T) {
	rnd := rand.New(rand.NewSource(3))
	var scripts []string
	for range 1500 {
		scripts = append(scripts, "set -e; f() { echo f; false; echo g; }; g() { false && true; }\n"+
			randomList(rnd, 1+rnd.Intn(3))+"\necho end")
	}
	compareWithKsh(t, scripts)
}

// Long values must not take time that grows with the square of their length.
func TestReplaceLong(t *testing.T) {
	sh := New()
	sh.setVar("x", strings.Repeat("some words\n", 100000))
	start := time.Now()
	for _, tc := range []struct{ src, want string }{
		{`y=${x//$'\n'/ }; echo ${#y}`, "1100000\n"},
		{`y=${x//[[:space:]]}; echo ${#y}`, "900000\n"},
		{`y=${x/*nothere/}; echo ${#y}`, "1100000\n"},
		{`y=${x//*nothere/}; echo ${#y}`, "1100000\n"},
		{`y=${x: -5:4}; echo $y`, "ords\n"},
	} {
		if got := output(sh, tc.src); got != tc.want {
			t.Errorf("%s: got %q", tc.src, got)
		}
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("it took %v", took)
	}
}

func FuzzParameter(f *testing.F) {
	for _, s := range []string{"/a/b", "//[!a]*/$x", "/#~/", ":1:-1", ":(-2)", ":a?1:2:3", "/$'\\", "/%\\/", ":'", "//[[:", ":$((", "//\"/", "-it's", ":+\"$@\"", "-{\\}"} {
		f.Add(s, "abc\xff é")
	}
	f.Fuzz(func(t *testing.T, form, val string) {
		if len(form) > 40 || strings.ContainsAny(form, "`(") {
			return // no commands
		}
		sh := New()
		sh.setVar("x", val)
		sh.SetArgs("name", val, "b")
		for _, raw := range []string{"${x" + form + "}", "${@" + form + "}", "$'" + form + "'", "\"${x" + form + "}\"", "${n" + form + "}", "\"${n" + form + "}\""} {
			sh.expandFields(&Word{raw}, NewIO(nil, nil, nil))
			cutWord(form, '/')
			cutWord(form, ':')
		}
	})
}

func TestAssignmentsInOrder(t *testing.T) {
	sh := inDir(t, tempDir(t))
	for _, tc := range []struct{ src, want string }{
		{"H=/a; H=$H/L P=$H/bin; echo $H $P", "/a/L /a/L/bin\n"},
		{"H=/a P=old; H=$H/L P=$H/bin env | grep '^[HP]='; echo $H $P", "H=/a/L\nP=/a/L/bin\n/a old\n"},
		{"unset H; H=1 P=$(sh -c 'echo $H') env | grep ^P=; echo [$H]", "P=1\n[]\n"},
		{"unset H; H=1 P=$H$(sh -c 'echo [$H]'); echo $P", "1[]\n"},
		{"H=/a; H=/b echo $H", "/a\n"},
		{"a=1 a=$a$a a=$a$a; echo $a; a=2 a=${a}3 true; echo $a", "1111\n1111\n"},
		{"a=1 b=$((a+=1)); echo $a $b", "2 2\n"},
		{"unset b; a= b=${a:=x}; echo $a$b", "xx\n"},
		// A redirection does not see them, and nothing is set if it fails.
		{"echo old >f; echo new >g; x=f; x=g cat <$x; x=g y=1 <none; echo $x $y", "old\nsmsh: open none: no such file or directory\nf\n"},
		{"set -x; a=1 b=$a true; set +x", "+ a=1 b=1 true\n+ set +x\n"},
		{"unset a; (a=1 b=${c?gone}; echo no); a=1 b=$(exit 3); echo $? $a", "smsh: c: gone\n3 1\n"},
	} {
		if got := output(sh, tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
}
