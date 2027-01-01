package shell

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLs(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	out := output(sh, `
mkdir -p d/sub/deep d/.hid/in e .h
echo 1 >b; echo 22 >a; echo 1 >c; echo 333 >d/x; echo 1 >.dot
chmod 755 c
ln -s d ld; ln -s c lc; ln -s nowhere dead; ln -s loop loop; ln -s .. d/sub/up`)
	if out != "" {
		t.Fatal(out)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "p"), 0o666); err != nil {
		t.Fatal(err)
	}
	// a is the oldest file, b and c are the same age.
	for i, names := range []string{"a", "b c", "d/x", "d/sub/deep", "d/sub", "e", "d"} {
		at := time.Now().Add(time.Duration(i-10) * time.Hour)
		for _, name := range strings.Fields(names) {
			if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		src, want string // with a blank for each newline
		status    int
	}{
		{"ls", "a b c d dead e lc ld loop p", 0},
		{"ls -1", "a b c d dead e lc ld loop p", 0},
		{"ls -a", ".dot .h a b c d dead e lc ld loop p", 0},
		{"ls -r", "p loop ld lc e dead d c b a", 0},
		{"ls -F", "a b c* d/ dead@ e/ lc@ ld@ loop@ p|", 0},
		{"ls -d", ".", 0},
		{"ls -dF", "./", 0},
		{"ls e", "", 0},
		{"ls .h .dot", ".dot  .h:", 0},

		// Files come before directories, whatever the order.
		{"ls d c a", "a c  d: sub x", 0},
		{"ls -r a d c e", "c a  e:  d: x sub", 0},
		{"ls -t e d a b", "b a  d: sub x  e:", 0},
		{"ls -d d c a", "a c d", 0},
		{"ls a a", "a a", 0},
		{"ls nope d a", "ls: nope: no such file or directory a  d: sub x", 1},
		{"ls nope d", "ls: nope: no such file or directory d: sub x", 1},
		{"ls ''", "ls: : no such file or directory", 1},
		{"ls a/", "ls: a/: not a directory", 1},

		{"ls -t c b a", "b c a", 0},
		{"ls -tr c b a", "a c b", 0},
		{"ls -S c b a", "a b c", 0},
		{"ls -Sr c b a", "c b a", 0},
		{"ls -tS c b a", "a b c", 0},
		{"ls -S -r -t c b a", "a c b", 0},
		{"ls -St -- c b a", "b c a", 0},
		{"ls -h a", "a", 0},

		// A link is followed if it is an operand, and with neither -d nor -F.
		{"ls ld", "sub x", 0},
		{"ls ld a", "a  ld: sub x", 0},
		{"ls lc dead loop", "dead lc loop", 0},
		{"ls -d ld", "ld", 0},
		{"ls -F ld", "ld@", 0},
		{"ls -F ld/", "sub/ x", 0},
		{"ls ld/..", "a b c d dead e lc ld loop p", 0},
		{"ls dead/", "ls: dead/: no such file or directory", 1},

		{"ls -R d", "d: sub x  d/sub: deep up  d/sub/deep:", 0},
		{"ls -R d/", "d/: sub x  d/sub: deep up  d/sub/deep:", 0},
		{"ls -R ld", "ld: sub x  ld/sub: deep up  ld/sub/deep:", 0},
		{"ls -FR ld", "ld@", 0},
		{"ls -FR d/sub", "d/sub: deep/ up@  d/sub/deep:", 0},
		{"ls -aR d", "d: .hid sub x  d/.hid: in  d/.hid/in:  d/sub: deep up  d/sub/deep:", 0},
		{"ls -rR .", ".: p loop ld lc e dead d c b a  ./e:  ./d: x sub  ./d/sub: up deep  ./d/sub/deep:", 0},
		{"ls -Rt a e d", "a  d: sub x  d/sub: up deep  d/sub/deep:  e:", 0},
		{"ls -R .h a", "a  .h:", 0},
		{"ls -R e", "e:", 0},
		{"ls -Rd d", "d", 0},

		{"ls | while read f; do echo -n $f,; done", "a,b,c,d,dead,e,lc,ld,loop,p,", 0},
	} {
		got := output(sh, tc.src)
		if got = strings.ReplaceAll(strings.TrimSuffix(got, "\n"), "\n", " "); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s\n got %q, status %d\nwant %q, status %d", tc.src, got, sh.Status(), tc.want, tc.status)
		}
	}
	if got := output(sh, "ls -Z"); !strings.HasPrefix(got, "ls: unknown option: -Z\n") || sh.Status() != 2 {
		t.Errorf("ls -Z: status %d, %q", sh.Status(), got)
	}
}

