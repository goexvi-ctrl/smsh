package shell

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tree lists what is below dir, with the contents of files and the targets of
// links.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		name, _ := filepath.Rel(dir, p)
		switch {
		case d.IsDir():
			fmt.Fprintf(&b, "%s/ ", name)
		case d.Type()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			fmt.Fprintf(&b, "%s->%s ", name, to)
		case d.Type().IsRegular():
			data, _ := os.ReadFile(p)
			fmt.Fprintf(&b, "%s=%s ", name, strings.TrimSpace(string(data)))
		default:
			fmt.Fprintf(&b, "%s? ", name)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
	return strings.TrimSpace(b.String())
}

type fsTest struct {
	src    string // run in an empty directory
	want   string // the output
	status int
	tree   string // what is there afterwards
}

func runFsTests(t *testing.T, tests []fsTest) {
	t.Helper()
	for _, tc := range tests {
		dir := tempDir(t)
		if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o666); err != nil {
			t.Fatal(err)
		}
		sh := inDir(t, dir)
		got := output(sh, tc.src)
		if got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, sh.Status(), tc.want, tc.status)
		}
		os.Remove(filepath.Join(dir, "fifo"))
		if got := tree(t, dir); got != tc.tree {
			t.Errorf("%s\n left %q\n want %q", tc.src, got, tc.tree)
		}
	}
}

func TestCpSameFile(t *testing.T) {
	runFsTests(t, []fsTest{
		{"echo x >a; cp a a", "cp: a and a are the same file\n", 1, "a=x"},
		{"echo x >a; cp a .", "cp: a and ./a are the same file\n", 1, "a=x"},
		{"echo x >a; ln -s a l; cp a l", "cp: a and l are the same file\n", 1, "a=x l->a"},
		{"echo x >a; ln -s a l; cp l a", "cp: l and a are the same file\n", 1, "a=x l->a"},
		{"echo x >a; ln a h; cp a h", "cp: a and h are the same file\n", 1, "a=x h=x"},
		{"echo x >a; ln -s a l; cp -r l a", "cp: l and a are the same file\n", 1, "a=x l->a"},
		{"echo x >a; ln -s a l; cp -r l l", "cp: l and l are the same file\n", 1, "a=x l->a"},
		// The other sources are copied.
		{"mkdir d; echo x >d/a; echo y >b; cp d/a b d", "cp: d/a and d/a are the same file\n", 1, "b=y d/ d/a=x d/b=y"},
		{"mkdir d; echo x >d/a; ln -s d e; cp d/a e", "cp: d/a and e/a are the same file\n", 1, "d/ d/a=x e->d"},
	})
}

