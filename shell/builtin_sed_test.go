package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// sed runs sed with args on input.
func sed(ctx context.Context, input string, args ...string) (out, errs string, status int) {
	var o, e strings.Builder
	sh := New()
	sh.SetContext(ctx)
	status = biSed(sh, sh.stoppable(NewIO(strings.NewReader(input), &o, &e)), args)
	return o.String(), e.String(), status
}

type sedTest struct{ args, in, want string } // args are separated by spaces

func sedTable(t *testing.T, tests []sedTest) {
	t.Helper()
	for _, tc := range tests {
		got, errs, status := sed(context.Background(), tc.in, strings.Split(tc.args, " ")...)
		if got != tc.want || errs != "" || status != 0 {
			t.Errorf("sed %s of %q: status %d %s\n got %q\nwant %q", tc.args, tc.in, status, errs, got, tc.want)
		}
	}
}

func TestSedCommands(t *testing.T) {
	const abc = "a\nb\nc\n"
	sedTable(t, []sedTest{
		{"", abc, abc},
		{"p", "a\n", "a\na\n"},
		{"-n p", abc, abc},
		{"-n 2p", abc, "b\n"},
		{"-n $p", abc, "c\n"},
		{"-ne p", abc, abc},
		{"-ne2p", abc, "b\n"},
		{"-n -e 1p -e 3p", abc, "a\nc\n"},
		{"-n -- p", abc, abc},
		{"-n p -", abc, abc},
		{"-n p - -", abc, abc},
		{"2d", abc, "a\nc\n"},
		{"$!d", abc, "c\n"},
		{"2q", abc, "a\nb\n"},
		{"-n 2q", abc, ""},
		{"/b/q;s/a/x/", abc, "x\nb\n"},
		{"=", "a\nb\n", "1\na\n2\nb\n"},
		{"-n $=", abc, "3\n"},
		{"y/abc/xyz/", "cab\n", "zxy\n"},
		{`y,a\,\\,1\n2,`, "a,\\", "1\n2"},
		{"y/é/e/", "\xffé\xc3", "\xffe\xc3"},
		{"y/ab/ba/", "ab\n", "ba\n"},
		{"y/aa/bc/", "a\n", "b\n"},
		{"p;d;p", "a\n", "a\n"},
		{";;p;;\n;=", "a\n", "a\n1\na\n"},
		{"#n", abc, ""},
		{"#n\n2p", abc, "b\n"},
		{"p#c", "a\n", "a\na\n"},
		{"-e #c;d -e p", "a\n", "a\na\n"},

		// groups
		{"-n 2{p;p}", abc, "b\nb\n"},
		{"-n 2!{p;p}", abc, "a\na\nc\nc\n"},
		{"-n 1,2{/b/{=;p};};$p", abc, "2\nb\nc\n"},
		{"{{}};{;}", "a\n", "a\n"},
		{"2{d};s/$/x/", abc, "ax\ncx\n"},

		// addresses
		{"-n 1,2p", abc, "a\nb\n"},
		{"-n 2,1p", abc, "b\n"},
		{"-n 2,0p", abc, "b\n"},
		{"-n 2,$p", abc, "b\nc\n"},
		{"-n $,1p", abc, "c\n"},
		{"-n 2,9p", abc, "b\nc\n"},
		{"-n 99999999999999999999999p", abc, ""},
		{"-n /B/Ip", abc, "b\n"},
		{`-n \,b,p`, abc, "b\n"},
		{`-n \bB\bIbp`, "Bb\n", ""},
		{"-n /a/,/a/p", "a\nb\na\nc\n", "a\nb\na\n"},
		{"-n /a/,/b/p", "a\nb\nc\na\nc\n", "a\nb\na\nc\n"},
		{"-n /a/,2p", "a\nb\na\nc\n", "a\nb\na\n"},
		{"-n /a/,/b/!p", "a\nb\nc\na\nc\n", "c\n"},
		{"-n /x/{/x/,4p}", "a\nx2\na\na\na\nx6\nx7\n", "x2\nx7\n"}, // 6 ends the range
		{"-n 2{1,3p}", abc, ""},                                    // a range starts at its first address

		// newlines
		{"p", "a", "a\na"},
		{"$d", "a\nb", "a\n"},
		{"=", "a", "1\na"},
		{"-n $=", "a", "1\n"},
		{"1q", "a", "a"},
		{"p", "\n", "\n\n"},
		{"p", "", ""},
		{"$p", "", ""},
	})
}

