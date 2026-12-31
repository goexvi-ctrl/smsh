package shell

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// diffTimes matches the times in the header of the unified format.
var diffTimes = regexp.MustCompile(`(?m)^((?:---|\+\+\+) .*\t)\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{9} [-+]\d{4}$`)

func TestDiff(t *testing.T) {
	const files = `printf 'a\nb\nc\n' >abc; printf 'a\nB\nc\n' >upper; printf 'a\nc\n' >ac; printf 'a\nb\nc' >cut
		printf ' a\n\tb c\n\n' >sp; printf 'a\nbc\n\nd\n' >sq; printf 'x\0y' >bin; printf 'x\0z' >bin2; >empty; seq 9 >n9; `
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"diff abc abc", "", 0},
		{"cat abc >x; diff abc x; diff -u abc x; diff -q abc x", "", 0},
		{"diff abc upper", "2c2\n< b\n---\n> B\n", 1},
		{"diff abc ac", "2d1\n< b\n", 1},
		{"diff ac abc", "1a2\n> b\n", 1},
		{"diff empty abc", "0a1,3\n> a\n> b\n> c\n", 1},
		{"diff abc /dev/null", "1,3d0\n< a\n< b\n< c\n", 1},
		{"diff abc cut", "3c3\n< c\n---\n> c\n\\ No newline at end of file\n", 1},

		{"diff -u abc upper", "--- abc\tT\n+++ upper\tT\n@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n", 1},
		{"diff -u cut empty", "--- cut\tT\n+++ empty\tT\n@@ -1,3 +0,0 @@\n-a\n-b\n-c\n\\ No newline at end of file\n", 1},
		{"diff -U0 abc ac", "--- abc\tT\n+++ ac\tT\n@@ -2 +1,0 @@\n-b\n", 1},
		{"diff -u -U 1 empty ac", "--- empty\tT\n+++ ac\tT\n@@ -0,0 +1,2 @@\n+a\n+c\n", 1},
		// Hunks whose context meets are one.
		{"{ echo 0; seq 2 9; } | diff -U1 n9 -", "--- n9\tT\n+++ -\tT\n@@ -1,2 +1,2 @@\n-1\n+0\n 2\n", 1},
		{"{ echo 0; seq 2 3; echo x; seq 5 9; } | diff -U1 n9 -", "--- n9\tT\n+++ -\tT\n@@ -1,5 +1,5 @@\n-1\n+0\n 2\n 3\n-4\n+x\n 5\n", 1},
		{"{ echo 0; seq 2 4; echo x; seq 6 9; } | diff -U1 n9 -", "--- n9\tT\n+++ -\tT\n@@ -1,2 +1,2 @@\n-1\n+0\n 2\n@@ -4,3 +4,3 @@\n 4\n-5\n+x\n 6\n", 1},
		{"diff -U 2147483647 abc ac", "--- abc\tT\n+++ ac\tT\n@@ -1,3 +1,2 @@\n a\n-b\n c\n", 1},
		{"echo a >'t\tb'; diff -u 't\tb' empty", "--- \"t\\011b\"\tT\n+++ empty\tT\n@@ -1 +0,0 @@\n-a\n", 1},

		{"diff -q abc ac", "Files abc and ac differ\n", 1},
		{"diff -qi abc upper", "", 0},
		{"diff -qi abc ac", "Files abc and ac differ\n", 1},
		{"diff -i abc upper", "", 0},
		{"diff -w abc cut", "", 0},
		{"printf '\\303\\211\\n' >x; printf '\\303\\251\\n' | diff -i x -", "", 0}, // É and é
		{"printf '\\377\\n' >x; printf '\\376\\n' | diff -iq x -", "Files x and - differ\n", 1},
		{"diff -wu sp sq", "--- sp\tT\n+++ sq\tT\n@@ -1,3 +1,4 @@\n  a\n \tb c\n \n+d\n", 1},

		{"diff bin bin", "", 0},
		{"diff bin bin2", "Binary files bin and bin2 differ\n", 1},
		{"diff -u abc bin", "Binary files abc and bin differ\n", 1},
		{"diff -q bin bin2", "Files bin and bin2 differ\n", 1},
		{"cat /dev/zero | diff - abc", "Binary files - and abc differ\n", 1},

		{"diff - abc <upper", "2c2\n< B\n---\n> b\n", 1},
		{"diff abc - <abc", "", 0},
		{"diff - - <abc", "", 0},
		{"diff nope abc", "diff: nope: no such file or directory\n", 2},
		{"diff nope nor", "diff: nope: no such file or directory\ndiff: nor: no such file or directory\n", 2},
		{"diff abc", "diff: usage: diff [-iqruw] [-U lines] file1 file2\n", 2},
		{"diff -U x abc ac 2>/dev/null", "", 2},
		{"diff -U -1 abc ac 2>/dev/null", "", 2},
		{"diff -y abc ac 2>/dev/null", "", 2},

		{"mkdir d; echo a >d/abc; diff abc d; diff d abc", "2,3d1\n< b\n< c\n1a2,3\n> b\n> c\n", 1},
		{"mkdir d; diff abc d", "diff: d/abc: no such file or directory\n", 2},
		{"mkdir -p d/abc; diff abc d", "File abc is a regular file while file d/abc is a directory\n", 1},
		{"mkdir d; diff - d", "diff: cannot compare standard input with a directory\n", 2},
		{"echo a >fifo & diff fifo abc", "1a2,3\n> b\n> c\n", 1},
	} {
		dir := tempDir(t)
		if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o666); err != nil {
			t.Fatal(err)
		}
		got, status := timedRun(t, dir, files+tc.src)
		got = diffTimes.ReplaceAllString(got, "${1}T")
		if got != tc.want || status != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, status, tc.want, tc.status)
		}
	}
}