func TestLsLong(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir -p d/sub; seq 400 >f; chmod 640 f; chmod 755 d d/sub; ln -s ../f d/l; ln -s d ld")
	at := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{"f", "d/sub", "d"} {
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	date := at.Format("Jan _2 15:04")
	for _, tc := range []struct{ src, want string }{
		{"ls -l f", "-rw-r----- +1492 " + date + " f\n"},
		{"ls -1l f", "-rw-r----- +1492 " + date + " f\n"},
		{"ls -l1h f", "-rw-r----- +1.5K " + date + " f\n"},
		{"ls -ld d", "drwxr-xr-x +[0-9]+ " + date + " d\n"},
		{"ls -lF d", "lrwx\\S+ +4 .{12} l@ -> \\.\\./f\ndrwxr-xr-x +[0-9]+ " + date + " sub/\n"},
		{"ls -l ld", "lrwx\\S+ +1 .{12} ld -> d\n"},
		{"ls -l ld/ f", "-rw-r----- +1492 " + date + " f\n\nld/:\nlrwx.* l -> \\.\\./f\ndrwx.* sub\n"},
		{"ls -lR d/sub", "d/sub:\n"},
	} {
		if got := output(sh, tc.src); !regexp.MustCompile("^" + tc.want + "$").MatchString(got) {
			t.Errorf("%s: %q does not match %q", tc.src, got, tc.want)
		}
	}
	// The columns are as wide as they always were.
	if got, want := output(sh, "ls -l f"), "-rw-r-----     1492 "+date+" f\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestLsTime(t *testing.T) {
	now := time.Date(2026, 12, 31, 13, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		t    time.Time
		want string
	}{
		{now, "Dec 31 13:00"},
		{now.Add(time.Second), "Dec 31  2026"},
		{now.AddDate(1, 0, 0), "Dec 31  2027"},
		{now.AddDate(0, 0, -182), "Jul  2 13:00"},
		{now.AddDate(0, 0, -183), "Jul  1  2026"},
		{time.Unix(0, 0).UTC(), "Jan  1  1970"},
	} {
		if got := lsTime(tc.t, now); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.t, got, tc.want)
		}
	}
}

func TestLsSocket(t *testing.T) {
	// Not in tempDir: the path of a socket has to be short.
	dir, err := os.MkdirTemp("/tmp", "smsh")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Skip(err)
	}
	defer sock.Close()
	if got := output(inDir(t, dir), "ls -F"); got != "s=\n" {
		t.Errorf("%q", got)
	}
}

func TestLsUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir -p d/a d/m d/z; echo >d/m/f; echo >d/z/f; chmod 0 d/a; chmod 400 d/m")
	defer output(sh, "chmod 700 d/a d/m")
	// Older than d/z: made this close together, the two can have the same time.
	at := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "d/m"), at, at); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ src, want string }{
		// The messages are in their place among the output.
		{"ls -R d", "d:\na\nm\nz\nls: d/a: permission denied\n\nd/m:\nf\n\nd/z:\nf\n"},
		{"ls d/a d/z", "ls: d/a: permission denied\nd/z:\nf\n"},
		// The names in d/m can be read, but nothing more about them, as when
		// a file is deleted in the meantime. The rest is still listed.
		{"ls -t d/m d/z", "d/z:\nf\nls: d/m/f: permission denied\n\nd/m:\n"},
		{"ls -F d/m d/z", "ls: d/m/f: permission denied\nd/m:\n\nd/z:\nf\n"},
	} {
		got := output(sh, tc.src)
		want := 0
		if strings.Contains(tc.want, "ls: ") {
			want = 1
		}
		if got != tc.want || sh.Status() != want {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, sh.Status(), got, tc.want)
		}
	}
}