func TestSedSubstitute(t *testing.T) {
	sedTable(t, []sedTest{
		{"s/a/b/", "aa\na\n", "ba\nb\n"},
		{"s/a/b/g", "aa\n", "bb\n"},
		{"s/a/b/2", "aaa\n", "aba\n"},
		{"s/a/b/2g", "aaa\n", "abb\n"},
		{"s/a/b/g2", "aaa\n", "abb\n"},
		{"s/a/b/4", "aaa\n", "aaa\n"},
		{"-n s/a/b/p", "a\nc\n", "b\n"},
		{"-n s/a/b/2p", "a\naa\n", "ab\n"},
		{"s/A/b/gi", "aA\n", "bb\n"},
		{"s/A/b/I;s/b/c/", "a\n", "c\n"},
		{"s|a/b|c|", "a/b\n", "c\n"},
		{"séaébé", "a\n", "b\n"},
		{"s/a/&b&/", "a\n", "aba\n"},
		{`s/a/\&\\\/\-\n\t/`, "a\n", "&\\/-\n\t\n"},
		{"s/a/x\\\ny/", "a\n", "x\ny\n"},
		{`-e s/a/x\ -e y/`, "a\n", "x\ny\n"},
		{`s/\(a*\)\(b\)/\2\1/`, "aab\n", "baa\n"},
		{`-E s/(a*)(b)|(c)/\2\1[\3]/g`, "aabc\n", "baa[][c]\n"},
		{`s1a1\11`, "a\n", "1\n"},
		{`s&a&\&&`, "a\n", "&\n"},
		{"s/a//", "a", ""},

		// The last pattern used, which need not be the last in the script.
		{"/a/s//x/", "aba\n", "xba\n"},
		{"s/a/b/;s//c/", "aa\n", "bc\n"},
		{"/a/!s/b/x/;s//y/", "ac\nbb\n", "yc\nxy\n"},

		// empty matches
		{"s/x*/-/g", "abc\n", "-a-b-c-\n"},
		{"s/b*/-/g", "abbc\n", "-a-c-\n"},
		{"s/b*/-/2", "abbc\n", "a-c\n"},
		{"s/b*/-/3", "abbc\n", "abbc-\n"},
		{"s/x*/-/g", "éa", "-é-a-"},
		{"s/x*/-/g", "", ""},
		{"s/x*/-/g", "\n", "-\n"},
		{"s/x*/-/g", "\xff\xc3\n", "-\xff-\xc3-\n"},
		{"s/^/-/g", "aa\n", "-aa\n"},
		{"s/$/-/g", "aa\n", "aa-\n"},
		{"s/^a/-/g", "aaa\n", "-aa\n"},
		{`s/^a\|b/-/g`, "aab\n", "-a-\n"},
		{`s/\(^a\)*/-/g`, "aab\n", "-a-b-\n"},

		// A newline in the line is a character like others.
		{`s/b/\n/;s/a.c/x/`, "abc\n", "x\n"},
		{`s/b/\n/;s/[^a]c/x/`, "abc\n", "ax\n"},
		{`s/b/\n/;s/^c\|a$/x/g`, "abc\n", "a\nc\n"},
		{`s/b/\n/;y/\n/z/`, "abc\n", "azc\n"},
	})
}