func TestDiffDirectories(t *testing.T) {
	const trees = `mkdir -p a/sub b/sub
		echo x >a/same; echo x >b/same; echo x >a/f; echo y >b/f; echo x >a/B; >b/c
		echo x >a/sub/f; echo y >b/sub/f; echo x >b/sub/g; `
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"diff a b", "Only in a: B\nOnly in b: c\ndiff a/f b/f\n1c1\n< x\n---\n> y\nCommon subdirectories: a/sub and b/sub\n", 1},
		{"diff -r -- a b/", "Only in a: B\nOnly in b/: c\ndiff -r a/f b/f\n1c1\n< x\n---\n> y\n" +
			"diff -r a/sub/f b/sub/f\n1c1\n< x\n---\n> y\nOnly in b/sub: g\n", 1},
		{"diff -r -U 0 a/sub b/sub", "diff -r -U 0 a/sub/f b/sub/f\n--- a/sub/f\tT\n+++ b/sub/f\tT\n@@ -1 +1 @@\n-x\n+y\nOnly in b/sub: g\n", 1},
		{"diff -rq a b", "Only in a: B\nOnly in b: c\nFiles a/f and b/f differ\nFiles a/sub/f and b/sub/f differ\nOnly in b/sub: g\n", 1},
		{"cp -r a c; diff -r a c; diff -r a a", "", 0},
		{"diff a c", "diff: c: no such file or directory\n", 2},
		{"mkdir -p p/x q; echo >q/x; diff -r p q", "File p/x is a directory while file q/x is a regular file\n", 1},
		{"mkdir p q; mv fifo p/x; echo >q/x; diff -r p q; diff -r q p", "File p/x is a named pipe while file q/x is a regular file\nFile q/x is a regular file while file p/x is a named pipe\n", 1},
		{"mkdir p q; ln -s /dev/zero p/x; echo >q/x; diff -r p q", "File p/x is a device while file q/x is a regular file\n", 1},
		{"mkdir p q; ln -s ../a/f p/x; echo x >q/x; diff -r p q", "", 0},
		// Trouble wins, but does not end the comparison.
		{"mkdir p q; ln -s no p/a; echo >q/a; echo >q/b; diff -r p q", "diff: p/a: no such file or directory\nOnly in q: b\n", 2},
		{"mkdir p q; echo x >p/a; echo y >q/a; echo >q/b; chmod 0 p/a; diff -r p q", "diff: p/a: permission denied\nOnly in q: b\n", 2},
		{"mkdir p q; echo >q/b; chmod 0 p; diff -r p q; x=$?; chmod 700 p; (exit $x)", "diff: p: permission denied\n", 2},
		// Links that lead in a circle.
		{"mkdir -p p/d q/d; ln -s .. p/d/up; ln -s .. q/d/up; diff -r p q", "diff: p/d/up: directory loop\ndiff: q/d/up: directory loop\n", 2},
		{"mkdir p q; ln -s l p/l; ln -s l q/l; diff -r p q 2>/dev/null", "", 2},
	} {
		if strings.Contains(tc.src, "chmod") && os.Getuid() == 0 {
			continue // root may read everything
		}
		dir := tempDir(t)
		if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o666); err != nil {
			t.Fatal(err)
		}
		got, status := timedRun(t, dir, trees+tc.src)
		got = diffTimes.ReplaceAllString(got, "${1}T")
		if got != tc.want || status != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, status, tc.want, tc.status)
		}
	}
}

