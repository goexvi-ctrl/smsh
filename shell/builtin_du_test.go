package shell

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// kilobytes returns the disk use of the files, not of what is below them.
func kilobytes(t *testing.T, dir string, names ...string) int64 {
	t.Helper()
	var blocks int64
	for _, name := range names {
		var st syscall.Stat_t
		if err := syscall.Lstat(filepath.Join(dir, name), &st); err != nil {
			t.Fatal(err)
		}
		blocks += int64(st.Blocks)
	}
	return (blocks + 1) / 2
}

func TestDu(t *testing.T) {
	dir := tempDir(t)
	sh := inDir(t, dir)
	if out := output(sh, "mkdir -p d/e 'd/g h' x; seq 5000 >d/f; seq 9000 >d/e/f; ln d/f d/e/link; ln -s ../x d/e/s; seq 9999 >x/big; ln -s d l"); out != "" {
		t.Fatal(out)
	}
	k := func(names ...string) int64 { return kilobytes(t, dir, names...) }
	// The first name of a file with two is that which is counted.
	e := k("d/e", "d/e/f", "d/e/link", "d/e/s")
	g := k("d/g h")
	d := k("d", "d/e", "d/e/f", "d/f", "d/e/s", "d/g h")
	x := k("x", "x/big")
	all := k(".", "d", "d/e", "d/e/f", "d/f", "d/e/s", "d/g h", "x", "x/big", "l")
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"du d", fmt.Sprintf("%d\td/e\n%d\td/g h\n%d\td\n", e, g, d), 0},
		{"du -k d/", fmt.Sprintf("%d\td/e\n%d\td/g h\n%d\td/\n", e, g, d), 0},
		{"du l/..", fmt.Sprintf("%d\tl/../d/e\n%d\tl/../d/g h\n%d\tl/../d\n%d\tl/../x\n%d\tl/..\n", e, g, d, x, all), 0},
		{"du -s d x", fmt.Sprintf("%d\td\n%d\tx\n", d, x), 0},
		{"du -s", fmt.Sprintf("%d\t.\n", all), 0},
		{"cd d/e; du", fmt.Sprintf("%d\t.\n", e), 0},
		{"du -s l", fmt.Sprintf("%d\tl\n", k("l")), 0},
		{"du d/f", fmt.Sprintf("%d\td/f\n", k("d/f")), 0},
		{"du d/f d/e/link", fmt.Sprintf("%d\td/f\n", k("d/f")), 0},
		{"du -s d/f d", fmt.Sprintf("%d\td/f\n%d\td\n", k("d/f"), k("d", "d/e", "d/e/f", "d/e/s", "d/g h")), 0},
		{"du -s nope x ''", fmt.Sprintf("du: nope: no such file or directory\n%d\tx\ndu: : no such file or directory\n", x), 1},
		{"du -a 2>/dev/null", "", 2},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d, output\n%swant\n%s", tc.src, sh.Status(), got, tc.want)
		}
	}
}

func TestDuUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := tempDir(t)
	sh := inDir(t, dir)
	output(sh, "mkdir -p d/a d/z; seq 5000 >d/z/f; chmod 0 d/a")
	defer os.Chmod(filepath.Join(dir, "d/a"), 0o700)
	want := fmt.Sprintf("du: d/a: permission denied\n%d\td/a\n%d\td/z\n%d\td\n",
		kilobytes(t, dir, "d/a"), kilobytes(t, dir, "d/z", "d/z/f"), kilobytes(t, dir, "d", "d/a", "d/z", "d/z/f"))
	if got := output(sh, "du d"); got != want || sh.Status() != 1 {
		t.Errorf("status %d, output\n%swant\n%s", sh.Status(), got, want)
	}
}

func TestHumanSize(t *testing.T) {
	const k, m, g = 1 << 10, 1 << 20, 1 << 30
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{0, "0"}, {512, "512"}, {k, "1.0K"}, {k + 512, "1.5K"}, {k + 1, "1.1K"},
		{9*k + 512, "9.5K"}, {10*k - 1, "10K"}, {10 * k, "10K"}, {10*k + 1, "11K"},
		{12 * m, "12M"}, {1023 * k, "1023K"}, {1023*k + 1, "1.0M"}, {m - 1, "1.0M"}, {m, "1.0M"},
		{m + 1, "1.1M"}, {5 * g / 2, "2.5G"}, {3 << 40, "3.0T"}, {3 << 50, "3.0P"}, {math.MaxInt64, "8192P"},
	} {
		if got := humanSize(tc.n); got != tc.want {
			t.Errorf("%d: %s, want %s", tc.n, got, tc.want)
		}
	}
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte(strings.Repeat("x", 3*m)), 0o666)
	if got := output(inDir(t, dir), "du -h f"); got != "3.0M\tf\n" {
		t.Errorf("du -h: %q", got)
	}
}

func TestDuStops(t *testing.T) {
	dir := tempDir(t)
	for i := range 2000 {
		if err := os.MkdirAll(fmt.Sprintf("%s/d%d/e", dir, i), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if out, status := timedRun(t, dir, "du nope . 2>/dev/null | head -n 1 | wc -l | tr -d ' '"); out != "1\n" || status != 0 {
		t.Errorf("status %d, output %q", status, out)
	}
	// Several rounds, as one may be over before the interrupt.
	args := strings.Repeat(" .", 2000)
	if out, status := interruptRun(t, dir, "du -s"+args+" >/dev/null"); status != 130 || out != "" {
		t.Errorf("status %d, output %q", status, out)
	}
	var errs strings.Builder
	status := inDir(t, dir).Run("du . nope", NewIO(nil, &fullDisk{err: os.ErrInvalid}, &errs))
	if status != 1 || errs.String() != "du: write error: invalid argument\n" {
		t.Errorf("status %d, errors %q", status, errs.String())
	}
}