// The replacements that were made, as x, show what a pattern matches.
func TestSedPatterns(t *testing.T) {
	for _, tc := range []struct{ basic, extended, in, want string }{
		{"a+", `a\+`, "aa+", "ax"},
		{`a\+`, "a+", "aa+", "x+"},
		{"a?b|c", `a\?b\|c`, "a?b|cb", "xb"},
		{`a\?b\|c`, "a?b|c", "abcab", "xxx"},
		{"(a){2}", `\(a\)\{2}`, "(a){2}", "x"},
		{`\(ab\)\{2\}`, "(ab){2}", "ababab", "xab"},
		{`a\{2,\}`, "a{2,}", "abaaa", "abx"},
		{`a\{1,2\}`, "a{1,2}", "aaab", "xxb"},
		{`a\{,2\}b`, "a{,2}b", "aaab", "ax"},
		{`a\{0\}b`, "a{0}b", "ab", "ax"},
		{"a**", "a*+?", "aab", "xbx"},
		{`a\?\?b`, "a??b", "aab", "ax"},
		{"a**?", `a*\?`, "aa?", "x"},
		{"*a", `\*a`, "a*a", "ax"},
		{"^*a", `^\*a`, "*a*a", "x*a"},
		{`\(*a\)`, `(\*a)`, "*a", "x"},
		{`b\|*a`, `b|\*a`, "b*a", "xx"},
		{`\+a\|\?b`, `\+a|\?b`, "+a?b", "xx"},
		{"a^b$c", `a\^b\$c`, "a^b$c", "x"},
		{"^^", `^\^`, "^^", "x^"},
		{"$$", `\$$`, "$$", "$x"},
		{`\(^a\)`, "(^a)", "aa", "xa"},
		{`\(a$\)`, "(a$)", "aa", "ax"},
		{`b\|^a`, "b|^a", "aab", "xax"},
		{`a$\|b`, "a$|b", "aba", "axx"},
		{`a\|\(b\|\)c`, "a|(b|)c", "abcc", "xxx"},
		{"", "a^b", "a^b", ""},
		{"", "a$b", "a$b", ""},
		{"", "{a}", "{a}", "x"},
		{"", "a{b", "a{b", "x"},
		{"", "a)", "a)", "x"},

		// the longest of the leftmost
		{`a\|ab\|abc`, "a|ab|abc", "abcd", "xd"},
		{`x*\|b`, "x*|b", "b", "x"},

		{`\.\*\[\]\^\$\/\-\"`, `\.\*\[\]\^\$\/\-\"`, `.*[]^$/-"`, "x"},
		{`\\`, `\\`, `a\`, "ax"},
		{`\t`, `\t`, "t\t", "tx"},
		{`a}`, `a\}`, "a}", "x"},
		{"éé*", "é+", "éaé", "xax"},
		{".", ".", "é\xff", "xx"},

		// nothing of Go's
		{"a*?", `a*\?`, "aa?", "x"},
		{"a+?", `a\+\?`, "a+?", "x"},
		{"(?i)A", `\(\?i\)A`, "(?i)A", "x"},
		{"(?:A)", `\(\?:A\)`, "(?:A)", "x"},
		{`\\d`, `\\d`, `1\d`, "1x"},
		{`\\pL`, `\\pL`, `a\pL`, "ax"},
		{`\\Qa*`, `\\Qa*`, `\Qaaa*`, "x*"},
		{`[\pL]`, `[\pL]`, `a\p`, "axx"},
		{`[[:^alpha:]]*`, `[[:^alpha:]]*`, "a", "error"},

		{"[]a]", "[]a]", "a]b", "xxb"},
		{"[^]a]", "[^]a]", "a]b", "a]x"},
		{"[]]", "[]]", "a]b", "axb"},
		{`[\]`, `[\]`, `a\b`, "axb"},
		{`[\]]`, `[\]]`, `a\]]`, "ax]"},
		{`[\\n]`, `[\\n]`, `a\n`, "axx"},
		{`[\n\t]`, `[\n\t]`, "\tnt", "xnt"},
		{`[\.]`, `[\.]`, `a\.`, "axx"},
		{"[/]", "[/]", "a/", "ax"},
		{`[\/]`, `[\/]`, `a/\`, "axx"},
		{"[a-c]", "[a-c]", "abcd-", "xxxd-"},
		{"[a-]", "[a-]", "ab-", "xbx"},
		{"[-a]", "[-a]", "ab-", "xbx"},
		{"[a-c-]", "[a-c-]", "bd-", "xdx"},
		{"[%--]", "[%--]", "%&-.", "xxx."},
		{"[[a]", "[[a]", "[a]", "xx]"},
		{"[&&~~]", "[&&~~]", "a&~", "axx"},
		{"[^^]", "[^^]", "a^", "x^"},
		{"[a^]", "[a^]", "a^", "xx"},
		{"[.*$]", "[.*$]", "a.*$", "axxx"},
		{"[[:alpha:]]", "[[:alpha:]]", "aé1", "xx1"},
		{"[^[:alnum:]_]", "[^[:alnum:]_]", "aé1_-", "aé1_x"},
		{"[[:digit:][:space:]-]", "[[:digit:][:space:]-]", "a1 -", "axxx"},
		{"[[:upper:]]", "[[:upper:]]", "aAÉ", "axx"},
		{"[[:lower:]]", "[[:lower:]]", "aéA", "xxA"},
		{"[[:punct:]]", "[[:punct:]]", "!-^`~a—\xff", "xxxxxax\xff"},
		{"[[:xdigit:]]", "[[:xdigit:]]", "aFg", "xxg"},
		{"[[:blank:]]", "[[:blank:]]", "\t \r", "xx\r"},
		{"[[:cntrl:]]", "[[:cntrl:]]", "\x01\x7fa", "xxa"},
		{"[^[:print:]]", "[^[:print:]]", "a é\x01", "a éx"},
		{"[^[:graph:]]", "[^[:graph:]]", "a é", "axé"},
	} {
		if !strings.Contains(tc.want, "x") && tc.want != "error" {
			tc.want = tc.in // no match
		}
		for i, pat := range []string{tc.basic, tc.extended} {
			if pat == "" {
				continue
			}
			got, errs, status := sed(context.Background(), tc.in, []string{"-n", "-nE"}[i], "s/"+pat+"/x/g;p")
			if status != 0 {
				got = "error"
			}
			if got != tc.want {
				t.Errorf("%s in %q\n got %q %s\nwant %q", pat, tc.in, got, errs, tc.want)
			}
		}
	}
}

