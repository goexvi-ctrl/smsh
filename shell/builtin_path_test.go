package shell

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

func TestMktemp(t *testing.T) {
	const random = `[0-9A-Za-z]`
	for _, tc := range []struct{ args, want string }{
		{"", `T/tmp\.` + random + `{10}`},
		{"-d", `T/tmp\.` + random + `{10}`},
		{"-t foo", `T/foo\.` + random + `{10}`},
		{"-t foo.XX", `T/foo\.XX\.` + random + `{10}`},
		{"-t foo.XXXX", `T/foo\.` + random + `{4}`},
		{"-dt foo.XXXX", `T/foo\.` + random + `{4}`},
		{"XXX", random + `{3}`},
		{"aXbXXXXXX", `aXb` + random + `{6}`},
		{"-d ./sub/x.XXX", `\./sub/x\.` + random + `{3}`},
		{"'T/../é.XXXXX'", `T/\.\./é\.` + random + `{5}`},
	} {
		dir := tempDir(t)
		os.MkdirAll(filepath.Join(dir, "sub"), 0o777)
		os.MkdirAll(filepath.Join(dir, "T"), 0o777)
		sh := inDir(t, dir)
		sh.SetVar("TMPDIR", "T")
		out := output(sh, "mktemp "+tc.args)
		if sh.Status() != 0 || !regexp.MustCompile("^"+tc.want+"\n$").MatchString(out) {
			t.Errorf("mktemp %s: status %d, output %q", tc.args, sh.Status(), out)
			continue
		}
		fi, err := os.Lstat(dir + "/" + strings.TrimSuffix(out, "\n"))
		want := os.FileMode(0o600)
		if strings.HasPrefix(tc.args, "-d") {
			want = os.ModeDir | 0o700
		}
		if err != nil || fi.Mode() != want {
			t.Errorf("mktemp %s: %v, %v, want mode %v", tc.args, fi, err, want)
		}
	}
}

// TMPDIR is the variable of the shell, and /tmp takes its place.
func TestMktempDir(t *testing.T) {
	dir := tempDir(t)
	t.Setenv("TMPDIR", "/nowhere")
	for _, tc := range []struct{ set, want string }{
		{"TMPDIR=" + dir, dir + "/tmp."},
		{"TMPDIR=" + dir + "/", dir + "/tmp."},
		{"TMPDIR=", "/tmp/tmp."},
		{"unset TMPDIR", "/tmp/tmp."},
	} {
		sh := inDir(t, dir)
		name := strings.TrimSuffix(output(sh, tc.set+"; mktemp"), "\n")
		if !strings.HasPrefix(name, tc.want) || len(name) != len(tc.want)+10 {
			t.Errorf("%s: %q", tc.set, name)
			continue
		}
		if err := os.Remove(name); err != nil {
			t.Error(err)
		}
	}
}

func TestMktempErrors(t *testing.T) {
	const usage = "mktemp: usage: mktemp [-d] [-t prefix | template]\n"
	runFsTests(t, []fsTest{
		{"mktemp foo", "mktemp: foo: a template has to end in XXX\n", 1, ""},
		{"mktemp foo.XX", "mktemp: foo.XX: a template has to end in XXX\n", 1, ""},
		{"mktemp fooXXXX.txt", "mktemp: fooXXXX.txt: a template has to end in XXX\n", 1, ""},
		{"mktemp ''", "mktemp: : a template has to end in XXX\n", 1, ""},
		{"mktemp nope/XXX", "mktemp: nope/XXX: no such file or directory\n", 1, ""},
		{"TMPDIR=nope; mktemp", "mktemp: nope/tmp.XXXXXXXXXX: no such file or directory\n", 1, ""},
		{"TMPDIR=nope; mktemp -d", "mktemp: nope/tmp.XXXXXXXXXX: no such file or directory\n", 1, ""},
		{"mktemp a.XXX b.XXX", usage, 1, ""},
		{"mktemp -td a.XXX", usage, 1, ""},
		{"mktemp -u 2>/dev/null", "", 2, ""},
	})
	dir := tempDir(t)
	if name, err := inDir(t, dir).makeTemp(strings.Repeat("X", 5000), false); !errors.Is(err, syscall.ENAMETOOLONG) {
		t.Errorf("%d bytes, %v", len(name), err)
	}
}

// A name that is taken is not used, and what has it stays as it is.
func TestMktempClash(t *testing.T) {
	dir := tempDir(t)
	const n = 3000 // of the names there are, so that many will clash
	sh := inDir(t, dir)
	seen := map[string]bool{}
	for i := range n {
		name, err := sh.makeTemp("XXX", i%2 == 1)
		if err != nil {
			t.Fatal(err)
		}
		if seen[name] {
			t.Fatalf("%s twice", name)
		}
		seen[name] = true
	}
	if ents, err := os.ReadDir(dir); len(ents) != n || err != nil {
		t.Errorf("%d files, %v", len(ents), err)
	}
}

// If the name cannot be printed, nobody will ever remove the file.
func TestMktempNotPrinted(t *testing.T) {
	for _, cmd := range []string{"mktemp XXX", "mktemp -d XXX"} {
		dir := tempDir(t)
		var errs strings.Builder
		status := inDir(t, dir).Run(cmd, NewIO(nil, &fullDisk{err: errors.New("disk full")}, &errs))
		if status != 1 || errs.String() != "mktemp: write error: disk full\n" {
			t.Errorf("%s: status %d, errors %q", cmd, status, errs.String())
		}
		if left := tree(t, dir); left != "" {
			t.Errorf("%s left %s", cmd, left)
		}
	}
}