func TestCp(t *testing.T) {
	runFsTests(t, []fsTest{
		{"echo long >a; echo x >b; cp b a", "", 0, "a=x b=x"},
		{"cp /dev/null x; echo y >y; cp y /dev/null", "", 0, "x= y=y"},
		{"mkdir a; cp a b", "cp: a: is a directory (use -r)\n", 1, "a/"},
		{"mkdir a d; echo x >a/f; ln -s a/f l; cp l d; cp nope d", "cp: nope: no such file or directory\n", 1, "a/ a/f=x d/ d/l=x l->a/f"},
		{"mkdir -p a/b; echo x >a/b/f; cp -r a c; cp -R a c", "", 0, "a/ a/b/ a/b/f=x c/ c/a/ c/a/b/ c/a/b/f=x c/b/ c/b/f=x"},
		{"mkdir a; echo x >a/f; cp -r a new/er/b", "", 0, "a/ a/f=x new/ new/er/ new/er/b/ new/er/b/f=x"},
		// "link/.." is the directory above that which the link leads to.
		{"mkdir -p a/b; echo x >a/f; ln -s a/b l; cp -r l/.. c", "", 0, "a/ a/b/ a/f=x c/ c/b/ c/f=x l->a/b"},
		{"mkdir -p a/b c; echo x >f; ln -s a/b l; cp f l/..", "", 0, "a/ a/b/ a/f=x c/ f=x l->a/b"},
		{"mkdir a b; echo x >a/f; cd a; cp -r . ../b", "", 0, "a/ a/f=x b/ b/f=x"},

		// Links stay links, but for an operand that ends in a slash.
		{"mkdir a; echo x >a/f; ln -s . a/loop; ln -s nowhere a/m; cp -r a b", "", 0,
			"a/ a/f=x a/loop->. a/m->nowhere b/ b/f=x b/loop->. b/m->nowhere"},
		{"mkdir a; echo x >a/f; ln -s a l; cp -r l b; cp -r l/ c", "", 0, "a/ a/f=x b->a c/ c/f=x l->a"},
		{"mkdir a; ln -s x a/l; cp -r a b; cp -r a/. b", "", 0, "a/ a/l->x b/ b/l->x"},
		{"mkdir a b; ln -s x a/l; echo y >b/l; cp -r a/. b", "", 0, "a/ a/l->x b/ b/l->x"},
		{"mkdir -p a b/l/k; ln -s x a/l; cp -r a/. b", "cp: b/l: is a directory\n", 1, "a/ a/l->x b/ b/l/ b/l/k/"},

		// An error does not keep the rest from being copied.
		{"mkdir a; for i in 1 2 3; do echo $i >a/$i; done; chmod 0 a/2; cp -r a b; chmod 600 a/2", "cp: a/2: permission denied\n", 0,
			"a/ a/1=1 a/2=2 a/3=3 b/ b/1=1 b/3=3"},
		{"mkdir a; echo x >a/z; mv fifo a; cp -r a b; echo $?; rm a/fifo", "cp: a/fifo: not copied: not a file, directory or symbolic link\n1\n", 0, "a/ a/z=x b/ b/z=x"},
		{"mkdir a b; echo x >a/fifo; echo x >a/z; mv fifo b; cp -r a/. b; echo $?; rm b/fifo", "cp: b/fifo: not written to: is a named pipe\n1\n", 0, "a/ a/fifo=x a/z=x b/ b/z=x"},
		{"mkdir a b; echo x >a/f; echo y >a/g; mkdir b/f; cp -r a/. b", "cp: b/f: is a directory\n", 1, "a/ a/f=x a/g=y b/ b/f/ b/g=y"},
		{"mkdir -p a/d b; echo x >a/f; echo y >b/d; cp -r a/. b", "cp: b/d: not a directory\n", 1, "a/ a/d/ a/f=x b/ b/d=y b/f=x"},
	})
}

func TestCpIntoItself(t *testing.T) {
	const into = "cannot copy a directory into itself\n"
	const q = "q/ q/d/ q/d/g=y q/f=x"
	setup := "mkdir -p q/d; echo x >q/f; echo y >q/d/g; "
	runFsTests(t, []fsTest{
		{setup + "cp -r q q/sub", "cp: q/sub: " + into, 1, q},
		{setup + "cp -r q q", "cp: q/q: " + into, 1, q},
		{setup + "cp -r q/. q", "cp: q: " + into, 1, q},
		{setup + "cp -r q q/new/er", "cp: q/new/er: " + into, 1, q},
		{setup + "cp -r q q/d", "cp: q/d/q: " + into, 1, q},
		{setup + "cd q; cp -r . backup", "cp: backup: " + into, 1, q},
		{setup + "cd q/d; cp -r .. backup", "cp: backup: " + into, 1, q},
		{setup + "ln -s q/d l; cp -r q l/new", "cp: l/new: " + into, 1, "l->q/d " + q},
		{setup + "ln -s q/d l; cp -r q l/../new", "cp: l/../new: " + into, 1, "l->q/d " + q},
		{setup + "ln -s q l; cp -r l/ q/new", "cp: q/new: " + into, 1, "l->q " + q},
		{setup + "cp -r q new/../q/new", "cp: new/../q/new: no such file or directory\n", 1, q},
		// Through a link in the destination.
		{setup + "mkdir b; ln -s ../q/d b/d; cp -r q/. b", "cp: b/d: " + into, 1, "b/ b/d->../q/d b/f=x " + q},
		// The name alone does not make it so, and the others are copied.
		{setup + "cp -r q q2", "", 0, q + " q2/ q2/d/ q2/d/g=y q2/f=x"},
		{setup + "echo z >z; mkdir q/e; cp -r q z q/e", "cp: q/e/q: " + into, 1, "q/ q/d/ q/d/g=y q/e/ q/e/z=z q/f=x z=z"},
	})

	// On a file system that takes both names for the same.
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, setup)
	if _, err := os.Stat(filepath.Join(dir, "Q")); err == nil {
		if got := output(sh, "cp -r q Q/sub"); got != "cp: Q/sub: "+into {
			t.Errorf("another case: %q", got)
		}
	}
}

