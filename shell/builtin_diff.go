package shell

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	getopt "github.com/pborman/getopt/v2"
)

func init() {
	reg("diff", "compare files or directories line by line", biDiff)
}

// The statuses of diff. The highest of several counts.
const (
	diffSame    = 0
	diffFound   = 1
	diffTrouble = 2
)

// diffNormal is the context for the format that has none.
const diffNormal = -1

// diffContext is the value of -U, and diffNormal if that is not given.
type diffContext int

func (c *diffContext) Set(value string, _ getopt.Option) error {
	n, err := strconv.ParseUint(value, 10, 31)
	if err != nil {
		return fmt.Errorf("bad number of lines: %q", value)
	}
	*c = diffContext(n)
	return nil
}

func (c *diffContext) String() string { return "" }

func biDiff(s *Shell, sio *IO, args []string) int {
	type diffOpts struct {
		Unified     bool        `getopt:"-u unified format, with 3 lines of context"`
		Context     diffContext `getopt:"-U=NUM unified format, with NUM lines of context"`
		Quiet       bool        `getopt:"-q say only that files differ"`
		IgnoreCase  bool        `getopt:"-i ignore case"`
		IgnoreSpace bool        `getopt:"-w ignore all white space"`
		Recursive   bool        `getopt:"-r compare the directories in directories too"`
	}
	opts := &diffOpts{Context: diffNormal}
	rest, ok := parseFlags("diff", opts, args, sio)
	if !ok {
		return diffTrouble
	}
	c := &diffCmd{
		s:         s,
		out:       &textOut{sio: sio, cmd: "diff"},
		context:   int(opts.Context),
		quiet:     opts.Quiet,
		recursive: opts.Recursive,
		fold:      diffFold{letters: opts.IgnoreCase, space: opts.IgnoreSpace},
	}
	if c.context == diffNormal && opts.Unified {
		c.context = 3
	}
	if len(rest) != 2 {
		return c.trouble("usage: diff [-iqruw] [-U lines] file1 file2")
	}
	words := args[:len(args)-len(rest)]
	if n := len(words); n > 0 && words[n-1] == "--" {
		words = words[:n-1]
	}
	c.command = strings.Join(append([]string{"diff"}, words...), " ")

	status := c.operands(rest[0], rest[1])
	if c.out.finish(0) != 0 {
		return diffTrouble
	}
	return status
}

type diffCmd struct {
	s         *Shell
	out       *textOut
	command   string // with its options, for the line before files in directories
	context   int    // lines around a change, or diffNormal
	quiet     bool
	recursive bool
	fold      diffFold
}

func (c *diffCmd) trouble(format string, args ...any) int {
	errf(c.out.sio, c.out.cmd, format, args...)
	return diffTrouble
}

func (c *diffCmd) failed(name string, err error) int {
	readFailed(c.out.sio, c.out.cmd, name, err)
	return diffTrouble
}

// A diffFile is one of two files or directories to compare.
type diffFile struct {
	name string
	info os.FileInfo // nil for standard input
	in   io.Reader   // nil until opened

	// What can be read only once, as a pipe, is kept in read.
	once bool
	read strings.Builder
}

func (f *diffFile) isDir() bool { return f.info != nil && f.info.IsDir() }

// find looks up the names of two files, and reports each that is not there.
func (c *diffCmd) find(a, b string) (fa, fb *diffFile, ok bool) {
	ok = true
	find := func(name string) *diffFile {
		if name == "-" {
			return &diffFile{name: name, once: true}
		}
		info, err := os.Stat(c.s.path(name))
		if err != nil {
			c.failed(name, err)
			ok = false
			return nil
		}
		return &diffFile{name: name, info: info, once: !info.Mode().IsRegular()}
	}
	fa, fb = find(a), find(b)
	return fa, fb, ok
}