// linkDir returns a directory with links for realpath and readlink.
func linkDir(t *testing.T) string {
	dir := tempDir(t)
	sh := inDir(t, dir)
	if out := output(sh, `mkdir -p a/b c; echo x >a/f
		ln -s a/b l; ln -s ../f a/b/up; ln -s l/up two; ln -s c/new dangling; ln -s dangling dangling2
		ln -s loop2 loop; ln -s loop loop2; ln -s f/x a/bad; ln -s "$PWD/a" abs; ln -s no/where lost`); out != "" {
		t.Fatal(out)
	}
	return dir
}

func TestRealpath(t *testing.T) {
	dir := linkDir(t)
	const missing = "no such file or directory"
	for _, tc := range []struct{ name, want, full string }{ // full is for readlink -f
		{".", "", ""},
		{"a", "/a", "/a"},
		{"a/", "/a", "/a"},
		{"./a//b/../f", "/a/f", "/a/f"},
		{"l", "/a/b", "/a/b"},
		{"l/..", "/a", "/a"}, // not "."
		{"l/../..", "", ""},
		{"two", "/a/f", "/a/f"},
		{"abs/b/up", "/a/f", "/a/f"},
		{dir + "/l", "/a/b", "/a/b"},
		{"nope", missing, "/nope"},
		{"nope/", missing, "/nope"},
		{"l/nope", missing, "/a/b/nope"},
		{"l/../nope", missing, "/a/nope"},
		{"nope/x", missing, missing},
		{"nope/..", missing, missing},
		{"nope/.", missing, missing},
		{"dangling", missing, "/c/new"},
		{"dangling2", missing, "/c/new"},
		{"lost", missing, missing},
		{"''", missing, missing},
		{"loop", "too many levels of symbolic links", "too many levels of symbolic links"},
		{"loop/x", "too many levels of symbolic links", "too many levels of symbolic links"},
		{"a/f/", "not a directory", "not a directory"},
		{"a/f/..", "not a directory", "not a directory"},
		{"a/f/x", "not a directory", "not a directory"},
		{"a/bad", "not a directory", "not a directory"},
	} {
		for cmd, want := range map[string]string{"realpath": tc.want, "readlink -f": tc.full} {
			status := 0
			if want == "" || want[0] == '/' {
				want = dir + want + "\n"
			} else {
				name, _, _ := strings.Cut(cmd, " ")
				want = name + ": " + strings.Trim(tc.name, "'") + ": " + want + "\n"
				status = 1
			}
			sh := inDir(t, dir)
			if got := output(sh, cmd+" "+tc.name); got != want || sh.Status() != status {
				t.Errorf("%s %s: status %d, output %q, want %q", cmd, tc.name, sh.Status(), got, want)
			}
		}
	}

	sh := inDir(t, dir)
	want := dir + "\n"
	if got := output(sh, "realpath"); got != want {
		t.Errorf("realpath: %q, want %q", got, want)
	}
	want = dir + "/a\nrealpath: nope: no such file or directory\n" + dir + "/c\n"
	if got := output(sh, "realpath a nope c"); got != want || sh.Status() != 1 {
		t.Errorf("status %d, output %q, want %q", sh.Status(), got, want)
	}
	if got := output(sh, "cd a; realpath b"); got != dir+"/a/b\n" {
		t.Errorf("after cd: %q", got)
	}
	// Without a directory of its own the shell uses that of the process.
	t.Chdir(filepath.Join(dir, "l"))
	if got, _ := runIn(t, "realpath ../f; readlink -f new", ""); got != dir+"/a/f\n"+dir+"/a/b/new\n" {
		t.Errorf("in the directory of the process: %q", got)
	}
}

func TestReadlink(t *testing.T) {
	dir := linkDir(t)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"readlink l", "a/b\n", 0},
		{"readlink ./dangling loop", "c/new\nloop2\n", 0},
		{"readlink a", "", 1},
		{"readlink a/f nope ''", "", 1},
		{"readlink a l nope two", "a/b\nl/up\n", 1},
		{"readlink -n l", "a/b", 0},
		{"readlink -n l a two a", "a/b\nl/up", 1},
		{"readlink -nf nope", dir + "/nope", 0},
		{"readlink", "readlink: missing operand\n", 1},
		{"readlink -z l 2>/dev/null", "", 2},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d, output %q, want %q", tc.src, sh.Status(), got, tc.want)
		}
	}
}

func TestPathCommandsEndOfPipe(t *testing.T) {
	dir := linkDir(t)
	for _, tc := range []struct{ src, want string }{
		{"while :; do realpath a a; done | head -n 1", dir + "/a\n"},
		{"while :; do readlink l l; done | head -n 1", "a/b\n"},
		{"mktemp c/XXX | true; ls c", ""},
	} {
		if out, status := timedRun(t, dir, tc.src); out != tc.want || status != 0 {
			t.Errorf("%s: status %d, output %q, want %q", tc.src, status, out, tc.want)
		}
	}
}