// Two names in the source can be one in the copy. The second must neither
// replace the first nor be written through it.
func TestCopyFresh(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir a b; echo keep >f; echo new >a/L; ln -s ../f b/L; ln -s x a/M; echo y >b/M")
	c := &copier{s: sh, recursive: true}
	for _, name := range []string{"L", "M"} {
		err := c.copy("a/"+name, "b/"+name, true)
		if err == nil || err.Error() != "b/"+name+": file exists" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, want := tree(t, dir), "a/ a/L=new a/M->x b/ b/L->../f b/M=y f=keep"; got != want {
		t.Errorf("left %q, want %q", got, want)
	}
}

func modes(t *testing.T, dir string, names ...string) string {
	t.Helper()
	var b strings.Builder
	for _, name := range names {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
			continue
		}
		fmt.Fprintf(&b, "%s %v; ", name, fi.Mode())
	}
	return b.String()
}

func TestCpReadOnlyDir(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	got := output(sh, "mkdir -p a/b; echo x >a/b/f; chmod 400 a/b/f; chmod 500 a/b; chmod 555 a; cp -r a c")
	if want := "c dr-xr-xr-x; c/b dr-x------; c/b/f -r--------; "; got != "" || modes(t, dir, "c", "c/b", "c/b/f") != want {
		t.Errorf("%q, %s", got, modes(t, dir, "c", "c/b", "c/b/f"))
	}
	output(sh, "chmod 700 a a/b c c/b")
}

func TestLsBrokenLink(t *testing.T) {
	runFsTests(t, []fsTest{
		{"ln -s nowhere l; ls l; ls nope", "l\nls: nope: no such file or directory\n", 1, "l->nowhere"},
		{"ln -s l l; ls l", "l\n", 0, "l->l"},
		{"mkdir d; echo >d/f; ln -s d l; ls l", "f\n", 0, "d/ d/f= l->d"},
	})
	sh := inDir(t, tempDir(t))
	if got := output(sh, "ln -s nowhere l; ls -l l"); !strings.HasPrefix(got, "l") || !strings.HasSuffix(got, " l -> nowhere\n") {
		t.Errorf("ls -l: %q", got)
	}
}