// An escaped delimiter is the character without the backslash, special or not.
func TestSedDelimiters(t *testing.T) {
	sedTable(t, []sedTest{
		{`s|a\|b|x|`, "a|b\n", "x\n"},
		{`-E s|a\|b|x|`, "a|b\n", "x|b\n"},
		{`s.a\.b.x.`, "acb\n", "x\n"},
		{`s*a\*b*x*`, "aab\n", "x\n"},
		{`s(\(a(x(`, "(a\n", "x\n"},
		{`s,a\,b,x\,y,`, "a,b\n", "x,y\n"},
		{`s,[,],x,`, "a,b\n", "axb\n"},
	})
}

func TestSedErrors(t *testing.T) {
	const where = "sed: character "
	for _, tc := range []struct{ script, want string }{
		{"h", where + "1 of the script: the command h is not supported\n"},
		{"p;N", where + "3 of the script: the command N is not supported\n"},
		{"é", where + "1 of the script: there is no command \"é\"\n"},
		{"p\n  b x", "sed: line 2 of the script, character 3: the command b is not supported\n"},
		{"/é/x", where + "4 of the script: the command x is not supported\n"},
		{":a", where + "1 of the script: the command : is not supported\n"},
		{"1", where + "2 of the script: a command is missing\n"},
		{"1,p", where + "3 of the script: the second address must be a number, $ or a pattern\n"},
		{"0p", where + "1 of the script: there is no line 0\n"},
		{"1!!p", where + "3 of the script: more than one !\n"},
		{"1,2q", where + "1 of the script: q takes one address, not a range\n"},
		{"q5", where + "2 of the script: unexpected \"5\" after a command\n"},
		{"pp", where + "2 of the script: unexpected \"p\" after a command\n"},
		{"{p", where + "1 of the script: { without }\n"},
		{"p;}", where + "3 of the script: } without {\n"},
		{"{p;1}", where + "4 of the script: } takes no address\n"},
		{"1#", where + "1 of the script: a comment takes no address\n"},
		{"/a", where + "2 of the script: the pattern has no closing /\n"},
		{"s", where + "2 of the script: a delimiter such as / is missing\n"},
		{"s/a", where + "3 of the script: the pattern has no closing /\n"},
		{"s/a/b", where + "5 of the script: the replacement has no closing /\n"},
		{"s/a/b\nc/", "sed: line 1 of the script, character 6: a new line in the replacement needs a \\ before it\n"},
		{"s/a/b/w f", where + "7 of the script: the flag w of s is not supported\n"},
		{"s/a/b/x", where + "7 of the script: unexpected \"x\" after a command\n"},
		{"s/a/b/gg", where + "8 of the script: s has this flag twice\n"},
		{"s/a/b/0", where + "7 of the script: there is no match 0\n"},
		{`s/a/\1/`, where + "5 of the script: \\1 in the replacement: the pattern has no such group\n"},
		{`s/a/\U&/`, where + "5 of the script: \\U in the replacement is not supported\n"},
		{`s/\(a\)\1//`, where + "3 of the script: pattern \\(a\\)\\1: the back-reference \\1 is not supported\n"},
		{`s/\w//`, where + "3 of the script: pattern \\w: \\w is not supported\n"},
		{`s/\(a//`, where + "3 of the script: pattern \\(a: a group is not closed\n"},
		{`s/a\)//`, where + "3 of the script: pattern a\\): \\) without \\(\n"},
		{"s/[a//", where + "3 of the script: [ without ] in the pattern\n"},
		{"s/[b-a]//", where + "3 of the script: pattern [b-a]: the range b-a is empty\n"},
		{"s/[[:foo:]]//", where + "3 of the script: pattern [[:foo:]]: [:foo:] is not supported\n"},
		{"s/[[.a.]]//", where + "3 of the script: pattern [[.a.]]: [.a.] is not supported\n"},
		{`s/a\{2,1\}//`, where + "3 of the script: pattern a\\{2,1\\}: bad repetition count {2,1}\n"},
		{`s/a\{2000\}//`, where + "3 of the script: pattern a\\{2000\\}: a repetition count over 1000\n"},
		{`s/a\{2\}*//`, where + "3 of the script: pattern a\\{2\\}*: a repetition of a repetition\n"},
		{"s/\xff//", where + "3 of the script: pattern \xff: it is not UTF-8\n"},
		{"s//b/I", where + "3 of the script: an empty pattern, for the last one used, takes no I\n"},
		{"y/a/bc/", where + "2 of the script: y with 1 characters and 2 to replace them\n"},
		{`y/\a/b/`, where + "3 of the script: \\a in y is not supported\n"},
		{"s//b/", "sed: an empty pattern stands for the last one used, but there was none\n"},
		{`/a/s//\1/`, "sed: \\1 in the replacement: the last pattern used has no such group\n"},
	} {
		if out, errs, status := sed(context.Background(), "a\n", tc.script); out != "" || errs != tc.want || status != 1 {
			t.Errorf("%s: status %d, output %q\n got %q\nwant %q", tc.script, status, out, errs, tc.want)
		}
	}
	for _, tc := range []struct{ args, want string }{
		{"-E|s/*a//", where + "3 of the script: pattern *a: nothing before * to repeat\n"},
		{"-E|s/(?i)a//", where + "3 of the script: pattern (?i)a: nothing before ? to repeat\n"},
		{"-i|p|f", "sed: -i is not supported: write to another file, then mv that to the first\n"},
		{"-i.bak|p|f", "sed: -i is not supported: write to another file, then mv that to the first\n"},
		{"-nf|f", "sed: -f is not supported: give the script as an argument\n"},
		{"-z|p", "sed: unknown option: -z\n" + sedUsage + "\n"},
		{"--posix|p", "sed: unknown option: --posix\n" + sedUsage + "\n"},
		{"-n|-e", "sed: -e needs a script\n" + sedUsage + "\n"},
		{"-n", "sed: " + sedUsage + "\n"},
	} {
		if out, errs, status := sed(context.Background(), "a\n", strings.Split(tc.args, "|")...); out != "" || errs != tc.want || status != 1 {
			t.Errorf("%s: status %d, output %q\n got %q\nwant %q", tc.args, status, out, errs, tc.want)
		}
	}
}