// operands compares the files that the command was given.
func (c *diffCmd) operands(a, b string) int {
	fa, fb, ok := c.find(a, b)
	if !ok {
		return diffTrouble
	}
	if fa.isDir() != fb.isDir() {
		// A file is compared with the one of its name in the directory.
		if a == "-" || b == "-" {
			return c.trouble("cannot compare standard input with a directory")
		}
		if fa.isDir() {
			_, name := splitName(b)
			a = joinName(a, name)
		} else {
			_, name := splitName(a)
			b = joinName(b, name)
		}
		if fa, fb, ok = c.find(a, b); !ok {
			return diffTrouble
		}
	}
	switch {
	case fa.isDir() && fb.isDir():
		return c.dirs(fa, fb, nil)
	case fa.isDir() || fb.isDir():
		return c.kindsDiffer(fa, fb)
	}
	return c.files(fa, fb, false)
}

// kindsDiffer is for two files that cannot be compared.
func (c *diffCmd) kindsDiffer(a, b *diffFile) int {
	fmt.Fprintf(c.out, "File %s is a %s while file %s is a %s\n",
		a.name, diffKind(a.info), b.name, diffKind(b.info))
	return diffFound
}

func diffKind(info os.FileInfo) string {
	switch mode := info.Mode(); {
	case mode.IsRegular():
		return "regular file"
	case mode.IsDir():
		return "directory"
	case mode&fs.ModeNamedPipe != 0:
		return "named pipe"
	case mode&fs.ModeSocket != 0:
		return "socket"
	case mode&fs.ModeDevice != 0:
		return "device"
	}
	return "special file"
}

// diffDirs is a pair of directories being compared, and those they are in.
type diffDirs struct {
	a, b os.FileInfo
	in   *diffDirs
}

func (c *diffCmd) dirs(a, b *diffFile, in *diffDirs) int {
	if os.SameFile(a.info, b.info) {
		return diffSame
	}
	// Symbolic links are followed, but not round in a circle.
	status := diffSame
	for up := in; up != nil; up = up.in {
		if os.SameFile(up.a, a.info) {
			status = c.trouble("%s: directory loop", a.name)
		}
		if os.SameFile(up.b, b.info) {
			status = c.trouble("%s: directory loop", b.name)
		}
		if status != diffSame {
			return status
		}
	}
	as, aerr := os.ReadDir(c.s.path(a.name))
	if aerr != nil {
		status = c.failed(a.name, aerr)
	}
	bs, berr := os.ReadDir(c.s.path(b.name))
	if berr != nil {
		status = c.failed(b.name, berr)
	}
	if status != diffSame {
		return status
	}
	here := &diffDirs{a.info, b.info, in}
	for (len(as) > 0 || len(bs) > 0) && c.out.err == nil && c.s.ctx.Err() == nil {
		switch {
		case len(bs) == 0 || len(as) > 0 && as[0].Name() < bs[0].Name():
			fmt.Fprintf(c.out, "Only in %s: %s\n", a.name, as[0].Name())
			status = max(status, diffFound)
			as = as[1:]
		case len(as) == 0 || bs[0].Name() < as[0].Name():
			fmt.Fprintf(c.out, "Only in %s: %s\n", b.name, bs[0].Name())
			status = max(status, diffFound)
			bs = bs[1:]
		default:
			name := as[0].Name()
			status = max(status, c.entry(joinName(a.name, name), joinName(b.name, name), here))
			as, bs = as[1:], bs[1:]
		}
	}
	return status
}

// entry compares what has the same name in two directories. Opening a FIFO
// would wait for a writer, and a device may have no end, so those are not read.
func (c *diffCmd) entry(a, b string, in *diffDirs) int {
	fa, fb, ok := c.find(a, b)
	switch {
	case !ok:
		return diffTrouble
	case fa.isDir() && fb.isDir():
		if c.recursive {
			return c.dirs(fa, fb, in)
		}
		fmt.Fprintf(c.out, "Common subdirectories: %s and %s\n", a, b)
		return diffSame
	case !fa.info.Mode().IsRegular() || !fb.info.Mode().IsRegular():
		return c.kindsDiffer(fa, fb)
	}
	return c.files(fa, fb, true)
}

