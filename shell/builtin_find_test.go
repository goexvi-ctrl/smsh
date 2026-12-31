package shell

import (
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// findTree makes a small tree for find in a new directory.
func findTree(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	out := output(inDir(t, dir), `
mkdir -p d/sub/deep .hid
echo x >a.go; echo x >B.go; echo x >.dot; echo x >'d/two words'; echo x >d/sub/a.go; echo x >.hid/in
ln -s d link; ln -s nowhere broken`)
	if out != "" {
		t.Fatal(out)
	}
	return dir
}

func TestFind(t *testing.T) {
	dir := findTree(t)
	if err := syscall.Mkfifo(filepath.Join(dir, "d", "pipe"), 0o666); err != nil {
		t.Fatal(err)
	}
	const all = ". ./.dot ./.hid ./.hid/in ./B.go ./a.go ./broken " +
		"./d ./d/pipe ./d/sub ./d/sub/a.go ./d/sub/deep ./d/two words ./link"
	for _, tc := range []struct {
		src, want string // with a blank for each newline
		status    int
	}{
		{"find", all, 0},
		{"find .", all, 0},
		{"find -- .", all, 0},
		{"find . -print", all, 0},
		{"find -name '*.go'", "./B.go ./a.go ./d/sub/a.go", 0},
		{"find d", "d d/pipe d/sub d/sub/a.go d/sub/deep d/two words", 0},
		{"find d/ -maxdepth 1", "d/ d/pipe d/sub d/two words", 0},
		{"find d//sub", "d//sub d//sub/a.go d//sub/deep", 0},
		{"find a.go d/sub a.go", "a.go d/sub d/sub/a.go d/sub/deep a.go", 0},

		{"find . -name '*dot'", "./.dot", 0},
		{"find . -name '?dot'", "./.dot", 0},
		{"find . -name '[aB].go'", "./B.go ./a.go ./d/sub/a.go", 0},
		{"find . -name '[!a].go'", "./B.go", 0},
		{"find . -name 'A.GO'", "", 0},
		{"find . -iname 'A.GO'", "./a.go ./d/sub/a.go", 0},
		{"find . -iname '[a-b].Go'", "./B.go ./a.go ./d/sub/a.go", 0},
		{"find . -name .", ".", 0},
		{"find d/ -name d", "d/", 0},
		{"find . -name d/sub", "", 0},
		{"find / -maxdepth 0 -name /", "/", 0},
		{"find . -path './d/*a*'", "./d/sub/a.go", 0},
		{"find . -path '*/sub'", "./d/sub", 0},
		{"find . -path d", "", 0},

		{"find d -type d", "d d/sub d/sub/deep", 0},
		{"find d -type f", "d/sub/a.go d/two words", 0},
		{"find . -type l", "./broken ./link", 0},
		{"find . -type p", "./d/pipe", 0},
		{"find /dev/null -type c", "/dev/null", 0},
		{"find /dev/null -type b", "", 0},

		{"find link", "link", 0},
		{"find link -type l", "link", 0},
		{"find link/ -type d", "link/ link/sub link/sub/deep", 0},
		{"find link/..  -maxdepth 1 -type f", "link/../.dot link/../B.go link/../a.go", 0},
		{"find broken", "broken", 0},

		{"find . -maxdepth 0", ".", 0},
		{"find d -maxdepth 1", "d d/pipe d/sub d/two words", 0},
		{"find d -mindepth 1 -maxdepth 1 -type d", "d/sub", 0},
		{"find d -type d -mindepth 2", "d/sub/deep", 0},
		{"find d -name nope -o -maxdepth 0", "d", 0},
		{"find d -mindepth 9", "", 0},
		{"find d -mindepth 2 -name sub -prune -o -print", "d/sub/a.go d/sub/deep", 0},

		{"find . -name '.?*' -prune -o -type f -print", "./B.go ./a.go ./d/sub/a.go ./d/two words", 0},
		{"find . -prune", ".", 0},
		{"find . -name sub -prune", "./d/sub", 0},
		{"find . ! -name . -prune -type d", "./.hid ./d", 0},

		{"find d ! -type d", "d/pipe d/sub/a.go d/two words", 0},
		{"find d -not -type d", "d/pipe d/sub/a.go d/two words", 0},
		{"find d ! ! -name sub", "d/sub", 0},
		{"find d -name a.go -o -name sub", "d/sub d/sub/a.go", 0},
		{"find d -name a.go -or -name sub -print", "d/sub", 0},
		{`find d \( -name a.go -o -name sub \) -print`, "d/sub d/sub/a.go", 0},
		{"find d -name sub -a -type f -o -name pipe", "d/pipe", 0},
		{`find d -name sub -and \( -type f -o -name pipe \)`, "", 0},
		{`find d ! \( -type d -o -type f \)`, "d/pipe", 0},
		{"find d ! -type d -type f", "d/sub/a.go d/two words", 0},
		{"find d -name pipe -print -print", "d/pipe d/pipe", 0},
		{"find d -maxdepth 0 -print -o -print", "d", 0},

		{"find nope", "find: nope: no such file or directory", 1},
		{"find nope d/sub/deep a.go", "find: nope: no such file or directory d/sub/deep a.go", 1},
		{"find ''", "find: : no such file or directory", 1},
		{"find a.go/", "find: a.go/: not a directory", 1},

		{"find d -print -nope", "find: -nope: unknown test or action", 1},
		{"find -L d", "find: -L: unknown test or action", 1},
		{"find d -name", "find: -name: an argument is missing", 1},
		{"find d -print d", "find: d: a path must come before the expression", 1},
		{"find d -type x", "find: -type: x: the type must be one of f d l p s b c", 1},
		{"find d -type f,d", "find: -type: f,d: the type must be one of f d l p s b c", 1},
		{"find d -name '[[:upper:]]*'", "", 0},
		{"find d -name '[[.a.]]*'", "find: -name: [[.a.]]*: [.a.] is not supported", 1},
		{"find d -name '[[:odd:]]*'", "find: -name: [[:odd:]]*: [:odd:] is not supported", 1},
		{"find d -newer nope", "find: -newer: nope: no such file or directory", 1},
		{"find d -maxdepth -1", "find: -maxdepth: -1: not a number that can be used here", 1},
		{"find d -size 1x", "find: -size: 1x: not a number that can be used here", 1},
		{"find d -size k", "find: -size: k: not a number that can be used here", 1},
		{"find d -size +-1", "find: -size: +-1: not a number that can be used here", 1},
		{"find d -size ''", "find: -size: : not a number that can be used here", 1},
		{"find d -size 9999999999G", "find: -size: 9999999999G: the number is too large", 1},
		{"find d -mtime 99999999999999999999", "find: -mtime: 99999999999999999999: the number is too large", 1},
		{"find d -mtime 1h", "find: -mtime: 1h: not a number that can be used here", 1},
		{"find d !", "find: an expression is missing at the end", 1},
		{"find d -print -o", "find: an expression is missing at the end", 1},
		{"find d -o -print", "find: -o: an expression is missing before it", 1},
		{"find d -print -a -o -print", "find: -o: an expression is missing before it", 1},
		{`find d \( \)`, "find: ): an expression is missing before it", 1},
		{`find d \( -print`, "find: (: the ) is missing", 1},
		{`find d -print \)`, "find: ): there is no ( before it", 1},
		{`find \) d`, "find: ): an expression is missing before it", 1},
	} {
		sh := inDir(t, dir)
		got := strings.ReplaceAll(strings.TrimSuffix(output(sh, tc.src), "\n"), "\n", " ")
		if got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, sh.Status(), tc.want, tc.status)
		}
	}
	if got, want := output(inDir(t, dir), "find d/sub -print0"), "d/sub\x00d/sub/a.go\x00d/sub/deep\x00"; got != want {
		t.Errorf("-print0: %q", got)
	}
	for _, name := range []string{"-exec", "-execdir", "-ok", "-delete"} {
		want := "find: " + name + ": not supported; use \"find ... -print0 | xargs -0 cmd\"\n"
		if got := output(inDir(t, dir), "find d -print "+name+" rm {} ';'"); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	var out strings.Builder
	biFind(New(), NewIO(nil, &out, &out), strings.Split(strings.Repeat("(", 1e6), ""))
	if out.String() != "find: (: nested too deeply\n" {
		t.Errorf("many parentheses: %.200q", out.String())
	}
}