// randomText has up to most lines of the words. The last may lack its newline.
func randomText(r *rand.Rand, most int, words []string) string {
	var b strings.Builder
	for n := r.Intn(most + 1); n > 0; n-- {
		b.WriteString(words[r.Intn(len(words))] + "\n")
	}
	if r.Intn(3) == 0 {
		return strings.TrimSuffix(b.String(), "\n")
	}
	return b.String()
}

func TestDiffStops(t *testing.T) {
	const loop = "while :; do echo y; done"
	dir := tempDir(t)
	r := rand.New(rand.NewSource(1))
	for _, name := range []string{"a", "b"} {
		text := strings.Repeat(randomText(r, 1000, []string{"x", "y"})+"\n", 3000)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, src := range []string{
		loop + " | diff - a",
		"diff a b",
		"diff -iw a b",
	} {
		start := time.Now()
		if out, status := interruptRun(t, dir, src+" >/dev/null"); status != 130 || out != "" {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s: stopped after %v", src, d)
		}
	}
	for _, tc := range []struct{ src, want string }{
		{"diff a /dev/null | head -n 1 >&2; echo $?", "1,"},
		{loop + " | diff -q - a", "Files - and a differ\n"},
		{"echo z >z; diff z a | { read x; echo $x; }", "1c1,"},
	} {
		if got, _ := timedRun(t, dir, tc.src); !strings.HasPrefix(got, tc.want) {
			t.Errorf("%s: got %q", tc.src, got)
		}
	}

	var errs strings.Builder
	sh := inDir(t, dir)
	status := sh.Run("diff a /dev/null", NewIO(nil, &fullDisk{room: 1000, err: syscall.ENOSPC}, &errs))
	if want := "diff: write error: no space left on device\n"; status != 2 || errs.String() != want {
		t.Errorf("full disk: status %d, %q", status, errs.String())
	}
}

// The patch command makes the second file from the first and the output, and
// the system's diff finds as many lines.
func TestDiffPatch(t *testing.T) {
	for _, tool := range []string{"patch", "diff"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	r := rand.New(rand.NewSource(1))
	dir := tempDir(t)
	vocabularies := [][]string{
		{"a", "b"},
		{"a", "b", "c", "", " ", "d d"},
		{"{", "}", "", "x", "y", "z", "--- a", "+++ b", "@@ -1 +1 @@", "1,2c3", "> q", "---", "\\ No", "\xff\xfe"},
	}
	for i := 0; i < 60; i++ {
		words := vocabularies[i%len(vocabularies)]
		a, b := randomText(r, 20, words), randomText(r, 20, words)
		if a == b {
			continue
		}
		os.WriteFile(filepath.Join(dir, "a"), []byte(a), 0o666)
		os.WriteFile(filepath.Join(dir, "b"), []byte(b), 0o666)
		for _, opt := range []string{"", "-u", "-U0", "-U1"} {
			var out strings.Builder
			if status := inDir(t, dir).Run("diff "+opt+" a b", NewIO(nil, &out, &out)); status != 1 {
				t.Errorf("diff %s of %q and %q: status %d", opt, a, b, status)
			}
			os.Remove(filepath.Join(dir, "new"))
			patch := exec.Command("patch", "-s", "-o", "new", "a")
			patch.Dir = dir
			patch.Stdin = strings.NewReader(out.String())
			msg, err := patch.CombinedOutput()
			got, _ := os.ReadFile(filepath.Join(dir, "new"))
			if err != nil || string(got) != b {
				t.Errorf("diff %s of %q and %q: patch made %q, %v %s\n%s", opt, a, b, got, err, msg, out.String())
			}
			if opt != "" {
				continue
			}
			theirs := exec.Command("diff", "a", "b")
			theirs.Dir = dir
			ref, _ := theirs.Output()
			changed := regexp.MustCompile("(?m)^[<>]")
			if n, want := len(changed.FindAllString(out.String(), -1)), len(changed.FindAll(ref, -1)); n != want {
				t.Errorf("diff of %q and %q: %d lines, not %d", a, b, n, want)
			}
		}
	}
}

// checkEdits applies edits to a, which has to give b, and returns how many
// lines they change.
func checkEdits(t *testing.T, a, b *diffText, fold diffFold, edits []diffEdit) int {
	t.Helper()
	i, j, changed := 0, 0, 0
	for n, e := range append(slices.Clone(edits), diffEdit{a.len(), a.len(), b.len(), b.len()}) {
		if e.a0-i != e.b0-j || e.a0 < i || e.a1 < e.a0 || e.b1 < e.b0 || n > 0 && n < len(edits) && e.a0 == i {
			t.Fatalf("%q, %q: bad edits %v", a.data, b.data, edits)
		}
		for ; i < e.a0; i, j = i+1, j+1 {
			if fold.key(a.line(i)) != fold.key(b.line(j)) {
				t.Fatalf("%q, %q: line %d is not %d in %v", a.data, b.data, i, j, edits)
			}
		}
		changed += e.a1 - i + e.b1 - j
		i, j = e.a1, e.b1
	}
	return changed
}

// leastChanged is the slow and simple way to count the lines that have to
// change.
func leastChanged(a, b *diffText, fold diffFold) int {
	above := make([]int, b.len()+1)
	for j := range above {
		above[j] = j
	}
	for i := 0; i < a.len(); i++ {
		row := []int{i + 1}
		for j := 0; j < b.len(); j++ {
			n := min(above[j+1], row[j]) + 1
			if fold.key(a.line(i)) == fold.key(b.line(j)) {
				n = above[j]
			}
			row = append(row, n)
		}
		above = row
	}
	return above[b.len()]
}

func checkDiff(t *testing.T, aText, bText string, fold diffFold) {
	t.Helper()
	a, b := newDiffText(aText), newDiffText(bText)
	edits, err := diffLines(context.Background(), a, b, fold)
	if err != nil {
		t.Fatal(err)
	}
	n := checkEdits(t, a, b, fold, edits)
	if a.len()*b.len() < 10000 {
		if want := leastChanged(a, b, fold); n != want {
			t.Errorf("%q, %q: %d lines changed, not %d", aText, bText, n, want)
		}
	}
	// Large texts, for which it gives up on the shortest, in small.
	for _, limit := range []int{1, 2, 5} {
		d := &differ{ctx: context.Background(), a: a, b: b, fold: fold, limit: limit}
		edits, _ := d.run()
		checkEdits(t, a, b, fold, edits)
	}
}

func TestDiffLines(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		words := []string{"a", "b", "A", " a", "", "c", "d", "e", "f"}[:2+r.Intn(8)]
		most := 1 + r.Intn(25)
		checkDiff(t, randomText(r, most, words), randomText(r, most, words), diffFold{i%3 == 1, i%5 == 1})
	}
}

// Where there is a choice, a block that was added or deleted is whole.
func TestDiffSlide(t *testing.T) {
	for _, tc := range []struct{ a, b, want string }{
		{"f { } - h { }", "f { } - g { } - h { }", "[{4 4 4 8}]"},
		{"f { } - h { } 1", "f { } - g { } - h { } 2", "[{4 4 4 8} {7 8 11 12}]"},
		{"a b a b", "a b", "[{2 4 2 2}]"},
		{"a x x x b", "c x x d", "[{0 1 0 1} {3 5 3 4}]"},
	} {
		text := func(s string) *diffText { return newDiffText(strings.ReplaceAll(s, " ", "\n") + "\n") }
		edits, _ := diffLines(context.Background(), text(tc.a), text(tc.b), diffFold{})
		if got := fmt.Sprint(edits); got != tc.want {
			t.Errorf("%s, %s: got %s, want %s", tc.a, tc.b, got, tc.want)
		}
	}
}

// Large texts that have little in common must not take forever.
func TestDiffLarge(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, kinds := range []int{2, 50, 100000} {
		var texts [2]*diffText
		for i := range texts {
			var b strings.Builder
			for n := 0; n < 50000; n++ {
				fmt.Fprintln(&b, r.Intn(kinds))
			}
			texts[i] = newDiffText(b.String())
		}
		start := time.Now()
		edits, _ := diffLines(context.Background(), texts[0], texts[1], diffFold{})
		checkEdits(t, texts[0], texts[1], diffFold{}, edits)
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%d kinds of lines: %v", kinds, d)
		}
	}
}

// Applying the edits to the first text gives the second.
func FuzzDiff(f *testing.F) {
	f.Add("a\nb\nc\n", "a\nc\nd", false, false)
	f.Add("", "\n", false, true)
	f.Add("A b\n\xff\n", "ab\n\xfe", true, true)
	f.Add("a\na\nb\na\n", "b\na\na\nb\nb", true, false)
	f.Fuzz(func(t *testing.T, a, b string, letters, space bool) {
		checkDiff(t, a, b, diffFold{letters, space})
	})
}