func TestMv(t *testing.T) {
	runFsTests(t, []fsTest{
		{"echo x >a; mv a b", "", 0, "b=x"},
		{"echo x >a; mv a a", "", 0, "a=x"},
		{"mkdir a d; echo x >a/f; echo y >y; mv a nope y d", "mv: nope: no such file or directory\n", 1, "d/ d/a/ d/a/f=x d/y=y"},
		{"mkdir -p a d/a; echo x >a/f; mv a d", "", 0, "d/ d/a/ d/a/f=x"},
		{"mkdir -p a d/a/b; mv a d", "mv: a: directory not empty\n", 1, "a/ d/ d/a/ d/a/b/"},
		{"mkdir -p d/a; echo x >a; mv a d", "mv: a: is a directory\n", 1, "a=x d/ d/a/"},
		{"mkdir -p a/b c; echo x >f; ln -s a/b l; mv f l/..", "", 0, "a/ a/b/ a/f=x c/ l->a/b"},
		// The link is moved, never the directory it leads to.
		{"mkdir a; echo x >a/f; ln -s a l; mv l/ m", "", 0, "a/ a/f=x m->a"},
		{"mkdir a d; echo x >a/f; ln -s a l; mv l// d", "", 0, "a/ a/f=x d/ d/l->a"},
		{"mkdir a d; ln -s ../a d/l; mv d/*/ m", "", 0, "a/ d/ m->../a"},
		{"mkdir a; echo x >a/f; mv a/ b", "", 0, "b/ b/f=x"},
	})
}

func TestRmdirLink(t *testing.T) {
	runFsTests(t, []fsTest{
		{"mkdir a; ln -s a l; rmdir l", "rmdir: l: not a directory\n", 1, "a/ l->a"},
		{"mkdir a; ln -s a l; rmdir l/", "rmdir: l/: not a directory\n", 1, "a/ l->a"},
		{"mkdir a; ln -s a l; rmdir l//", "rmdir: l//: not a directory\n", 1, "a/ l->a"},
		{"mkdir -p a/b; ln -s a l; rmdir l/b a/", "", 0, "l->a"},
	})
}

// What mv does when rename fails with EXDEV. It works within a volume as well.
func TestMoveAcross(t *testing.T) {
	const a = "mkdir -p a/b; echo x >a/f; echo y >a/b/g; ln -s ../f a/b/l; ln -s nowhere a/m; "
	for _, tc := range []struct {
		setup, src, dst string
		err             string
		tree            string
	}{
		{"echo x >a", "a", "b", "", "b=x"},
		{"echo x >a; echo old >b", "a", "b", "", "b=x"},
		{"echo x >a; echo old >c; ln -s c b", "a", "b", "", "b=x c=old"},
		{"echo x >c; ln -s c a", "a", "b", "", "b->c c=x"},
		{a, "a", "c", "", "c/ c/b/ c/b/g=y c/b/l->../f c/f=x c/m->nowhere"},
		{a, "a/", "c/", "", "c/ c/b/ c/b/g=y c/b/l->../f c/f=x c/m->nowhere"},
		{a + "mkdir c", "a", "c", "", "c/ c/b/ c/b/g=y c/b/l->../f c/f=x c/m->nowhere"},

		{"mkdir -p a c/d", "a", "c", "c: directory not empty", "a/ c/ c/d/"},
		{"mkdir a; echo x >c", "a", "c", "c: not a directory", "a/ c=x"},
		{"mkdir c; echo x >a", "a", "c", "c: is a directory", "a=x c/"},
		{"echo x >a", "a", "no/b", "no/b: no such file or directory", "a=x"},
		{"echo x >a", "a", "b/", "b/: ", "a=x"},
		{"echo x >a", "a", "a", "a and a are the same file", "a=x"},
		{"echo x >a; ln a b", "a", "b", "a and b are the same file", "a=x b=x"},
		{"mkdir -p a/b", "a", "a/b/c", "a: cannot move a directory into itself", "a/ a/b/"},
		{"mkdir -p a/b", "a/.", "c", "a/.: invalid argument", "a/ a/b/"},
		{"mkdir -p a/b", "a/b/..", "c", "a/b/..: invalid argument", "a/ a/b/"},
		{"mkdir a; ln -s a l", "l/", "c", "l/: not a directory", "a/ l->a"},
		{"", "a", "c", "a: no such file or directory", ""},
	} {
		dir := tempDir(t)
		sh := inDir(t, dir)
		output(sh, tc.setup)
		err := sh.moveAcross(tc.src, tc.dst, func(err error) { t.Error(err) })
		if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.err)) {
			t.Errorf("%s; mv %s %s: %v, want %q", tc.setup, tc.src, tc.dst, err, tc.err)
		}
		if got := tree(t, dir); got != tc.tree {
			t.Errorf("%s; mv %s %s\n left %q\n want %q", tc.setup, tc.src, tc.dst, got, tc.tree)
		}
	}
}