func TestFindSocket(t *testing.T) {
	// The name of a socket must be short.
	dir, err := os.MkdirTemp("/tmp", "smsh")
	if err != nil {
		t.Skip(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	if got := output(inDir(t, dir), "find . -type s"); got != "./s\n" {
		t.Errorf("got %q", got)
	}
}

func TestFindSizeAndTime(t *testing.T) {
	dir := tempDir(t)
	now := time.Now()
	const day = 24 * time.Hour
	for name, f := range map[string]struct {
		size int64
		age  time.Duration
	}{
		"s0": {0, 0}, "s1": {1, day - time.Hour}, "s512": {512, day + time.Hour},
		"s513": {513, 2*day - time.Hour}, "s1024": {1024, 2*day + time.Hour},
		"s1025": {1025, 400 * day}, "sM": {1 << 20, -time.Hour}, "sN": {1<<20 + 1, -2*day - time.Hour},
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o666); err != nil {
			t.Fatal(err)
		}
		os.Truncate(path, f.size)
		os.Chtimes(path, now, now.Add(-f.age))
	}
	if err := os.Symlink("s1024", filepath.Join(dir, "ref")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, want string }{
		{"-size 0", "s0"},
		{"-size 1", "s1 s512"},
		{"-size 2", "s1024 s513"},
		{"-size -2", "s0 s1 s512"},
		{"-size +2", "s1025 sM sN"},
		{"-size 512c", "s512"},
		{"-size +512c -size -1025c", "s1024 s513"},
		{"-size 1k", "s1024"},
		{"-size -1k", "s0 s1 s512 s513"},
		{"-size +1k", "s1025 sM sN"},
		{"-size 1M", "sM"},
		{"-size -1M", "s0 s1 s1024 s1025 s512 s513"},
		{"-size +1M", "sN"},
		{"-size -1G", "s0 s1 s1024 s1025 s512 s513 sM sN"},
		{"-size +1G", ""},
		{"-mtime 0", "s0 s1 sM"},
		{"-mtime 1", "s512 s513"},
		{"-mtime +1", "s1024 s1025"},
		{"-mtime -1", "s0 s1 sM sN"},
		{"-mtime -2 ! -size +1k", "s0 s1 s512 s513"},
		{"-mtime -0", "sN"},
		{"-newer s1024", "s0 s1 s512 s513 sM sN"},
		{"-newer ref", "s0 s1 s512 s513 sM sN"},
		{"! -newer s1024", "s1024 s1025"},
	} {
		src := "find . -type f " + tc.args + " | tr '\\n' ' '"
		got := strings.TrimSpace(strings.ReplaceAll(output(inDir(t, dir), src), "./", ""))
		if got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.args, got, tc.want)
		}
	}
}

