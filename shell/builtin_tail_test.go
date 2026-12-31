package shell

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
)

func TestTailCounts(t *testing.T) {
	const five = "1\n2\n3\n4\n5\n"
	for _, tc := range []struct {
		src, in, want string
		status        int
	}{
		{"tail -n +2", five, "2\n3\n4\n5\n", 0},
		{"tail -n+5", five, "5\n", 0},
		{"tail -n +6", five, "", 0},
		{"tail -n +0", five, five, 0},
		{"tail -n +1", five, five, 0},
		{"tail -n +9223372036854775807", five, "", 0},
		{"tail -n +2 -", five, "2\n3\n4\n5\n", 0},
		{"tail -n +2", "", "", 0},
		{"tail -n +1", "", "", 0},
		{"tail -n +2", "\n\n\xff\x00\n\n", "\n\xff\x00\n\n", 0},
		{"tail -n +2", "a\nb", "b", 0}, // not a byte is added
		{"tail -n +2", "a", "", 0},
		{"tail -n -2", five, "4\n5\n", 0},
		{"tail -n -0", five, "", 0},
		{"tail -n 010", strings.Repeat("x\n", 20), strings.Repeat("x\n", 10), 0},
		{"tail -n +2 | head -n 1", five, "2\n", 0},
		{"tail -n x", five, "tail: not a number of lines: \"x\"\n", 2},
		{"tail -n +", five, "tail: not a number of lines: \"+\"\n", 2},
		{"tail -n +-1", five, "tail: not a number of lines: \"+-1\"\n", 2},
		{"tail -n ''", five, "tail: not a number of lines: \"\"\n", 2},
		{"tail -n 0x3", five, "tail: not a number of lines: \"0x3\"\n", 2},
		{"tail -n +99999999999999999999", five, "tail: the number of lines is too large: +99999999999999999999\n", 2},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
		var out strings.Builder
		New().Run(tc.src, NewIO(iotest.OneByteReader(strings.NewReader(tc.in)), &out, &out))
		if out.String() != tc.want {
			t.Errorf("%s of %q byte by byte\n got %q\nwant %q", tc.src, tc.in, out.String(), tc.want)
		}
	}
}

func TestTailFromLineFiles(t *testing.T) {
	dir := tempDir(t)
	os.Mkdir(filepath.Join(dir, "d"), 0o777)
	os.WriteFile(filepath.Join(dir, "f"), []byte("a\nb"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("c\nd\n"), 0o666)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"tail -n +2 f", "b", 0},
		{"tail -n +2 f g", "==> f <==\nb\n==> g <==\nd\n", 0}, // a header starts a line
		{"tail -n +2 g f", "==> g <==\nd\n==> f <==\nb", 0},
		{"tail -n +2 f - <g", "==> f <==\nb\n==> - <==\nd\n", 0},
		{"tail -n +2 d nope g", "==> d <==\ntail: d: is a directory\ntail: nope: no such file or directory\n==> g <==\nd\n", 1},
		{"{ tail -n +2; cat; } <g", "d\n", 0},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, sh.Status(), got, tc.want)
		}
	}
}

// With +N it holds nothing, neither lines nor the text of a long one.
func TestTailFromLineStreams(t *testing.T) {
	if got, _ := timedRun(t, tempDir(t), "while :; do echo y; done | tail -n +3 | head -n 1"); got != "y\n" {
		t.Errorf("got %q", got)
	}
	const size = 32 << 20
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	in := &heapReader{r: io.LimitReader(&repeater{text: "x"}, size), left: size}
	New().Run("tail -n +1", NewIO(in, io.Discard, io.Discard))
	if in.left != 0 || in.most > before.HeapAlloc+4<<20 {
		t.Errorf("%d bytes unread, %d MB in use", in.left, (in.most-before.HeapAlloc)>>20)
	}
	for _, src := range []string{"tail -n +2 /dev/zero", "tail -n +1 </dev/zero >/dev/null"} {
		if out, status := interruptRun(t, tempDir(t), src); status != 130 || out != "" {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
	}
}
