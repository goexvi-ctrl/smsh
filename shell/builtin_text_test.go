package shell

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// The commands that go through their input line by line.
var lineCommands = []string{
	"cat -n", "cut -c 1-", "cut -f 1", "grep ''", "head -n 100000000", "sort", "tail -n 100000000", "uniq",
}

func TestLines(t *testing.T) {
	long := strings.Repeat("0123456789", 20000) // longer than any buffer
	for _, tc := range []struct{ src, in, want string }{
		{"cat -n", "a\n\nb", "     1\ta\n     2\t\n     3\tb\n"},
		{"cat -n - -", "a\nb", "     1\ta\n     2\tb\n"},
		{"grep -n b", "a\r\nb\r\n\xffb", "2:b\r\n3:\xffb\n"},
		{"grep -c ''", "a\n\n\nb", "4\n"},
		{"head -n 2", "a\n\nb\n", "a\n\n"},
		{"head -n 0", "a\n", ""},
		{"tail -n 0", "a\n", ""},
		{"tail -n 1", "a\nb", "b\n"},
		{"tail -n 2", "1\n2\n3\n4\n5\n", "4\n5\n"},
		{"tail -n 3", "1\n2\n3\n4\n5\n", "3\n4\n5\n"},
		{"tail -n 5", "1\n2\n3\n4\n5\n", "1\n2\n3\n4\n5\n"},
		{"tail -n 9223372036854775807", "1\n2\n", "1\n2\n"},
		{"tail", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n\n", "4\n5\n6\n7\n8\n9\n10\n11\n12\n\n"},
		{"sort -u", "b\na\n\nb", "\na\nb\n"},
		{"uniq", "\n\na\na\nb\na", "\na\nb\na\n"},
		{"uniq -c", "\n\na", "      2 \n      1 a\n"},
		{"uniq -d", "a\na\nb\nc\nc", "a\nc\n"},
		{"uniq -u", "a\na\nb\nc\nc", "b\n"},
		{"cut -c 2", "abc\n\n\u00e9\u00e8", "b\n\n\u00e8\n"},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != 0 {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
	}
	for _, cmd := range lineCommands {
		if got, status := runIn(t, cmd, ""); got != "" || status != 0 && cmd != "grep ''" {
			t.Errorf("%s of nothing: status %d, output %q", cmd, status, got)
		}
		in := long + "\n" + long + "x"
		if got, _ := runIn(t, cmd, in); strings.ReplaceAll(strings.ReplaceAll(got, "     1\t", ""), "     2\t", "") != in+"\n" {
			t.Errorf("%s of long lines: wrong output, %d bytes", cmd, len(got))
		}
	}
}

// A command that stops early leaves the rest of its input to the next one,
// but not that of a file it opened itself.
func TestRestOfInput(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("a\nb\nc\nd\n"), 0o666)
	for _, tc := range []struct{ src, want string }{
		{"{ head -n 1; cat; } <f", "a\nb\nc\nd\n"},
		{"{ head -n 1 >/dev/null; cat; } <f", "b\nc\nd\n"},
		{"cat f | { head -n 2 - >/dev/null; cat; }", "c\nd\n"},
		{"{ grep -q b; cat; } <f", "c\nd\n"},
		{"{ grep -l b -; cat; } <f", "-\nc\nd\n"},
		{"{ head -n 1 f; cat; } <f", "a\na\nb\nc\nd\n"},
		{"{ tail -n 1; cat; } <f", "d\n"},
	} {
		if got := output(inDir(t, dir), tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
}

func TestSeveralFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("a\nb"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("b\nc\n"), 0o666)
	for _, tc := range []struct{ src, want string }{
		{"head -n 1 f g", "==> f <==\na\n==> g <==\nb\n"},
		{"tail -n 1 f g", "==> f <==\nb\n==> g <==\nc\n"},
		{"uniq -c f g", "      1 a\n      2 b\n      1 c\n"}, // a group that spans both
		{"sort -r f g", "c\nb\nb\na\n"},
		{"cat -n f g", "     1\ta\n     2\tb\n     3\tb\n     4\tc\n"},
		{"grep -n b f g", "f:2:b\ng:1:b\n"},
		{"grep -c b f g", "f:1\ng:1\n"},
		{"grep -l b f g", "f\ng\n"},
	} {
		if got := output(inDir(t, dir), tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
}

func TestNegativeCount(t *testing.T) {
	runTable(t, []shTest{
		{"head", "echo a | head -n -3", "head: the number of lines cannot be negative: -3\n", 2},
		{"tail", "echo a | tail -n -3", "tail: the number of lines cannot be negative: -3\n", 2},
	})
}

// A file that cannot be read is reported, and the others are still read.
func TestReadErrors(t *testing.T) {
	dir := tempDir(t)
	os.Mkdir(filepath.Join(dir, "d"), 0o777)
	os.WriteFile(filepath.Join(dir, "f"), []byte("x\n"), 0o666)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"cat d f", "cat: d: is a directory\nx\n", 1},
		{"cat -n d f", "cat: d: is a directory\n     1\tx\n", 1},
		{"cut -c 1 d f", "cut: d: is a directory\nx\n", 1},
		{"head d f", "==> d <==\nhead: d: is a directory\n==> f <==\nx\n", 1},
		{"tail d f", "==> d <==\ntail: d: is a directory\n==> f <==\nx\n", 1},
		{"sort d f", "sort: d: is a directory\nx\n", 1},
		{"uniq d f", "uniq: d: is a directory\nx\n", 1},
		{"wc -l d f", "       0 d\nwc: d: is a directory\n       1 f\n       1 total\n", 1},
		{"grep x d f", "grep: d: is a directory\nf:x\n", 2}, // even though x is found
		{"grep y d", "grep: d: is a directory\n", 2},
		{"grep -q x d f", "grep: d: is a directory\n", 2},
		{"cat <d", "cat: standard input: is a directory\n", 1},
		{"sort - <d", "sort: standard input: is a directory\n", 1},
		{"tr a b <d", "tr: standard input: is a directory\n", 1},
		{"tee g <d", "tee: standard input: is a directory\n", 1},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d, want %d\n got %q\nwant %q", tc.src, sh.Status(), tc.status, got, tc.want)
		}
	}

	// What was read before the error is still used.
	for _, cmd := range append(lineCommands, "cat", "tr a a", "tee") {
		var out, errs strings.Builder
		in := io.MultiReader(strings.NewReader("1\n2"), iotest.ErrReader(errors.New("bad disk")))
		status := New().Run(cmd, NewIO(in, &out, &errs))
		got := strings.NewReplacer(" ", "", "1\t", "", "2\t", "").Replace(strings.TrimSuffix(out.String(), "\n"))
		name, _, _ := strings.Cut(cmd, " ")
		if status == 0 || got != "1\n2" || errs.String() != name+": standard input: bad disk\n" {
			t.Errorf("%s: status %d, output %q, errors %q", cmd, status, out.String(), errs.String())
		}
	}
}

// fullDisk takes room bytes and then fails.
type fullDisk struct {
	room int
	err  error
}

func (d *fullDisk) Write(p []byte) (int, error) {
	if len(p) > d.room {
		return 0, d.err
	}
	d.room -= len(p)
	return len(p), nil
}

// countReader counts what is read from r.
type countReader struct {
	r     io.Reader
	total int
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.total += n
	return n, err
}

// After an error in writing the commands stop reading, except for those that
// have read everything by then. Only a reader that left gets no message.
func TestWriteErrors(t *testing.T) {
	text := strings.Repeat("ab\ncd\n", 100000)
	for _, tc := range []struct {
		cmd    string
		all    bool // reads everything first
		status int
	}{
		{"cat", false, 1},
		{"cat -n", false, 1},
		{"cut -c 1", false, 1},
		{"cut -f 1", false, 1},
		{"grep .", false, 2},
		{"grep -c .", true, 2},
		{"grep -l .", false, 2},
		{"head -n 200000", false, 1},
		{"sort", true, 1},
		{"tail -n 200000", true, 1},
		{"tail - -", false, 1}, // the header is the first thing it writes
		{"tee", false, 1},
		{"tr a b", false, 1},
		{"uniq", false, 1},
		{"wc", true, 1},
	} {
		name, _, _ := strings.Cut(tc.cmd, " ")
		for _, e := range []struct {
			err  error
			want string
		}{
			{io.ErrClosedPipe, ""},
			{&os.PathError{Op: "write", Path: "f", Err: errors.New("disk full")}, name + ": write error: disk full\n"},
		} {
			in := &countReader{r: strings.NewReader(text)}
			var errs strings.Builder
			status := New().Run(tc.cmd, NewIO(in, &fullDisk{err: e.err}, &errs))
			if status != tc.status || errs.String() != e.want {
				t.Errorf("%s: %v: status %d, errors %q", tc.cmd, e.err, status, errs.String())
			}
			if (in.total == len(text)) != tc.all {
				t.Errorf("%s: %v: read %d of %d bytes", tc.cmd, e.err, in.total, len(text))
			}
		}
	}
}

// The files not yet read stay unread as well.
func TestWriteErrorEndsFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("x\n"), 0o666)
	for _, cmd := range []string{"cat", "cat -n", "cut -c 1", "grep x", "head", "tail", "wc"} {
		var errs strings.Builder
		inDir(t, dir).Run(cmd+" f nope", NewIO(nil, &fullDisk{err: io.ErrClosedPipe}, &errs))
		if errs.Len() > 0 {
			t.Errorf("%s went on to the next file: %q", cmd, errs.String())
		}
	}
}