// randomExpr returns the arguments of an expression, how tightly its outermost
// operator binds (0 for -o, 1 for -a, 2 for the rest), and what it means:
// whether it holds for a name, printing to out what the expression prints.
func randomExpr(r *rand.Rand, depth int) (args []string, binds int, eval func(name string, out *[]string) bool) {
	inner := func(min int) ([]string, func(string, *[]string) bool) {
		args, binds, eval := randomExpr(r, depth-1)
		if binds < min || r.Intn(8) == 0 {
			args = append(append([]string{"("}, args...), ")")
		}
		return args, eval
	}
	op := r.Intn(8)
	if depth == 0 {
		op = 7
	}
	switch op {
	case 0, 1, 2, 3, 4:
		or := op < 2
		binds = 1
		word := []string{"-a", "-and", "", ""}[r.Intn(4)]
		if or {
			binds, word = 0, []string{"-o", "-or"}[r.Intn(2)]
		}
		a, ea := inner(binds)
		b, eb := inner(binds)
		args = append([]string{}, a...)
		if word != "" {
			args = append(args, word)
		}
		return append(args, b...), binds, func(name string, out *[]string) bool {
			if ea(name, out) == or {
				return or
			}
			return eb(name, out)
		}
	case 5:
		a, ea := inner(2)
		return append([]string{[]string{"!", "-not"}[r.Intn(2)]}, a...), 2,
			func(name string, out *[]string) bool { return !ea(name, out) }
	case 6:
		return []string{"-print"}, 2, func(name string, out *[]string) bool {
			*out = append(*out, name)
			return true
		}
	}
	letter := string("abc"[r.Intn(3)])
	return []string{"-name", "*" + letter + "*"}, 2,
		func(name string, _ *[]string) bool { return strings.Contains(name, letter) }
}

func TestFindRandomExpressions(t *testing.T) {
	dir := tempDir(t)
	names := []string{"a", "ab", "abc", "ac", "b", "bc", "c", "x"}
	for _, name := range names {
		os.WriteFile(filepath.Join(dir, name), nil, 0o666)
	}
	sh := inDir(t, dir)
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 5000; i++ {
		args, _, eval := randomExpr(r, 1+r.Intn(5))
		acts := strings.Contains(" "+strings.Join(args, " ")+" ", " -print ")
		var want []string
		for _, name := range names {
			if eval(name, &want) && !acts {
				want = append(want, name)
			}
		}
		var out, errs strings.Builder
		all := append(append([]string{}, names...), args...)
		status := biFind(sh, NewIO(nil, &out, &errs), all)
		if got := strings.Fields(out.String()); strings.Join(got, " ") != strings.Join(want, " ") || status != 0 {
			t.Fatalf("%q: status %d, %s\n got %q\nwant %q", args, status, errs.String(), got, want)
		}
	}
}