func TestSedFiles(t *testing.T) {
	dir := tempDir(t)
	os.Mkdir(filepath.Join(dir, "d"), 0o777)
	for name, text := range map[string]string{"ab": "a\nb", "cd": "c\nd\n", "none": ""} {
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666)
	}
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"sed -n '$p;=' ab cd", "1\n2\n3\nd\n4\n", 0},
		{"sed '' cd ab", "c\nd\na\nb", 0},
		{"sed '' ab cd", "a\nb\nc\nd\n", 0},
		{"sed 3,4d ab cd", "a\nb\n", 0},
		{"sed '$s/$/x/' ab none", "a\nbx", 0},
		{"sed 2,3d - cd <ab", "a\nd\n", 0},
		{"sed -n '$p' ab d nope", "sed: d: is a directory\nsed: nope: no such file or directory\nb", 1},
		{"sed 1q ab nope", "a\n", 0},
		{"sed -e 1q -e '$d' ab nope", "a\n", 0},
		{"sed 1q nope ab", "sed: nope: no such file or directory\na\n", 1},
		{"sed s//x/ ab nope", "sed: an empty pattern stands for the last one used, but there was none\n", 1},
		{"sed k nope", "sed: character 1 of the script: there is no command \"k\"\n", 1},

		// q leaves the rest, but for the line that shows whether another is
		// the last.
		{"{ sed 1q; echo -; cat; } <cd", "c\n-\nd\n", 0},
		{"{ sed -n '1q;$p'; echo -; cat; } <cd", "-\n", 0},
		{"seq 4 | { sed -n '1q;$p'; cat; }", "3\n4\n", 0},
		{"seq 4 | { sed '/2/q'; echo -; sed q; echo -; cat; }", "1\n2\n-\n3\n-\n4\n", 0},
		{"{ sed 5q; cat; } <ab", "a\nb", 0},

		{"seq 100000000 | sed -n p | head -n 1", "1\n", 0},
		{"while :; do echo y; done | sed 2q", "y\ny\n", 0},
	} {
		if got, status := timedRun(t, dir, tc.src); got != tc.want || status != tc.status {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, status, got, tc.want)
		}
	}
}