// If the copy cannot be complete, everything stays as it was, and nothing
// temporary is left, not even a directory that may not be written to.
func TestMoveAcrossIncomplete(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir -p a/b c; echo x >a/b/f; echo x >a/y; chmod 500 a/b")
	defer output(sh, "chmod 700 a/b")
	syscall.Mkfifo(filepath.Join(dir, "a", "z"), 0o666)
	const want = "a/ a/b/ a/b/f=x a/y=x a/z? c/"
	err := sh.moveAcross("a", "c", nil)
	if err == nil || !strings.HasPrefix(err.Error(), "a/z: not copied") {
		t.Errorf("fifo: %v", err)
	}
	if got := tree(t, dir); got != want {
		t.Errorf("fifo: left %q", got)
	}
	os.Remove(filepath.Join(dir, "a", "z"))
	output(sh, "chmod 0 a/y")
	if err := sh.moveAcross("a", "c", nil); err == nil || err.Error() != "a/y: permission denied" {
		t.Errorf("unreadable: %v", err)
	}
	output(sh, "chmod 600 a/y")
	if got := tree(t, dir); got != "a/ a/b/ a/b/f=x a/y=x c/" {
		t.Errorf("unreadable: left %q", got)
	}
}

func TestMoveAcrossAttrs(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir -p a/b; echo x >a/b/f; echo x >a/s; chmod 460 a/b/f; chmod 777 a/s; chmod 750 a/b; chmod 577 a")
	when := time.Unix(1e9, 0)
	names := []string{"", "/b", "/b/f", "/s"}
	for _, n := range names {
		if err := os.Chtimes(filepath.Join(dir, "a"+n), when, when); err != nil {
			t.Fatal(err)
		}
	}
	// The mode of a, without write permission, keeps it from being removed.
	err := sh.moveAcross("a", "c", func(err error) { t.Error(err) })
	if err == nil || err.Error() != "a: copied, but not completely removed: permission denied" {
		t.Error(err)
	}
	defer output(sh, "chmod 700 a c")
	const want = "c dr-xrwxrwx; c/b drwxr-x---; c/b/f -r--rw----; c/s -rwxrwxrwx; "
	if got := modes(t, dir, "c", "c/b", "c/b/f", "c/s"); got != want {
		t.Errorf("modes %s", got)
	}
	for _, n := range names {
		if fi, err := os.Stat(filepath.Join(dir, "c"+n)); err != nil || !fi.ModTime().Equal(when) {
			t.Errorf("c%s: %v, %v", n, fi, err)
		}
	}
}

// An interrupt in the middle of a file ends the copy there and then. mv leaves
// the source and what was at the destination, and nothing else.
func TestInterruptCopy(t *testing.T) {
	setup := func() string {
		dir := tempDir(t)
		output(inDir(t, dir), "mkdir -p a/b; echo x >a/b/f; echo x >a/z; echo old >old")
		f, err := os.Create(filepath.Join(dir, "a", "big"))
		if err != nil {
			t.Fatal(err)
		}
		// Sparse, and more than can be copied before the interrupt.
		if err := f.Truncate(1 << 36); err != nil {
			t.Skip(err)
		}
		f.Close()
		return dir
	}
	dir := setup()
	if out, status := interruptRun(t, dir, "cp -r a c; echo no"); status != 130 || out != "" {
		t.Errorf("cp: status %d, output %q", status, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "c", "z")); err == nil {
		t.Error("cp went on after the interrupt")
	}

	dir = setup()
	sh := inDir(t, dir)
	end := sh.begin(sh.base)
	defer end()
	time.AfterFunc(50*time.Millisecond, func() { sh.Interrupt() })
	if err := sh.moveAcross("a/big", "old", nil); !interrupted(err) {
		t.Errorf("mv: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 {
		t.Errorf("mv left %v", ents)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "old")); string(data) != "old\n" {
		t.Errorf("mv left %q in the destination", data)
	}
	if fi, err := os.Stat(filepath.Join(dir, "a", "big")); err != nil || fi.Size() != 1<<36 {
		t.Errorf("mv: the source is %v, %v", fi, err)
	}
}