func FuzzFind(f *testing.F) {
	f.Add("( -name a* -o ! -path */b ) -print")
	f.Add("-size +1k -mtime -1 -newer a -maxdepth 1 -prune")
	f.Add("! ( ) -type f -o -a -print0 -iname [[:x:]]")
	dir := f.TempDir()
	os.Mkdir(filepath.Join(dir, "a"), 0o777)
	os.WriteFile(filepath.Join(dir, "a", "b"), nil, 0o666)
	f.Fuzz(func(t *testing.T, expr string) {
		args := strings.Fields(expr)
		if len(args) > 0 && !startsFindExpr(args[0]) {
			return // another path, which may be missing or a large tree
		}
		sh := inDir(t, dir)
		var out, errs strings.Builder
		status := biFind(sh, NewIO(nil, &out, &errs), append([]string{"."}, args...))
		if (status == 0) != (errs.Len() == 0) || status != 0 && out.Len() > 0 {
			t.Errorf("%q: status %d, output %q, errors %q", expr, status, out.String(), errs.String())
		}
	})
}

// A directory that cannot be read is reported, and the walk goes on.
func TestFindUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := findTree(t)
	sub := filepath.Join(dir, "d", "sub")
	os.Chmod(sub, 0)
	defer os.Chmod(sub, 0o777)
	sh := inDir(t, dir)
	want := "d\nd/sub\nfind: d/sub: permission denied\nd/two words\na.go\n"
	if got := output(sh, "find d a.go"); got != want || sh.Status() != 1 {
		t.Errorf("got %q, status %d", got, sh.Status())
	}
	if got := output(sh, "find d -name sub -prune -o -print"); got != "d\nd/two words\n" || sh.Status() != 0 {
		t.Errorf("pruned: got %q, status %d", got, sh.Status())
	}
	// The names can be read, but nothing else about the files.
	os.Chmod(sub, 0o400)
	want = "find: d/sub/a.go: permission denied\nfind: d/sub/deep: permission denied\n"
	if got := output(sh, "find d ! -size -9999"); got != want || sh.Status() != 1 {
		t.Errorf("got %q, status %d", got, sh.Status())
	}
}

// Where a path gets longer than the system allows there is a message, and the
// walk goes on.
func TestFindDeep(t *testing.T) {
	dir := tempDir(t)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("d", 200)
	for i := 0; i < 30; i++ {
		if err := root.Mkdir(name, 0o777); err != nil {
			t.Fatal(err)
		}
		sub, err := root.OpenRoot(name)
		if err != nil {
			t.Fatal(err)
		}
		root.Close()
		root = sub
	}
	root.Close()
	os.WriteFile(filepath.Join(dir, "e"), nil, 0o666)
	sh := inDir(t, dir)
	lines := strings.Split(output(sh, "find ."), "\n")
	if n := len(lines); n < 5 || n > 30 || sh.Status() != 1 || lines[n-2] != "./e" ||
		!strings.HasSuffix(lines[n-3], "/"+name+": "+syscall.ENAMETOOLONG.Error()) {
		t.Errorf("%d lines, status %d, the last %q", n, sh.Status(), lines[max(0, n-3):])
	}
}

func TestFindStops(t *testing.T) {
	dir := findTree(t)
	for _, tc := range []struct{ src, want string }{
		{"find / | head -n 1", "/\n"},
		{"find / / / -print0 | head -n 0; echo z", "z\n"},
		{"find d | while read x; do echo $x; exit; done", "d\n"},
		{"find d -print -print | head -n 1; echo z", "d\nz\n"},
		{"find / 2>&1 | true; echo z", "z\n"},
	} {
		if got, _ := timedRun(t, dir, tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
	// It prints and reads nothing that would notice an interrupt.
	for _, src := range []string{
		"while :; do find / -name nope; done 2>/dev/null",
	} {
		if got, status := interruptRun(t, dir, src); got != "" || status != 130 {
			t.Errorf("%s: status %d, output %q", src, status, got)
		}
	}
	// No other file is looked at after an error in writing.
	disk := &fullDisk{room: 2, err: syscall.ENOSPC}
	var errs strings.Builder
	sh := inDir(t, dir)
	sh.Run("find d nope", NewIO(nil, disk, &errs))
	if want := "find: write error: no space left on device\n"; errs.String() != want || sh.Status() != 1 {
		t.Errorf("full disk: status %d, errors %q", sh.Status(), errs.String())
	}
}

func TestFindBytes(t *testing.T) {
	dir := tempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "a\xffb\nc"), nil, 0o666); err != nil {
		t.Skip("the file system wants UTF-8")
	}
	if got := output(inDir(t, dir), "find . -name 'a?b?c' -print0"); got != "./a\xffb\nc\x00" {
		t.Errorf("got %q", got)
	}
}