func TestTeeGoesOn(t *testing.T) {
	dir := tempDir(t)
	text := strings.Repeat("ab\n", 100000)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"tee f", "tee: write error: disk full\n", 1},
		{"tee nope/g f", "tee: nope/g: no such file or directory\ntee: write error: disk full\n", 1},
	} {
		os.Remove(filepath.Join(dir, "f"))
		var errs strings.Builder
		sio := NewIO(strings.NewReader(text), &fullDisk{4, errors.New("disk full")}, &errs)
		if status := inDir(t, dir).Run(tc.src, sio); status != tc.status || errs.String() != tc.want {
			t.Errorf("%s: status %d, errors %q", tc.src, status, errs.String())
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "f")); string(got) != text {
			t.Errorf("%s: f has %d bytes, want %d", tc.src, len(got), len(text))
		}
	}
}

// uniq prints a group when the next one begins, not at the end of the input.
func TestUniqStreams(t *testing.T) {
	in, w := io.Pipe()
	r, out := io.Pipe()
	go func() {
		New().Run("uniq -c", NewIO(in, out, io.Discard))
		out.Close()
	}()
	go io.WriteString(w, "a\na\nb\n")
	got := make(chan string, 1)
	go func() {
		line, _ := readLine(r)
		got <- line
	}()
	select {
	case line := <-got:
		if line != "      2 a" {
			t.Errorf("got %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Error("no output before the end of the input")
	}
	w.Close()
	io.Copy(io.Discard, r)
}

// heapReader notes the most memory in use while r is read.
type heapReader struct {
	r    io.Reader
	left int
	most uint64
}

func (h *heapReader) Read(p []byte) (int, error) {
	n, err := h.r.Read(p)
	before := h.left
	h.left -= n
	if before>>22 != h.left>>22 { // every 4 MB
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		if m.HeapAlloc > h.most {
			h.most = m.HeapAlloc
		}
	}
	return n, err
}

// tail and uniq hold a few lines, not all their input.
func TestTailUniqMemory(t *testing.T) {
	const size = 32 << 20
	line := strings.Repeat("x", 1023) + "\n"
	for _, cmd := range []string{"tail", "uniq -c"} {
		var before runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		in := &heapReader{r: io.LimitReader(&repeater{text: line}, size), left: size}
		var out strings.Builder
		New().Run(cmd, NewIO(in, &out, io.Discard))
		if out.Len() == 0 || in.left != 0 {
			t.Errorf("%s: %d bytes unread, output %q", cmd, in.left, out.String())
		}
		if in.most > before.HeapAlloc+4<<20 {
			t.Errorf("%s: %d MB in use", cmd, (in.most-before.HeapAlloc)>>20)
		}
	}
}

// repeater is text over and over.
type repeater struct {
	text string
	pos  int
}

func (r *repeater) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		c := copy(p[n:], r.text[r.pos:])
		n += c
		r.pos = (r.pos + c) % len(r.text)
	}
	return n, nil
}