// files compares two files, and prints the command before the differences if
// they were found in directories.
func (c *diffCmd) files(a, b *diffFile, found bool) int {
	if a.info == nil && b.info == nil || os.SameFile(a.info, b.info) {
		return diffSame
	}
	for _, f := range []*diffFile{a, b} {
		if f.info == nil {
			// Sticky, or a terminal would be read again after ^D.
			f.in = &stickyReader{r: c.out.sio.in}
			continue
		}
		in, err := c.s.open(f.name)
		if err != nil {
			return c.failed(f.name, err)
		}
		defer in.Close()
		f.in = in
	}
	same, binary, bad, err := diffBytes(a, b)
	if err != nil {
		return c.failed(bad.name, err)
	}
	folded := c.fold != diffFold{}
	switch {
	case same:
		return diffSame
	case c.quiet && (binary || !folded):
		fmt.Fprintf(c.out, "Files %s and %s differ\n", a.name, b.name)
		return diffFound
	case binary:
		fmt.Fprintf(c.out, "Binary files %s and %s differ\n", a.name, b.name)
		return diffFound
	}

	var texts [2]*diffText
	for i, f := range []*diffFile{a, b} {
		data, err := c.text(f)
		if err != nil {
			return c.failed(f.name, err)
		}
		texts[i] = newDiffText(data)
	}
	edits, err := diffLines(c.s.ctx, texts[0], texts[1], c.fold)
	if err != nil {
		return diffTrouble // interrupted
	}
	if len(edits) == 0 {
		return diffSame
	}
	if c.quiet {
		fmt.Fprintf(c.out, "Files %s and %s differ\n", a.name, b.name)
		return diffFound
	}
	p := &diffPrinter{w: bufio.NewWriter(c.out), a: texts[0], b: texts[1]}
	if found {
		fmt.Fprintf(p.w, "%s %s %s\n", c.command, a.name, b.name)
	}
	if c.context == diffNormal {
		p.normal(edits)
	} else {
		fmt.Fprintf(p.w, "--- %s\t%s\n+++ %s\t%s\n",
			diffName(a.name), diffTime(a.info), diffName(b.name), diffTime(b.info))
		p.unified(edits, c.context)
	}
	p.w.Flush()
	return diffFound
}

// diffBytes reads two files as far as they are the same. If they are not, it
// also reports whether one is binary, which is to have a NUL in the first
// part. After an error, bad is the file that has it.
func diffBytes(a, b *diffFile) (same, binary bool, bad *diffFile, err error) {
	const size = 64 * 1024
	abuf, bbuf := make([]byte, size), make([]byte, size)
	for first := true; ; first = false {
		an, aerr := a.fill(abuf)
		if aerr != nil && aerr != io.EOF {
			return false, false, a, aerr
		}
		bn, berr := b.fill(bbuf)
		if berr != nil && berr != io.EOF {
			return false, false, b, berr
		}
		if first {
			binary = bytes.IndexByte(abuf[:an], 0) >= 0 || bytes.IndexByte(bbuf[:bn], 0) >= 0
		}
		if !bytes.Equal(abuf[:an], bbuf[:bn]) {
			return false, binary, nil, nil
		}
		if aerr == io.EOF {
			return true, binary, nil, nil
		}
	}
}

// fill reads until buf is full or the file ends, which is io.EOF even if there
// was something before the end.
func (f *diffFile) fill(buf []byte) (int, error) {
	n, err := io.ReadFull(f.in, buf)
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	if f.once {
		f.read.Write(buf[:n])
	}
	return n, err
}

var errDiffTooLarge = errors.New("too large to compare by lines")

// text returns all of f, of which diffBytes has read a part.
func (c *diffCmd) text(f *diffFile) (string, error) {
	in := f.in
	if !f.once {
		again, err := c.s.open(f.name)
		if err != nil {
			return "", err
		}
		defer again.Close()
		in = again
		if f.info.Size() > diffMax {
			return "", errDiffTooLarge
		}
		f.read.Grow(int(f.info.Size()))
	}
	// Running out of memory would end the host, so there is a limit.
	_, err := io.Copy(&f.read, io.LimitReader(in, int64(diffMax-f.read.Len()+1)))
	if err == nil && f.read.Len() > diffMax {
		err = errDiffTooLarge
	}
	return f.read.String(), err
}

