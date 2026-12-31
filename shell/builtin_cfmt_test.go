package shell

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
)

// The wanted outputs are what github.com/pborman/cfmt v1.0.0, the program,
// writes for the same input and flags.
func TestCfmt(t *testing.T) {
	const goSrc = "// This is a long comment that goes on and on and on well past the eighty column limit of a reasonable line, it really does.\n// short\n// more words here\nfunc main() {\n\treturn\n}\n"
	const hashSrc = "\t# indented hash comment with quite a lot of words in it so that it has to wrap around at the target width of forty\n\t# second\nx = 1\n"
	for _, tc := range []struct {
		name, src, stdin, want string
		status                 int
	}{
		{"slashes", "cfmt", goSrc,
			"// This is a long comment that goes on and on and on well past the eighty column\n" +
				"// limit of a reasonable line, it really does.  short more words here\n" +
				"func main() {\n\treturn\n}\n", 0},
		{"indented-hash", "cfmt", hashSrc,
			"\t# indented hash comment with quite a lot of words in it so that it has\n" +
				"\t# to wrap around at the target width of forty second\n" +
				"x = 1\n", 0},
		{"dashes-paragraphs", "cfmt",
			"-- sql comment one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen\n--\n-- para two\nselect 1;\n",
			"-- sql comment one two three four five six seven eight nine ten eleven twelve\n" +
				"-- thirteen fourteen fifteen sixteen\n--\n-- para two\nselect 1;\n", 0},
		{"no-comment", "cfmt", "no comment here\nat all\n", "no comment here\nat all\n", 0},
		{"target", "cfmt -n 40", hashSrc,
			"\t# indented hash comment with\n\t# quite a lot of words in it so\n" +
				"\t# that it has to wrap around at\n\t# the target width of forty\n" +
				"\t# second\nx = 1\n", 0},
		{"delim-long-target", "cfmt --delim=// --target=50", goSrc,
			"// This is a long comment that goes on and on and\n" +
				"// on well past the eighty column limit of a\n" +
				"// reasonable line, it really does.  short more\n" +
				"// words here\nfunc main() {\n\treturn\n}\n", 0},
		{"in-pipeline", "cfmt -n 40 | wc -l", hashSrc, "       6\n", 0},
		{"too-narrow", "cfmt -n 1", "// one two three\n",
			"cfmt: comment does not fit in 1 columns\n", 1},
		{"argument", "cfmt file", "", "cfmt: unexpected argument \"file\" (cfmt reads standard input)\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, status := runIn(t, tc.src, tc.stdin)
			if got != tc.want {
				t.Errorf("output:\n got: %q\nwant: %q", got, tc.want)
			}
			if status != tc.status {
				t.Errorf("status: got %d, want %d", status, tc.status)
			}
		})
	}
}

// The rules one at a time, in lines of 16. The wanted outputs are cfmt's, but
// for the last groups: widths, directives, and blanks in the delimiter.
func TestCfmtFormat(t *testing.T) {
	for _, tc := range []struct{ delim, in, want string }{
		{"", "", ""},
		{"", "\n", "\n"},
		{"", "text", "text"},
		{"", "// a", "// a\n"},
		{"", "//", "//\n"},
		{"", "// 456789 bcdef0 123\n", "// 456789 bcdef0\n// 123\n"},
		{"", "// 456789 bcdef01  123\n", "// 456789\n// bcdef01  123\n"},
		{"", "// 456789abcdef01234  123\n", "// 456789abcdef01234\n// 123\n"},
		{"", "//  indented  is  kept  \n// a\n// b\n", "//  indented  is  kept\n// a b\n"},
		{"", "// a\n//\tx = 1\n// b\n", "// a\n//\tx = 1\n// b\n"},
		{"", "// a.\n//b\n", "// a.  b\n"},
		{"", "// a \ncode \n// c\n// d", "// a\ncode \n// c\n// d"},
		{"", "  // a\n  // b\n // c\n", "  // a b\n // c\n"},
		{"", "\t// line 0\n\t// 1\n", "\t// line\n\t// 0 1\n"},
		{"", "\t# a\n\t# b\n", "\t# a b\n"},
		{"", "// a\n// b\n//export c\n// d\n// e\n", "// a b\n//export c\n// d\n// e\n"},
		{"#", "// a\n// b\n", "// a\n// b\n"},

		{"", "// \u00e9t\u00e9 \u00e9t\u00e9 \u00e9t\u00e9s a\n", "// \u00e9t\u00e9 \u00e9t\u00e9 \u00e9t\u00e9s\n// a\n"}, // 16 columns, then one more word
		{"", "// e\u0301te\u0301 e\u0301te\u0301 e\u0301te\u0301s a\n", "// e\u0301te\u0301 e\u0301te\u0301 e\u0301te\u0301s\n// a\n"},
		{"", "// \u6f22\u5b57 \u6f22\u5b57 \u6f22 a\n", "// \u6f22\u5b57 \u6f22\u5b57 \u6f22\n// a\n"},
		{"", "// \u6f22\u5b57 \u6f22\u5b57 \u6f22\u5b57\n", "// \u6f22\u5b57 \u6f22\u5b57\n// \u6f22\u5b57\n"},
		{"", "// a\tb\t456789 cd\n", "// a\tb\t456789 cd\n"},

		{"", "// a\n// b\n//go:noinline\n//go:generate a long command line\n// c\n// d\nx\n",
			"// a b\n//go:noinline\n//go:generate a long command line\n// c d\nx\n"},
		{"", "\t// a\n\t//nolint:errcheck // because\n", "\t// a\n\t//nolint:errcheck // because\n"},
		{"", "// a\n//nolint\n//line a.go:12\n//extern puts\n// b\n", "// a\n//nolint\n//line a.go:12\n//extern puts\n// b\n"},
		{"", "// a\n// go:b\n//Note: c\n", "// a go:b Note:\n// c\n"},
		{"", "//see\n//http://x\n//line up\n", "// see http://x\n// line up\n"},
		{"#", "# a\n#b:c\n", "# a b:c\n"},
		{"///", "/// a\n///b:c\n", "/// a b:c\n"},
		{"", "// +build linux darwin\n// +build amd64\n//+build !x\n", "// +build linux darwin\n// +build amd64\n//+build !x\n"},
		{"", "// a\n// +builds\n", "// a +builds\n"},
		{"", "# a\n# b\n#export C=1\n#D=2\n", "# a b\n#export C=1\n#D=2\n"},

		{"", "#!/usr/bin/env a long line \n# a\n# b\nx\n", "#!/usr/bin/env a long line \n# a b\nx\n"},
		{"", "#!/bin/sh\n\n# a\n# b\n", "#!/bin/sh\n\n# a\n# b\n"},
		{"#", "#!/bin/sh", "#!/bin/sh"},
		{"", "# a\n#!b\n", "# a !b\n"},

		{"# ", "# a\n# \n# b\n# c\n", "# a\n#\n# b c\n"},
		{" ", "// a\n// b\n", "// a b\n"},
	} {
		// Input may come in pieces of any size.
		for _, in := range []io.Reader{strings.NewReader(tc.in), iotest.OneByteReader(strings.NewReader(tc.in))} {
			var out bytes.Buffer
			if err := cfmtFormat(&out, in, 16, tc.delim); err != nil || out.String() != tc.want {
				t.Errorf("%q, delimiter %q: got %q, %v, want %q", tc.in, tc.delim, out.String(), err, tc.want)
			}
		}
	}
}