// A line is written once it has been edited, or with a $ once the next is
// read.
func TestSedStreams(t *testing.T) {
	for _, script := range []string{"s/a/b/", "$d;s/a/b/", "5q;s/a/b/"} {
		in, w := io.Pipe()
		r, out := io.Pipe()
		go func() {
			New().Run("sed '"+script+"'", NewIO(in, out, io.Discard))
			out.Close()
		}()
		go io.WriteString(w, "a\na\n")
		got := make(chan string, 1)
		go func() {
			line, _ := readLine(r)
			got <- line
		}()
		select {
		case line := <-got:
			if line != "b" {
				t.Errorf("%s: got %q", script, line)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: no output before the end of the input", script)
		}
		w.Close()
		io.Copy(io.Discard, r)
	}
}

func TestSedWriteError(t *testing.T) {
	for _, script := range []string{"p", "$p", "="} {
		in := &countReader{r: strings.NewReader(strings.Repeat("a\n", 100000))}
		var errs strings.Builder
		status := New().Run("sed '"+script+"'", NewIO(in, &fullDisk{err: errors.New("disk full")}, &errs))
		if status != 1 || errs.String() != "sed: write error: disk full\n" || in.total > 100000 {
			t.Errorf("%s: status %d, read %d, errors %q", script, status, in.total, errs.String())
		}
	}
}

func TestSedInterrupt(t *testing.T) {
	dir := tempDir(t)
	// Each match looks at the whole rest of the line for a b.
	os.WriteFile(filepath.Join(dir, "f"), []byte(strings.Repeat("a", 200000)), 0o666)
	for _, src := range []string{
		"while :; do echo a; done | sed -n '$p'; echo no",
		"sed -n '$p' /dev/zero; echo no",
		`sed -n 's/a\|a*b/x/gp' f; echo no`,
	} {
		if out, status := interruptRun(t, dir, src); out != "" || status != 130 {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
	}
}

func TestSedLarge(t *testing.T) {
	const n = 300000
	many := func(s string) string { return strings.Repeat(s, n) }
	for _, tc := range []struct {
		script, in, want string // want is empty for an error
	}{
		{"s/a/bb/g", many("a"), many("bb")},
		{"s/x*/-/g", many("a"), many("-a") + "-"},
		{many("{") + "s/a/b/" + many("}"), "a", "b"},
		{many("p;") + "d", "", ""},
		{"s/a" + many("*") + "/b/", "a", "b"},
		{"s/" + many(`a\+*`) + "/b/", "a", "b"},
		{"s/" + many(`\(`) + many(`\)`) + "/b/", "a", ""},
		{"s/" + many("[[:") + "/b/", "a", ""},
		{`s/\(\(a\{1000\}\)\{1000\}\)\{1000\}/b/`, "a", ""},
	} {
		start := time.Now()
		got, errs, status := sed(context.Background(), tc.in, tc.script)
		if got != tc.want || (status == 0) != (errs == "") {
			t.Errorf("%.20s: status %d, output %.20q, errors %.200q", tc.script, status, got, errs)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%.20s took %v", tc.script, d)
		}
	}
}

// No script and input make sed panic or hang, or give Go a pattern that it
// finds wrong for more than its size.
func FuzzSed(f *testing.F) {
	for _, script := range []string{
		"", "p;d;q;=", "1,$!p", "/a/,/b/I{s//x/2gp;}", `\,a\,b,d`, `s/\(a*\)\|^b$/\1&\n\&/g`, `y/a\/b/\n\\c/`,
		`s/[^]a-c[:alpha:]\n-]\{1,3\}/x/g`, "s/(a+|b?)*{2,}/x/3", "#n\n{{p};}", "s|a\\|b|\\|\\\n|", "s/x*/&&/g",
	} {
		f.Add(script, "abc\n\xff\né b\na", false)
		f.Add(script, "\n\nb", true)
	}
	f.Fuzz(func(t *testing.T, script, input string, extended bool) {
		if len(script) > 60 || len(input) > 200 {
			return // enough of s/.*/&&/ fill any memory
		}
		args := []string{"-e", script}
		if extended {
			args = append(args, "-E")
		}
		start := time.Now()
		_, errs, status := sed(context.Background(), input, args...)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q of %q took %v", script, input, d)
		}
		if status != 0 && errs == "" || status == 0 && errs != "" {
			t.Errorf("%q of %q: status %d, errors %q", script, input, status, errs)
		}
		for _, wrong := range []string{"invalid", "missing arg", "missing clo", "unexpected )", "trailing"} {
			if strings.Contains(errs, ": "+wrong) && !strings.Contains(errs, "invalid repeat count") {
				t.Errorf("%q: %s", script, errs)
			}
		}
	})
}

// Random scripts do what the sed programs in SMSH_SED, a list as in PATH, do
// with them. It is run by hand:
//
//	SMSH_SED=/usr/bin/sed:/opt/homebrew/bin/gsed go test -run TestSedCompare -v ./shell
//
// A result that one of the programs shares is right. The rest have to be
// looked at one by one.
func TestSedCompare(t *testing.T) {
	seds := filepath.SplitList(os.Getenv("SMSH_SED"))
	if len(seds) == 0 {
		t.Skip("SMSH_SED is not set")
	}
	const n = 5000
	seed := time.Now().UnixNano()
	r := &sedScripts{Rand: rand.New(rand.NewSource(seed))}
	failed, differ := 0, 0
	same := make([]int, len(seds))
	for i := 0; i < n; i++ {
		args, input := r.args(), r.input()
		out, errs, status := sed(context.Background(), input, args...)
		report := fmt.Sprintf("sed %q of %q\n%q %s", args, input, out, errs)
		ok := false
		for i, name := range seds {
			// GNU sed can take forever over nested repetitions.
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Env = []string{"LC_ALL=en_US.UTF-8"}
			cmd.Stdin = strings.NewReader(input)
			var msg strings.Builder
			cmd.Stderr = &msg
			want, err := cmd.Output()
			cancel()
			switch {
			case !utf8.Valid(want): // it goes on inside a character after an empty match
				ok = true
			case (err == nil) == (status == 0) && (err != nil || out == string(want)):
				ok = true
				same[i]++
			}
			report += fmt.Sprintf("\n%q %s", want, msg.String())
		}
		if status != 0 {
			failed++
		}
		if !ok {
			if differ++; differ <= 20 {
				t.Error(report)
			}
		}
	}
	t.Logf("seed %d: %d scripts, %d fail, the same as %v: %v, as none: %d", seed, n, failed, seds, same, differ)
}

type sedScripts struct {
	*rand.Rand
	extended bool
	groups   int
}

func (r *sedScripts) pick(from ...string) string { return from[r.Intn(len(from))] }

func (r *sedScripts) input() string {
	var b strings.Builder
	for n := r.Intn(7); n > 0; n-- {
		for m := r.Intn(8); m > 0; m-- {
			b.WriteString(r.pick("a", "a", "a", "b", "b", "c", "*", "+", "{", ")", "|", "\\", "/", ".", "^", "$", "]", "-", "é", " ", "A", "1"))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (r *sedScripts) args() []string {
	r.extended = r.Intn(2) == 0
	var args []string
	if r.extended {
		args = append(args, r.pick("-E", "-r"))
	}
	if r.Intn(3) == 0 {
		args = append(args, "-n")
	}
	return append(args, r.commands(0))
}

func (r *sedScripts) commands(depth int) string {
	var b strings.Builder
	for n := 1 + r.Intn(3); n > 0; n-- {
		b.WriteString(r.command(depth))
		b.WriteString(r.pick(";", "\n", " ; ", ";;"))
	}
	return b.String()
}

func (r *sedScripts) command(depth int) string {
	addr := ""
	switch r.Intn(4) {
	case 0:
		addr = r.address()
	case 1:
		first := r.address()
		for depth > 0 && first[0] != '/' {
			// With "4{2,5p;}" GNU sed prints line 4, though it is not the
			// first of the range. POSIX and macOS want that.
			first = r.address()
		}
		addr = first + r.pick(",", ",", " , ") + r.address()
	}
	if r.Intn(5) == 0 {
		addr += r.pick("!", " !", "! ")
	}
	switch r.Intn(12) {
	case 0:
		return addr + "d"
	case 1, 2:
		return addr + "p"
	case 3:
		if strings.Contains(addr, ",") {
			return addr + "p"
		}
		return addr + r.pick("q", "=")
	case 4:
		return addr + r.pick("y/ab/bc/", `y,a\,/,xyz,`, `y/a\\/\/\n/`, "y/é/a/", `y/ /\n/`)
	case 5, 6:
		if depth < 3 {
			return addr + "{" + r.pick("", " ", "\n") + r.commands(depth+1) + "}"
		}
	}
	return addr + r.substitution()
}

func (r *sedScripts) address() string {
	switch r.Intn(4) {
	case 0, 1:
		return r.pick("1", "2", "3", "4", "5", "$")
	}
	return "/" + r.pattern() + "/" + r.pick("", "", "", "I")
}

func (r *sedScripts) substitution() string {
	pat := r.pattern()
	groups := r.groups
	var b strings.Builder
	for n := r.Intn(4); n > 0; n-- {
		p := r.pick("&", "x", "[", "]", `\&`, `\n`, "\\\n", `\/`, `\\`, "é", `\1`, `\2`)
		if p == `\1` && groups < 1 || p == `\2` && groups < 2 {
			p = "-"
		}
		b.WriteString(p)
	}
	flags := r.pick("", "", "g", "g", "p", "gp", "2", "3p", "I", "gI", "2g")
	return "s/" + pat + "/" + b.String() + "/" + flags
}

func (r *sedScripts) pattern() string {
	r.groups = 0
	return r.expr(0)
}

func (r *sedScripts) expr(depth int) string {
	var b strings.Builder
	if r.Intn(6+20*depth) == 0 {
		b.WriteString("^")
	}
	for n := 1 + r.Intn(3); n > 0; n-- {
		b.WriteString(r.atom(depth))
		b.WriteString(r.repetition())
		if r.Intn(6) == 0 {
			b.WriteString(r.special("|") + r.atom(depth))
		}
	}
	if r.Intn(6+20*depth) == 0 {
		b.WriteString("$")
	}
	return b.String()
}

// special returns the operator c.
func (r *sedScripts) special(c string) string {
	if r.extended {
		return c
	}
	return `\` + c
}

func (r *sedScripts) repetition() string {
	switch r.Intn(8) {
	case 0, 1:
		return "*"
	case 2:
		end := r.special("}")
		return r.special("{") + r.pick("0", "1", "2", "0,1", "1,2", "1,", "0,") + end
	case 3:
		return r.special(r.pick("+", "?"))
	}
	return ""
}

func (r *sedScripts) atom(depth int) string {
	switch r.Intn(10) {
	case 0:
		return "."
	case 1, 2:
		return "[" + r.pick("", "", "^") + r.pick("a", "a-c", "b*", `\`, "[:alpha:]", "[:upper:]é", ".$", "[:digit:]-", "/", "[:punct:]", "b^", "]", "]a", `a\`) + "]"
	case 3, 4:
		if depth < 3 {
			r.groups++
			return r.special("(") + r.expr(depth+1) + r.special(")")
		}
	case 5:
		return r.pick(`\.`, `\*`, `\/`, `\\`, `\^`, `\$`, `\[`, `\]`, `\n`, `\-`)
	case 6:
		if r.extended {
			return r.pick(`\+`, `\|`, `\{`, `\)`, "]")
		}
		return r.pick("+", "|", "{", ")", "]", "?", "^", "$", "*")
	}
	return r.pick("a", "a", "a", "b", "b", "c", "é", " ", "A", "1")
}

// A file from Windows is the usual reason to write \r.
func TestSedCarriageReturn(t *testing.T) {
	sedTable(t, []sedTest{
		{`s/\r$//`, "a\r\nb\r\n", "a\nb\n"},
		{`-E s/\r+$//`, "a\r\r\n", "a\n"},
		{`s/$/\r/`, "a\nb\n", "a\r\nb\r\n"},
		{`s/[\r]/x/g`, "a\rr\\\n", "axr\\\n"},
		{`s/[^\r]/x/g`, "a\rr\n", "x\rx\n"},
		{`y/\r/x/`, "a\rr\n", "axr\n"},
		{`/\r/d`, "a\r\nr\n", "r\n"},
	})
}
