package shell

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func TestGrep(t *testing.T) {
	for _, tc := range []struct {
		src, in, want string
		status        int
	}{
		// -e
		{"grep -e a -e b", "a\nb\nc\n", "a\nb\n", 0},
		{"grep -e 'a,b'", "a\nb\na,b\n", "a,b\n", 0},
		{"grep -e ' a '", "a\n a \n", " a \n", 0},
		{"grep -e -x", "x\n-x\n", "-x\n", 0},
		{"grep -e-x", "x\n-x\n", "-x\n", 0},
		{"grep -- -x", "x\n-x\n", "-x\n", 0},
		{"grep -e ''", "a\n\n", "a\n\n", 0},
		{"grep ''", "", "", 1},
		{"grep -v -e a -e ''", "a\nb\n", "", 1},
		{"grep 'a\nb'", "a\nb\nc\n", "a\nb\n", 0},
		{"grep 'a\n'", "a\nb\n", "a\nb\n", 0}, // the second pattern is empty
		{"grep -F -e 'a.\n.b'", "a.\nab\n.b\n", "a.\n.b\n", 0},
		{"grep -F -i 'A.'", "a.\nab\n", "a.\n", 0},
		{"grep -i -e A -e '(b)'", "a\nB\nc\n", "a\nB\n", 0},
		{"grep -e '^a|b' -e 'c$'", "xa\nxb\ncx\nxc\n", "xb\nxc\n", 0},
		{"grep -e '(?i)a' -e b", "A\nB\n", "A\n", 0},
		{`grep -e '\Qa.' -e b`, "a.\nax\nb\n", "a.\nb\n", 0},
		{`grep -w '\Qa.'`, "a.\nax\n", "a.\n", 0},
		{"grep -e 'a)(b'", "ab\n", "grep: bad pattern: error parsing regexp: unexpected ): `a)(b`\n", 2},
		{"grep -e a -e 'a)(b'", "ab\n", "grep: bad pattern: error parsing regexp: unexpected ): `a)(b`\n", 2},
		{"grep", "", "grep: usage: grep [-EFHRchilnoqrvw] [-A n] [-B n] [-C n] pattern [file...], or -e pattern\n", 2},

		// -o
		{"grep -o 'a|ab'", "abxa\n", "ab\na\n", 0},
		{"grep -o -e a -e ab", "ab\n", "ab\n", 0},
		{"grep -o '<.*?>'", "<a><b>\n", "<a>\n<b>\n", 0}, // as in Go
		{"grep -o '(?U)<.*>'", "<a><b>\n", "<a>\n<b>\n", 0},
		{"grep -o '<.*>'", "<a><b>\n", "<a><b>\n", 0},
		{"grep -o ^a", "aaa\n", "a\n", 0},
		{"grep -on 'a*'", "baab\nb\na", "1:aa\n3:a\n", 0},
		{"grep -o 'x*'", "a\n", "", 0},
		{"grep -oi A", "aA\n", "a\nA\n", 0},
		{"grep -oc a", "aa\na\nb\n", "2\n", 0},
		{"grep -ov a", "a\nbc\n", "bc\n", 0},
		{"grep -oq a", "a\n", "", 0},
		{"grep -ol a", "a\n", "(standard input)\n", 0},
		{"grep -o .", "a\xffé\xc3", "a\n\xff\né\n\xc3\n", 0},

		// -w
		{"grep -w foo", "foo\nfoobar\n_foo\nfoo1\nfoo-\nxfoo foo\n", "foo\nfoo-\nxfoo foo\n", 0},
		{"grep -ow 'foo|foob|fooba'", "foobar foo fooba\n", "foo\nfooba\n", 0},
		{"grep -ow 'a.*'", "a-b_ ab-é\n", "a-b_ ab-é\n", 0},
		{"grep -ow 'a.*b'", "a-b-bc\n", "a-b\n", 0}, // a shorter one
		{"grep -w a", "éa\naé\n-a\na\xff\n\xffa\n", "-a\na\xff\n\xffa\n", 0},
		{"grep -ow -- '-a'", "x-a -a\n", "-a\n", 0}, // \b would find the first
		{"grep -ow -- 'a-?'", "a-\n", "a-\n", 0},
		{"grep -ow -- '-?a?'", "- a-\n", "-\na\n", 0},
		{`grep -ow '([ab]+|\b|)([ab]?|\b.)'`, "aa-\n", "aa-\n", 0}, // the - is part of the match
		{"grep -ow a", "a a a\n", "a\na\na\n", 0},
		{"grep -ow '^a'", "a a\n", "a\n", 0},
		{"grep -wv foo", "foo\nfoob\n", "foob\n", 0},
		{"grep -wn ''", "a\n\n a\na  b\n-\n", "2:\n3: a\n4:a  b\n5:-\n", 0},
		{"grep -wF a.", "a.\na.b\n", "a.\n", 0},
		{"grep -wi A", "a\nab\n", "a\n", 0},
		{"grep -w -e ab -e a", "abc a\nabc\n", "abc a\n", 0},

		// Names.
		{"grep -H a", "a\n", "(standard input):a\n", 0},
		{"grep -Hn a -", "a\n", "(standard input):1:a\n", 0},
		{"grep -Hc a", "a\n", "(standard input):1\n", 0},
		{"grep -l a", "a\n", "(standard input)\n", 0},
		{"grep -hH a - -", "a\n", "a\n", 0},
		{"grep -cl a", "b\n", "", 1},

		// Context.
		{"grep -A1 a", "a\nb\nc\nd\na\n", "a\nb\n--\na\n", 0},
		{"grep -nB1 a", "a\nb\nc\na\n", "1:a\n--\n3-c\n4:a\n", 0},
		{"grep -nC1 a", "a\nb\nc\na\nd\ne\n", "1:a\n2-b\n3-c\n4:a\n5-d\n", 0},
		{"grep -nHC 1 a", "b\na\n", "(standard input)-1-b\n(standard input):2:a\n", 0},
		{"grep -B 3 e", "a\nb\nc\nd\ne\n", "b\nc\nd\ne\n", 0},
		{"grep -B 3 e", "a\ne\nb\ne\n", "a\ne\nb\ne\n", 0},
		{"grep -C1 -A0 b", "a\nb\nc\n", "a\nb\n", 0},
		{"grep -A0 -C1 b", "a\nb\nc\n", "a\nb\n", 0},
		{"grep -C0 a", "a\nb\na\n", "a\na\n", 0},
		{"grep -A010 a", "a\n1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n", "a\n1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n", 0},
		{"grep -C 99999999999999999999 b", "a\nb\nc\n", "a\nb\nc\n", 0},
		{"grep -B 9223372036854775807 b", "a\nb\nc\n", "a\nb\n", 0},
		{"grep -vA1 a", "a\nb\na\na\n", "b\na\n", 0},
		{"grep -cC1 a", "b\na\n", "1\n", 0},
		{"grep -lC1 a", "b\na\n", "(standard input)\n", 0},
		{"grep -qC1 a", "b\na\n", "", 0},
		{"grep -onA1 a", "aa\nbb\n", "1:a\n1:a\n2-bb\n", 0},

		// What is not from a tree is text.
		{"grep a", "a\x00\nb\n", "a\x00\n", 0},
		{"grep -r a -", "a\x00\nb\n", "(standard input):a\x00\n", 0},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
	}
	for _, src := range []string{"grep -A x a", "grep -B -1 a", "grep -C '' a", "grep -A", "grep -e", "grep -x a", "grep -2 a"} {
		if got, status := runIn(t, src, "a\n"); !strings.HasPrefix(got, "grep: ") || status != 2 {
			t.Errorf("%s: status %d, output %q", src, status, got)
		}
	}
}