// diffTime returns the time of a file in the header of the unified format.
func diffTime(info os.FileInfo) string {
	t := time.Now()
	if info != nil {
		t = info.ModTime()
	}
	return t.Format("2006-01-02 15:04:05.000000000 -0700")
}

// diffName returns a file name for the header. A tab or a newline in it would
// end it for the program that reads the header, so such a name is quoted, in
// the way that GNU patch and git understand.
func diffName(name string) string {
	special := func(r rune) bool { return r < ' ' || r == 0x7f }
	if strings.IndexFunc(name, special) < 0 && !strings.HasPrefix(name, `"`) {
		return name
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(name); i++ {
		switch ch := name[i]; {
		case special(rune(ch)):
			fmt.Fprintf(&b, `\%03o`, ch)
		case ch == '"' || ch == '\\':
			b.WriteByte('\\')
			fallthrough
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// A diffPrinter writes edits for people, and for the patch command.
type diffPrinter struct {
	w    *bufio.Writer
	a, b *diffText
}

// lines prints the lines from up to to of t, each with mark before it. It
// returns the error of w, after which the rest is not worth the time.
func (p *diffPrinter) lines(mark string, t *diffText, from, to int) (err error) {
	for i := from; i < to && err == nil; i++ {
		line := t.line(i)
		p.w.WriteString(mark)
		_, err = p.w.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			p.w.WriteString("\n\\ No newline at end of file\n")
		}
	}
	return err
}

// normal prints edits as "2,3c4" and the lines, in the format that POSIX has
// for diff without options.
func (p *diffPrinter) normal(edits []diffEdit) {
	// lines from up to to, counted from 1; or if there are none, the one before
	span := func(from, to int) string {
		if to-from <= 1 {
			return fmt.Sprint(to)
		}
		return fmt.Sprintf("%d,%d", from+1, to)
	}
	for _, e := range edits {
		kind := "c"
		if e.a0 == e.a1 {
			kind = "a"
		} else if e.b0 == e.b1 {
			kind = "d"
		}
		fmt.Fprintf(p.w, "%s%s%s\n", span(e.a0, e.a1), kind, span(e.b0, e.b1))
		p.lines("< ", p.a, e.a0, e.a1)
		if kind == "c" {
			p.w.WriteString("---\n")
		}
		if p.lines("> ", p.b, e.b0, e.b1) != nil {
			return
		}
	}
}

// unified prints edits with context lines around them. Those with no more than
// twice that between them share a hunk, as their context would meet.
func (p *diffPrinter) unified(edits []diffEdit, context int) {
	context = min(context, p.a.len()) // so that sums do not overflow
	span := func(from, to int) string {
		switch to - from {
		case 0:
			return fmt.Sprintf("%d,0", from)
		case 1:
			return fmt.Sprint(to)
		}
		return fmt.Sprintf("%d,%d", from+1, to-from)
	}
	for len(edits) > 0 {
		n := 1
		for n < len(edits) && edits[n].a0-edits[n-1].a1 <= 2*context {
			n++
		}
		first, last := edits[0], edits[n-1]
		before := min(context, first.a0)
		after := min(context, p.a.len()-last.a1)
		fmt.Fprintf(p.w, "@@ -%s +%s @@\n",
			span(first.a0-before, last.a1+after), span(first.b0-before, last.b1+after))
		at := first.a0 - before
		for _, e := range edits[:n] {
			// Lines that differ only in what is ignored come from the first
			// file, which is the one that patch has.
			p.lines(" ", p.a, at, e.a0)
			p.lines("-", p.a, e.a0, e.a1)
			if p.lines("+", p.b, e.b0, e.b1) != nil {
				return
			}
			at = e.a1
		}
		if p.lines(" ", p.a, at, last.a1+after) != nil {
			return
		}
		edits = edits[n:]
	}
}