// Names are written as they are, whatever bytes they have.
func TestLsRawNames(t *testing.T) {
	dir := tempDir(t)
	names := []string{" ", "-x", "a\nb", "a\x1b[31m", "tab\t", "é", "%s"}
	want := " \n%s\n-x\na\nb\na\x1b[31m\ntab\t\né\n"
	if runtime.GOOS == "linux" { // macOS has only names in UTF-8
		names = append(names, "\xff")
		want += "\xff\n"
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if got := output(inDir(t, dir), "ls"); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestLsStops(t *testing.T) {
	dir := tempDir(t)
	for i := range 2000 {
		if err := os.MkdirAll(fmt.Sprintf("%s/d%04d/e", dir, i), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ src, want string }{
		{"ls -R / 2>/dev/null | head -n 1", "/:\n"},
		{"ls -lR . | head -n 1", ".:\n"},
		{"ls | head -n 1", "d0000\n"},
	} {
		if out, status := timedRun(t, dir, tc.src); out != tc.want || status != 0 {
			t.Errorf("%s: status %d, output %q", tc.src, status, out)
		}
	}
	// Several rounds, as one may be over before the interrupt.
	for _, src := range []string{"ls -R", "ls -lR", "ls", "ls -t"} {
		src += strings.Repeat(" .", 2000) + " >/dev/null"
		if out, status := interruptRun(t, dir, src); status != 130 || out != "" {
			t.Errorf("%.8s: status %d, output %q", src, status, out)
		}
	}
	var errs strings.Builder
	status := inDir(t, dir).Run("ls . nope", NewIO(nil, &fullDisk{err: os.ErrInvalid}, &errs))
	if want := "ls: nope: no such file or directory\nls: write error: invalid argument\n"; status != 1 || errs.String() != want {
		t.Errorf("status %d, errors %q", status, errs.String())
	}
}

// lsRandomTree fills dir, and returns the names in it.
func lsRandomTree(t *testing.T, rnd *rand.Rand, dir string) []string {
	t.Helper()
	// No name has "\n" before a "." or "/", so that no header is part of another.
	letters := []string{"a", "b", "B", "Z", ".", "-", " ", "\n_", "\x1b", "é", "0", "~"}
	dirs, all := []string{"."}, []string{"."}
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 5 + rnd.Intn(40) {
		name := ""
		for range 1 + rnd.Intn(3) {
			name += letters[rnd.Intn(len(letters))]
		}
		path := joinName(dirs[rnd.Intn(len(dirs))], name)
		full := filepath.Join(dir, path)
		if _, err := os.Lstat(full); err == nil {
			continue // it is there, or is "." or ".."
		}
		switch rnd.Intn(8) {
		case 0, 1, 2:
			check(os.Mkdir(full, 0o777))
			dirs = append(dirs, path)
		case 3:
			check(os.Symlink(all[rnd.Intn(len(all))], full)) // seldom leads anywhere
		case 4:
			target := filepath.Join(dir, all[rnd.Intn(len(all))])
			check(os.Symlink(target, full))
		case 5:
			check(syscall.Mkfifo(full, 0o666))
		default:
			mode := []os.FileMode{0o644, 0o755, 0o610, 0}[rnd.Intn(4)]
			check(os.WriteFile(full, make([]byte, rnd.Intn(4)), mode))
		}
		all = append(all, path)
	}
	// Few different times, and some directories that cannot be read.
	for _, path := range all {
		full := filepath.Join(dir, path)
		if fi, _ := os.Lstat(full); fi.Mode()&os.ModeSymlink == 0 {
			at := time.Unix(1.7e9+int64(rnd.Intn(4)), int64(rnd.Intn(2)))
			check(os.Chtimes(full, at, at))
		}
	}
	for _, path := range slices.Backward(dirs[1:]) { // while those above can be
		if full := filepath.Join(dir, path); rnd.Intn(8) == 0 {
			check(os.Chmod(full, 0))
			t.Cleanup(func() { os.Chmod(full, 0o700) })
		}
	}
	return all
}

// TestLsSystem compares the names and their order with those of ls on macOS.
func TestLsSystem(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getuid() == 0 {
		t.Skip("for the ls of macOS, and directories that cannot be read")
	}
	seed := time.Now().UnixNano()
	t.Logf("seed %d", seed)
	rnd := rand.New(rand.NewSource(seed))
	unreadable := regexp.MustCompile(`(?sU)ls: (.*): permission denied\n`)
	for range 15 {
		dir := tempDir(t)
		all := lsRandomTree(t, rnd, dir)
		sh := inDir(t, dir)
		for range 12 {
			var flags []string
			for _, f := range []string{"-a", "-d", "-t", "-S", "-r", "-R", "-F", "-S"} {
				if rnd.Intn(3) == 0 {
					flags = append(flags, f)
				}
			}
			var names []string
			for range rnd.Intn(5) {
				// An operand that is not there, or out of reach, keeps macOS
				// from sorting the others by time or size.
				name := all[rnd.Intn(len(all))]
				if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				names = []string{"."} // for the header below
			}
			args := append(append([]string{"-1"}, flags...), "--")
			args = append(args, names...)

			var got, errs strings.Builder
			status := biLs(sh, NewIO(nil, &got, &errs), args)

			for i, a := range args {
				if a == "-a" {
					args[i] = "-A"
				}
			}
			cmd := exec.Command("/bin/ls", args...)
			cmd.Dir = dir
			cmd.Env = []string{"LC_ALL=C"}
			out, err := cmd.Output()
			wantStatus := 0
			if err != nil {
				wantStatus = 1
			}
			joined := strings.Join(flags, "")
			want := string(out)
			if strings.Contains(joined, "R") && !strings.Contains(joined, "d") && len(names) == 1 {
				// macOS leaves out the header of the first directory.
				stat := os.Stat
				if strings.Contains(joined, "F") {
					stat = os.Lstat
				}
				if fi, err := stat(filepath.Join(dir, names[0])); err == nil && fi.IsDir() {
					want = names[0] + ":\n" + want
				}
			}
			// It prints a header for a directory that it cannot read.
			want = "\n" + want
			for _, m := range unreadable.FindAllStringSubmatch(errs.String(), -1) {
				want = strings.ReplaceAll(want, "\n"+m[1]+":\n", "")
			}
			want = want[min(1, len(want)):]
			if got.String() != want || status != wantStatus {
				t.Errorf("ls %q\n got %q, status %d\nwant %q, status %d\nerrors %q", args, got.String(), status, want, wantStatus, errs.String())
			}
		}
	}
}

func TestLsMode(t *testing.T) {
	for _, tc := range []struct {
		mode fs.FileMode
		want string
	}{
		{0o644, "-rw-r--r--"},
		{fs.ModeDir | 0o755, "drwxr-xr-x"},
		{fs.ModeSymlink | 0o777, "lrwxrwxrwx"},
		{fs.ModeNamedPipe | 0o600, "prw-------"},
		{fs.ModeSocket | 0o600, "srw-------"},
		{fs.ModeDevice | 0o640, "brw-r-----"},
		{fs.ModeDevice | fs.ModeCharDevice | 0o666, "crw-rw-rw-"},
		{fs.ModeDir | fs.ModeSticky | 0o777, "drwxrwxrwt"},
		{fs.ModeDir | fs.ModeSticky | 0o770, "drwxrwx--T"},
		{fs.ModeSetuid | 0o755, "-rwsr-xr-x"},
		{fs.ModeSetgid | 0o745, "-rwxr-Sr-x"},
	} {
		if got := lsMode(tc.mode); got != tc.want {
			t.Errorf("%v: got %s, want %s", tc.mode, got, tc.want)
		}
	}
}

// lsScreen is a Terminal that only ls writes to.
type lsScreen struct{ strings.Builder }

func (s *lsScreen) Is(stream any) bool { return stream == any(s) }
func (s *lsScreen) Size() (int, int)   { return 24, 80 }
func (s *lsScreen) Keys() (io.Reader, func(), error) {
	return nil, nil, errors.New("there are no keys")
}

// ownSign is an lsScreen with a sign of its own.
type ownSign struct{ *lsScreen }

func (ownSign) CloudSign() string { return "(far)" }

func TestLsCloud(t *testing.T) {
	defer func(was func(fs.FileInfo) bool) { notDownloaded = was }(notDownloaded)
	notDownloaded = func(info fs.FileInfo) bool { return strings.HasPrefix(info.Name(), "far") }
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir fardir near; echo x >far; echo x >near/far2; echo x >here; ln -s far link")
	screen := &lsScreen{}
	for _, tc := range []struct{ src, want string }{
		{"ls", "far ☁\nfardir ☁\nhere\nlink\nnear\n"},
		{"ls -F", "far ☁\nfardir/ ☁\nhere\nlink@\nnear/\n"},
		{"ls -S far here", "far ☁\nhere\n"},
		{"ls -d fardir near/far2", "fardir ☁\nnear/far2 ☁\n"},
		{"ls -R near", "near:\nfar2 ☁\n"},
		{"(ls near)", "far2 ☁\n"},
		{"ls -l far | cut -c 1; ls -l far | grep -c ☁; true", "-\n0\n"},
		// Only the screen has it.
		{"ls | cat", "far\nfardir\nhere\nlink\nnear\n"},
		{"echo $(ls)", "far fardir here link near\n"},
		{"ls >near/out; cat near/out; rm near/out", "far\nfardir\nhere\nlink\nnear\n"},
	} {
		sh.SetTerminal(screen)
		screen.Reset()
		if status := sh.Run(tc.src, NewIO(nil, screen, screen)); status != 0 || screen.String() != tc.want {
			t.Errorf("%s: %q, status %d, want %q", tc.src, screen, status, tc.want)
		}
		sh.SetTerminal(nil)
		screen.Reset()
		sh.Run(tc.src, NewIO(nil, screen, screen))
		if want := strings.ReplaceAll(tc.want, " ☁", ""); screen.String() != want {
			t.Errorf("without a terminal, %s: %q, want %q", tc.src, screen, want)
		}
	}
	sh.SetTerminal(ownSign{screen})
	screen.Reset()
	sh.Run("ls -F; ls | head -n 1", NewIO(nil, screen, screen))
	if got, want := screen.String(), "far (far)\nfardir/ (far)\nhere\nlink@\nnear/\nfar\n"; got != want {
		t.Errorf("with a sign of its own: %q, want %q", got, want)
	}
	sh.SetTerminal(screen)
	screen.Reset()
	sh.Run("ls -l far", NewIO(nil, screen, screen))
	if got := screen.String(); !strings.HasPrefix(got, "-rw") || !strings.HasSuffix(got, " far ☁\n") {
		t.Errorf("ls -l: %q", got)
	}
}