func TestLnForce(t *testing.T) {
	runFsTests(t, []fsTest{
		{"echo a >a; ln -f a a", "ln: a: a file cannot be replaced by a link to itself\n", 1, "a=a"},
		{"echo a >a; ln -sf a a", "ln: a: a file cannot be replaced by a link to itself\n", 1, "a=a"},
		{"echo a >a; ln -sf ./a ./a", "ln: ./a: a file cannot be replaced by a link to itself\n", 1, "a=a"},
		{"echo b >b; ln -f nofile b", "ln: no such file or directory\n", 1, "b=b"},
		{"mkdir d; echo b >b; ln -f d b 2>/dev/null", "", 1, "b=b d/"},
		{"mkdir -p d/e; ln -sf e d", "ln: d/e: is a directory\n", 1, "d/ d/e/"},
		{"echo a >a; echo b >b; ln -f a b; echo c >a", "", 0, "a=c b=c"},
		{"echo a >a; ln a b; ln -f a b", "", 0, "a=a b=a"},
		{"echo a >a; ln a b; ln -sf a b", "", 0, "a=a b->a"},
		{"echo a >a; echo b >b; ln -sf a b", "", 0, "a=a b->a"},
		{"ln -s x a; ln -sf y a", "", 0, "a->y"},
		{"ln -sf new a", "", 0, "a->new"},
		{"mkdir d; echo a >a; echo b >d/a; ln -f a d", "", 0, "a=a d/ d/a=a"},
		{"echo a >a; echo b >b; ln a b", "ln: file exists\n", 1, "a=a b=b"},
	})
}

func TestMvOtherSpelling(t *testing.T) {
	dir := tempDir(t)
	if err := os.Mkdir(filepath.Join(dir, "Photos"), 0o777); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "photos")); err != nil {
		t.Skip("here these are two names")
	}
	sh := inDir(t, dir)
	if got := output(sh, "mv Photos photos; echo $?; ls; mv photos/ PHOTOS; ls; mv PHOTOS PHOTOS 2>/dev/null; echo $?"); got != "0\nphotos\nPHOTOS\n1\n" {
		t.Errorf("got %q", got)
	}
}

func TestRmForce(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may remove everything")
	}
	runFsTests(t, []fsTest{
		{"rm -f none none/a", "", 0, ""},
		{"echo a >a; rm -f a/b a", "", 0, ""},
		{"mkdir d; echo a >d/a; chmod 555 d; rm -f d/a; echo $?; chmod 777 d", "rm: d/a: permission denied\n1\n", 0, "d/ d/a=a"},
		{"mkdir d; echo a >d/a; chmod 555 d; rm -rf d 2>/dev/null; echo $?; chmod 777 d", "1\n", 0, "d/ d/a=a"},
		{"mkdir d; rm -f d", "rm: d: is a directory\n", 1, "d/"},
	})
}

func TestNoOptions(t *testing.T) {
	runFsTests(t, []fsTest{
		{"mkdir ./-a b; rmdir -- -a b", "", 0, ""},
		{"echo a >a; chmod -- 600 a; ls -l a | cut -c 1-10", "-rw-------\n", 0, "a=a"},
		{"mkdir b; rmdir -p b 2>/dev/null", "", 2, "b/"},
		{"mkdir b; chmod -R 700 b 2>/dev/null", "", 2, "b/"},
	})
}
