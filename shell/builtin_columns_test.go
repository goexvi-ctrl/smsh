package shell

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestPaste(t *testing.T) {
	for _, tc := range []struct {
		src, in, want string
		status        int
	}{
		{"paste", "a\nb", "a\nb\n", 0},
		{"paste", "", "", 0},
		{"paste - -", "", "", 0},
		{"paste -s", "", "", 0},
		{"paste - - -", "1\n2\n3\n4\n", "1\t2\t3\n4\t\t\n", 0},
		{"paste -s", "1\n2\n3", "1\t2\t3\n", 0},
		{"paste -s", "\n", "\n", 0},
		{"paste -s", "\n\n", "\t\n", 0},
		{"paste -s -", "1\n2\n", "1\t2\n", 0},
		{"paste -d , - -", "a\r\n\xff\n", "a\r,\xff\n", 0},
		{`paste -s -d '\t\n'`, "1\n2\n3\n4\n5\n", "1\t2\n3\t4\n5\n", 0},
		{`paste -s -d '\0,'`, "1\n2\n3\n4\n", "12,34\n", 0},
		{`paste -s -d '\\'`, "1\n2\n", "1\\2\n", 0},
		{`paste -s -d '\,'`, "1\n2\n", "1,2\n", 0},
		{"paste -s -d ''", "1\n2\n", "12\n", 0},
		{"paste -s -d 'e\u0301漢\xff'", "1\n2\n3\n4\n5\n", "1e\u03012漢3\xff4e\u03015\n", 0},
		{"paste -d ,: - - - -", "1\n2\n3\n4\n5\n", "1,2:3,4\n5,:,\n", 0}, // the list starts again with each row
		{`paste -s -d '\r'`, "1\n", "paste: unknown escape \\r in the list \"\\\\r\"\n", 2},
		{`paste -d 'a\'`, "1\n", "paste: the list \"a\\\\\" ends in a single backslash\n", 2},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
	}
}

func TestComm(t *testing.T) {
	const unsorted = ": not in sorted order\n"
	for _, tc := range []struct {
		src, f, g, want string
		status          int
	}{
		{"comm f g", "a\nb\nd", "b\nc\nd\n", "a\n\t\tb\n\tc\n\t\td\n", 0},
		{"comm f g", "", "", "", 0},
		{"comm f g", "", "a\n", "\ta\n", 0},
		{"comm f g", "a\n", "", "a\n", 0},
		{"comm f g", "a\na\n", "a\n", "\t\ta\na\n", 0},
		{"comm f g", "\n", "\n\n", "\t\t\n\t\n", 0},
		{"comm f g", "B\nZ\na\n", "a\n\xff\n", "B\nZ\n\t\ta\n\t\xff\n", 0}, // by bytes
		{"comm -1 f g", "a\nb\n", "b\nc\n", "\tb\nc\n", 0},
		{"comm -2 f g", "a\nb\n", "b\nc\n", "a\n\tb\n", 0},
		{"comm -3 f g", "a\nb\n", "b\nc\n", "a\n\tc\n", 0},
		{"comm -12 f g", "a\nb\n", "b\nc\n", "b\n", 0},
		{"comm -1 -3 f g", "a\nb\n", "b\nc\n", "c\n", 0},
		{"comm -23 f g", "a\nb\n", "b\nc\n", "a\n", 0},
		{"comm -123 f g", "a\nb\n", "b\nc\n", "", 0},
		{"comm f - <g", "a\n", "a\n", "\t\ta\n", 0},
		{"comm - g <f", "a\n", "b\n", "a\n\tb\n", 0},
		{"comm -3 f g", "b\na\nb\na\n", "c\n", "comm: f" + unsorted + "b\na\nb\na\n\tc\n", 1},
		{"comm -12 f g", "b\na\n", "b\na\n", "comm: f" + unsorted + "comm: g" + unsorted + "b\na\n", 1},
		{"comm -12 - g <f", "b\na\n", "", "comm: standard input" + unsorted, 1},
		{"comm f", "", "", "comm: usage: comm [-123] file1 file2\n", 2},
		{"comm - -", "", "", "comm: only one of the files can be standard input\n", 2},
		{"comm nope g", "", "a\n", "comm: nope: no such file or directory\n", 1},
		{"comm f .", "a\n", "", "comm: .: is a directory\n", 1},
	} {
		dir := tempDir(t)
		os.WriteFile(filepath.Join(dir, "f"), []byte(tc.f), 0o666)
		os.WriteFile(filepath.Join(dir, "g"), []byte(tc.g), 0o666)
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s of %q and %q: status %d\n got %q\nwant %q", tc.src, tc.f, tc.g, sh.Status(), got, tc.want)
		}
	}

	// A file that is cut short says nothing about what only the other has.
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "g"), []byte("a\nb\nc\n"), 0o666)
	var out, errs strings.Builder
	in := io.MultiReader(strings.NewReader("a\nb"), iotest.ErrReader(errors.New("bad disk")))
	status := inDir(t, dir).Run("comm - g", NewIO(in, &out, &errs))
	if status != 1 || out.String() != "\t\ta\n" || errs.String() != "comm: standard input: bad disk\n" {
		t.Errorf("read error: status %d, output %q, errors %q", status, out.String(), errs.String())
	}
}

func TestPasteFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("a\nb"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("1\n2\n3\n"), 0o666)
	os.WriteFile(filepath.Join(dir, "empty"), nil, 0o666)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"paste f g", "a\t1\nb\t2\n\t3\n", 0},
		{"paste -s f g", "a\tb\n1\t2\t3\n", 0},
		{"paste f empty", "a\t\nb\t\n", 0},
		{"paste empty empty", "", 0},
		{"paste -s empty f", "a\tb\n", 0},
		{"paste f - g - <g", "a\t1\t1\t2\nb\t3\t2\t\n\t\t3\t\n", 0},
		{"paste f nope g", "paste: nope: no such file or directory\n", 1},
		{"paste -s nope f", "paste: nope: no such file or directory\na\tb\n", 1},
		{"paste . f", "\ta\n\tb\npaste: .: is a directory\n", 1},
		{"paste -s . f", "paste: .: is a directory\na\tb\n", 1},
		{"paste - - <.", "paste: standard input: is a directory\n", 1},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, sh.Status(), got, tc.want)
		}
	}
}