// Shells that run side by side must not see each other's comments. Run it
// with -race too.
func TestCfmtConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			word := strings.Repeat(string(rune('a'+g)), 9)
			in := strings.Repeat("// "+word+"\n", 60)
			want := strings.Repeat("// "+word+" "+word+"\n", 30)
			for i := 0; i < 50; i++ {
				if got, status := runIn(t, "cfmt -n 25", in); got != want || status != 0 {
					t.Errorf("shell %d: status %d, output %q", g, status, got)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// With no room for the text there is an error and no output, and nothing is
// left behind for the next run.
func TestCfmtNoRoom(t *testing.T) {
	for _, tc := range []struct {
		target    int
		in, delim string
	}{
		{0, "// a b\n", ""},
		{-5, "//\n// a b\n", ""},
		{80, strings.Repeat("\t", 10) + "// a b\n", ""},
		{80, "// a b\n", "//\n//"},
	} {
		var out bytes.Buffer
		if err := cfmtFormat(&out, strings.NewReader(tc.in), tc.target, tc.delim); err == nil || out.Len() > 0 {
			t.Errorf("%q in %d: got %q, %v, want an error", tc.in, tc.target, out.String(), err)
		}
	}
	if got, status := runIn(t, "cfmt -n 1 2>/dev/null; cfmt", "// stale words\n"); got != "" || status != 0 {
		t.Errorf("after an error: got %q status %d", got, status)
	}
}

// What follows the comment is copied as it is read, however long its lines,
// and an error in reading or writing is reported.
func TestCfmtStreams(t *testing.T) {
	const size = 64 << 20
	in := io.MultiReader(strings.NewReader("// a\n// b\n"), io.LimitReader(zeros{}, size))
	var n countWriter
	if err := cfmtFormat(&n, in, 80, ""); err != nil || n.total != size+7 {
		t.Errorf("copied %d bytes, %v, want %d", n.total, err, size+7)
	}
	if n.largest > 1<<20 {
		t.Errorf("a write of %d bytes: the input was collected in memory", n.largest)
	}

	bad := errors.New("bad disk")
	for _, text := range []string{"", "// a\n", "// a", "code\n"} {
		in := io.MultiReader(strings.NewReader(text), iotest.ErrReader(bad))
		var out bytes.Buffer
		if err := cfmtFormat(&out, in, 80, ""); err != bad || out.Len() > 0 {
			t.Errorf("reading fails after %q: got %q, %v", text, out.String(), err)
		}
	}
	if got, status := runIn(t, "cfmt | head -n 1", "// a\n"+strings.Repeat("code\n", 100000)); got != "// a\n" || status != 0 {
		t.Errorf("head leaves early: got %q status %d", got, status)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

type countWriter struct{ total, largest int }

func (c *countWriter) Write(p []byte) (int, error) {
	c.total += len(p)
	c.largest = max(c.largest, len(p))
	return len(p), nil
}

// Nothing makes the formatter panic or lose text.
func FuzzCfmt(f *testing.F) {
	f.Add("// one two\n//\n// three.\n//  four\n// five\ncode\n", 16, "")
	f.Add("\t# a\r\n\t#\r\n", 3, "# ")
	f.Add("//go:build x\n// \u6f22\u5b57 e\u0301\n//nolint", 9, "")
	f.Add(" -- a\n", -1, "\n")
	f.Fuzz(func(t *testing.T, in string, target int, delim string) {
		var out bytes.Buffer
		if cfmtFormat(&out, strings.NewReader(in), target, delim) != nil {
			return
		}
		if d := strings.TrimSpace(delim); d == "" || d == "//" || d == "#" || d == "--" {
			words := func(s string) string {
				return strings.NewReplacer("//", "", "#", "", "-", "", " ", "", "\t", "", "\r", "", "\n", "").Replace(s)
			}
			if got, want := words(out.String()), words(in); got != want {
				t.Errorf("words: got %q, want %q", got, want)
			}
		}
	})
}