// grepTree makes a tree with a file of each kind in a new directory.
func grepTree(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	for name, text := range map[string]string{
		"f":       "a\nb\n",
		"t/b":     "x\na\ny\n",
		"t/a/z":   "a",
		"t/a/.h":  "a\n",
		"t/bin":   "a\n\x00a\n",
		"t/late":  strings.Repeat("b\n", grepHead) + "a\na\x00\na\n",
		"t/empty": "",
		"u/g":     "a\n",
	} {
		file := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(file), 0o777)
		if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range map[string]string{
		"lt": "t", "lf": "f", "t/lf": "../f", "t/lu": "../u", "t/a/up": "..", "u/dang": "nowhere",
	} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "t/fifo"), 0o666); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestGrepTree(t *testing.T) {
	dir := grepTree(t)
	inT := func(top string) string {
		return strings.ReplaceAll("T/a/.h:a\nT/a/z:a\nT/b:a\nBinary file T/bin matches\nT/late:a\nBinary file T/late matches\n", "T", top)
	}
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"grep -r a t", inT("t"), 0},
		{"grep -r a t/", inT("t"), 0},
		{"grep -r a ./t", inT("./t"), 0},
		{"grep -r a t//", inT("t/"), 0},
		{"grep -r a u/../t", inT("u/../t"), 0},
		{"grep -r a lt", inT("lt"), 0}, // a link named as an argument
		{"cd t; grep -r a", inT("."), 0},
		{"cd t; grep -r a <../f", inT("."), 0},
		{"grep -r a f u lf", "f:a\nu/g:a\nlf:a\n", 0},
		{"grep -rh a f u", "a\na\n", 0},
		{"grep -rl a t", "t/a/.h\nt/a/z\nt/b\nt/bin\nt/late\n", 0},
		{"grep -rc a t/a t/b t/bin", "t/a/.h:1\nt/a/z:1\nt/b:1\nt/bin:2\n", 0},
		{"grep -rq a t", "", 0},
		{"grep -rq nothere t", "", 1},
		{"grep -r nothere t", "", 1},
		{"grep -rn -C1 a t/a t/b", "t/a/.h:1:a\n--\nt/a/z:1:a\n--\nt/b-1-x\nt/b:2:a\nt/b-3-y\n", 0},
		{"grep -ro a t/bin", "Binary file t/bin matches\n", 0},
		{"grep -rv x t/bin", "Binary file t/bin matches\n", 0},
		{"grep -r a nope u", "grep: nope: no such file or directory\nu/g:a\n", 2},
		{"grep -rq a u nope", "", 0}, // it has stopped by then
		{"grep a t f", "grep: t: is a directory\nf:a\n", 2},
		{"grep a t/bin", "a\n\x00a\n", 0},

		{"grep -R a t/a", "t/a/.h:a\ngrep: t/a/up/a: warning: recursive directory loop\n" +
			"t/a/up/b:a\nBinary file t/a/up/bin matches\nt/a/up/late:a\nBinary file t/a/up/late matches\n" +
			"t/a/up/lf:a\ngrep: t/a/up/lu/dang: no such file or directory\nt/a/up/lu/g:a\nt/a/z:a\n", 2},
		{"grep -R a u", "grep: u/dang: no such file or directory\nu/g:a\n", 2},
	} {
		if got, status := timedRun(t, dir, tc.src); got != tc.want || status != tc.status {
			t.Errorf("%s: status %d, want %d\n got %q\nwant %q", tc.src, status, tc.status, got, tc.want)
		}
	}
	// The loop is a warning, no more.
	os.Remove(filepath.Join(dir, "u/dang"))
	if _, status := timedRun(t, dir, "grep -R a t"); status != 0 {
		t.Errorf("with a loop: status %d", status)
	}
}

func TestGrepUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := grepTree(t)
	os.Chmod(filepath.Join(dir, "t/a"), 0)
	defer os.Chmod(filepath.Join(dir, "t/a"), 0o777)
	os.Chmod(filepath.Join(dir, "u/g"), 0)
	os.Remove(filepath.Join(dir, "t/late"))
	const want = "grep: t/a: permission denied\nt/b:a\nBinary file t/bin matches\ngrep: u/g: permission denied\n"
	if got, status := timedRun(t, dir, "grep -r a t u"); got != want || status != 2 {
		t.Errorf("status %d\n got %q\nwant %q", status, got, want)
	}
}

func TestGrepFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("a\nb"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("b\nc\n"), 0o666)
	for _, tc := range []struct{ src, want string }{
		{"grep -A1 b f g", "f:b\n--\ng:b\ng-c\n"},
		{"grep -B1 b f g", "f-a\nf:b\n--\ng:b\n"}, // nothing of f before the b of g
		{"grep -h b f g", "b\nb\n"},
		{"grep -H b f", "f:b\n"},
		{"grep -hn b f g", "2:b\n1:b\n"},
		{"grep -hc b f g", "1\n1\n"},
		{"grep b f - <g", "f:b\n(standard input):b\n"},
		{"grep -on b f g", "f:2:b\ng:1:b\n"},
		{"{ grep -q b f -; cat; } <g", "b\nc\n"}, // the match in f is enough
		{"{ grep -rq b -; cat; } <g", "c\n"},
		{"{ grep -A1 b; cat; } <g", "b\nc\n"},
		{"grep -r . | head -n 1", "./f:a\n"},
	} {
		if got, _ := timedRun(t, dir, tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
}

// grepWordRef gives the parts that "grep -ow" prints by trying, from each
// place, every end there is.
func grepWordRef(pat, line string) (parts []string, selected bool) {
	starts := []int{}
	for i := 0; i < len(line); {
		starts = append(starts, i)
		_, n := utf8.DecodeRuneInString(line[i:])
		i += n
	}
	starts = append(starts, len(line))
	word := regexp.MustCompile(`^[\pL\p{Nd}_]$`)
	last := len(starts) - 1
	isWord := func(i int) bool {
		return i >= 0 && i < last && word.MatchString(line[starts[i]:starts[i+1]])
	}
	for from := 0; from <= last; from++ {
		for to := last; to >= from; to-- {
			if isWord(from-1) || isWord(to) {
				continue
			}
			re := regexp.MustCompile(fmt.Sprintf(`^(?s:.{%d})(?:%s)(?s:.{%d})$`, from, pat, last-to))
			if !re.MatchString(line) {
				continue
			}
			selected = true
			if from < to {
				parts = append(parts, line[starts[from]:starts[to]])
				from = to - 1
			}
			break
		}
	}
	return parts, selected
}

func TestGrepWordRandom(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	pick := func(from ...string) string { return from[rnd.Intn(len(from))] }
	var pattern func(depth int) string
	pattern = func(depth int) string {
		if depth == 0 {
			return pick("a", "b", ".", "-", "é", "_", "[ab]", "[^a]", " ", `\b`, "")
		}
		switch rnd.Intn(6) {
		case 0:
			return "(" + pattern(depth-1) + "|" + pattern(depth-1) + ")"
		case 1:
			return "(" + pattern(depth-1) + ")" + pick("*", "+", "?")
		case 2:
			return pick("^", "") + pattern(depth-1) + pick("$", "")
		}
		return pattern(depth-1) + pattern(depth-1)
	}
	for range 1000 {
		pat, line := pattern(rnd.Intn(4)), ""
		for range rnd.Intn(8) {
			line += pick("a", "b", "-", " ", "_", "é", "\xff", "1")
		}
		m, err := newGrepMatcher(&grepOpts{Word: true, Only: true, Patterns: grepPatterns{pat}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		m.each(line, func(part string) { got = append(got, part) })
		want, selected := grepWordRef(pat, line)
		if !slices.Equal(got, want) || m.match(line) != selected {
			t.Fatalf("%q in %q: selected %v, want %v\n got %q\nwant %q", pat, line, m.match(line), selected, got, want)
		}
	}
}

// A pattern goes through the parser and back, which must not change it.
func FuzzGrepPattern(f *testing.F) {
	for _, pat := range []string{"a|ab", `\Qa.b`, "(?i)k", "(?U)a+", "a*?", "^$", `\bfoo\B`, "[^a-c]{2,3}", "(?s).", "\x00", `\pL`, "(?m)^a$"} {
		f.Add(pat, "ab a.b K\xff foo\u00e9")
	}
	f.Fuzz(func(t *testing.T, pat, line string) {
		if strings.Contains(pat, "\n") {
			return
		}
		re, err := regexp.Compile(pat)
		m, err2 := newGrepMatcher(&grepOpts{Only: true, Patterns: grepPatterns{pat}})
		if (err == nil) != (err2 == nil) {
			t.Fatalf("%q: %v, but for Go %v", pat, err2, err)
		}
		if err != nil {
			return
		}
		if m.longest {
			re.Longest()
		}
		var got, want []string
		m.each(line, func(part string) { got = append(got, part) })
		for _, part := range re.FindAllString(line, -1) {
			if part != "" {
				want = append(want, part)
			}
		}
		if m.match(line) != re.MatchString(line) || !slices.Equal(got, want) {
			t.Errorf("%q in %q: got %q, want %q", pat, line, got, want)
		}
		// Whole words are matches with something around them.
		if w, err := newGrepMatcher(&grepOpts{Word: true, Only: true, Patterns: grepPatterns{pat}}); err == nil {
			w.each(line, func(part string) {
				if !w.match(line) || part == "" {
					t.Errorf("-w %q in %q: found %q", pat, line, part)
				}
			})
		}
	})
}

func TestLineBreaker(t *testing.T) {
	long := strings.Repeat("\x00", 2*grepLongest+5)
	in := "\x00a\n" + long + "\n" + long[:grepLongest] + "\nb"
	lines, binary := grepLines(strings.NewReader(in))
	var got []int
	for lines.next() {
		got = append(got, len(lines.line))
	}
	if want := []int{2, grepLongest, grepLongest, 5, grepLongest, 0, 1}; !binary || !slices.Equal(got, want) {
		t.Errorf("binary %v, lengths %d, want %d", binary, got, want)
	}
}

// Neither a huge number for -B nor a disk image takes much memory.
func TestGrepMemory(t *testing.T) {
	const size = 32 << 20
	dir := tempDir(t)
	image := filepath.Join(dir, "image")
	os.WriteFile(image, nil, 0o666)
	if err := os.Truncate(image, 512<<20); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	in := &heapReader{r: io.LimitReader(&repeater{text: strings.Repeat("x", 1023) + "\n"}, size), left: size}
	New().Run("grep -A 999999999999 -B 100 nothere", NewIO(in, io.Discard, io.Discard))
	if in.most > before.HeapAlloc+4<<20 {
		t.Errorf("-B 100: %d MB in use", (in.most-before.HeapAlloc)>>20)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sh := inDir(t, dir)
	sh.SetContext(ctx)
	done := make(chan int, 1)
	runtime.GC()
	go func() { done <- sh.Run("grep -r nothere .", NewIO(nil, io.Discard, io.Discard)) }()
	most := uint64(0)
	for {
		select {
		case <-done:
			if most > before.HeapAlloc+64<<20 {
				t.Errorf("the image: %d MB in use", (most-before.HeapAlloc)>>20)
			}
			return
		case <-time.After(5 * time.Millisecond):
			runtime.ReadMemStats(&after)
			if after.HeapAlloc > most {
				most = after.HeapAlloc
			}
		}
	}
}

// grepWriter is a function that takes what is written.
type grepWriter func([]byte) (int, error)

func (w grepWriter) Write(p []byte) (int, error) { return w(p) }

func TestGrepInterrupt(t *testing.T) {
	dir := tempDir(t)
	for i := range 200 {
		sub := filepath.Join(dir, fmt.Sprint(i))
		os.Mkdir(sub, 0o777)
		os.WriteFile(filepath.Join(sub, "f"), []byte("a\n"), 0o666)
	}
	for _, src := range []string{"grep -r a", "grep -R -C 2 a . .", "grep -r a *"} {
		sh := inDir(t, dir)
		var out, errs strings.Builder
		lines := 0
		w := grepWriter(func(p []byte) (int, error) {
			if lines++; lines == 3 {
				sh.Interrupt()
			}
			return out.Write(p)
		})
		status := sh.Run(src, NewIO(nil, w, &errs))
		if status != statusInterrupted || lines > 4 || errs.Len() > 0 {
			t.Errorf("%s: status %d after %d writes, errors %q", src, status, lines, errs.String())
		}
	}
}

// A file that is not there after a write error is not looked for.
func TestGrepTreeWriteError(t *testing.T) {
	dir := grepTree(t)
	var errs strings.Builder
	status := inDir(t, dir).Run("grep -r a t nope", NewIO(nil, &fullDisk{err: io.ErrClosedPipe}, &errs))
	if status != 2 || errs.Len() > 0 {
		t.Errorf("status %d, errors %q", status, errs.String())
	}
}
