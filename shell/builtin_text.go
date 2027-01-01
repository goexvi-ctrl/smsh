package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	getopt "github.com/pborman/getopt/v2"
)

func init() {
	reg("grep", "search input for a pattern", biGrep)
	reg("head", "output the first lines of input", biHead)
	reg("tail", "output the last lines of input", biTail)
	reg("wc", "count lines, words, and bytes", biWc)
	reg("sort", "sort lines", biSort)
	reg("uniq", "filter adjacent duplicate lines", biUniq)
	reg("tr", "translate or delete characters", biTr)
	reg("cut", "select fields or characters from lines", biCut)
	reg("tee", "copy input to files and standard output", biTee)
	reg("basename", "strip directory (and suffix) from a path", biBasename)
	reg("dirname", "strip the last path component", biDirname)
}

// lineReader hands a command its input line by line:
//
//	for in.next() { use in.line }
//	return in.readErr()
type lineReader struct {
	r    io.Reader
	buf  *bufio.Reader // of r, or nil to take nothing of r after the line
	line string        // without its newline
	err  error         // that ended the input, io.EOF included
}

// allLines returns the lines of r for a command that reads it to the end.
func allLines(r io.Reader) *lineReader {
	return &lineReader{r: r, buf: bufio.NewReaderSize(r, 32*1024)}
}

// someLines returns the lines of r, the input called name, for a command that
// may stop before the end. What it leaves of standard input belongs to the
// next command, as in "{ head -n 1; cat; } < f", so that is read byte by byte.
func someLines(name string, r io.Reader) *lineReader {
	if isStdin(name) {
		return &lineReader{r: r}
	}
	return allLines(r)
}

// next reads the next line, of any length, and reports whether there was one.
// The last may lack its newline, or have been cut short by an error.
func (l *lineReader) next() bool {
	if l.err != nil {
		return false
	}
	if l.buf == nil {
		l.line, l.err = readLine(l.r)
	} else {
		l.line, l.err = l.buf.ReadString('\n')
		l.line = strings.TrimSuffix(l.line, "\n")
	}
	return l.err == nil || l.line != ""
}

// readErr returns the error that ended the input, if it was not just the end.
func (l *lineReader) readErr() error {
	if l.err == io.EOF {
		return nil
	}
	return l.err
}

// textOut is the standard output of the command cmd. It keeps the first error
// and writes nothing after it, so a command only has to see that err is nil
// before it reads on.
type textOut struct {
	sio *IO
	cmd string
	err error
}

func (o *textOut) Write(p []byte) (int, error) {
	if o.err != nil {
		return 0, o.err
	}
	n, err := o.sio.out.Write(p)
	o.err = err
	return n, err
}

// finish returns the status of the command: 1 if its output could not be
// written, which it reports, and otherwise status.
func (o *textOut) finish(status int) int {
	if o.err != nil {
		return writeFailed(o.sio, o.cmd, "write error", o.err)
	}
	return status
}

// printed writes text, all the output of the command cmd, and returns its status.
func printed(sio *IO, cmd, text string) int {
	out := &textOut{sio: sio, cmd: cmd}
	io.WriteString(out, text)
	return out.finish(0)
}

// A decimal is the value of an option that is a whole number. An option of type
// int would take 010 for 8.
type decimal int

func (d *decimal) Set(value string, _ getopt.Option) error {
	n, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("not a valid number: %s", value)
	}
	*d = decimal(n)
	return nil
}

func (d *decimal) String() string { return strconv.Itoa(int(*d)) }

// writeFailed reports err, from writing to what, and returns status 1. There
// is no message if the reader has left, as in "cut -c 1 f | head", or if the
// command was interrupted.
func writeFailed(sio *IO, cmd, what string, err error) int {
	if errors.Is(err, io.ErrClosedPipe) || interrupted(err) {
		return 1
	}
	return errf(sio, cmd, "%s: %s", what, pathErr(err))
}

// readFailed reports err, from reading the input called name, and returns
// status 1. An interrupt gets no message.
func readFailed(sio *IO, cmd, name string, err error) int {
	if interrupted(err) {
		return 1
	}
	if isStdin(name) {
		name = "standard input"
	}
	return errf(sio, cmd, "%s: %s", name, pathErr(err))
}

// isStdin reports whether name, as forEachInput gives it, is standard input.
func isStdin(name string) bool { return name == "" || name == "-" }

// forEachInput runs fn over each named file, or over standard input, called
// "", if there are no names. fn returns the error it had in reading; that is
// reported, and the other files are still read. After an error in writing to
// out, or an interrupt, they are not. The status is 1 if a file could not be
// read.
func (s *Shell) forEachInput(out *textOut, names []string, fn func(name string, r io.Reader) error) int {
	status := 0
	run := func(name string, r io.Reader) (more bool) {
		err := fn(name, r)
		if out.err != nil {
			return false
		}
		if err != nil {
			status = readFailed(out.sio, out.cmd, name, err)
		}
		return !interrupted(err)
	}
	if len(names) == 0 {
		run("", out.sio.in)
		return status
	}
	for _, p := range names {
		if p == "-" {
			if !run(p, out.sio.in) {
				break
			}
			continue
		}
		f, err := s.open(p)
		if err != nil {
			status = errf(out.sio, out.cmd, "%s: %v", p, pathErr(err))
			continue
		}
		more := run(p, f)
		f.Close()
		if !more {
			break
		}
	}
	return status
}

func biHead(s *Shell, sio *IO, args []string) int {
	type headOpts struct {
		Lines decimal `getopt:"-n=NUM number of lines to print"`
	}
	opts := &headOpts{Lines: 10}
	rest, ok := parseFlags("head", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Lines < 0 {
		errf(sio, "head", "the number of lines cannot be negative: %d", opts.Lines)
		return 2
	}
	multi := len(rest) > 1
	out := &textOut{sio: sio, cmd: "head"}
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		if multi {
			fmt.Fprintf(out, "==> %s <==\n", name)
		}
		in := someLines(name, r)
		for i := 0; i < int(opts.Lines) && out.err == nil && in.next(); i++ {
			fmt.Fprintln(out, in.line)
		}
		return in.readErr()
	}))
}

func biUniq(s *Shell, sio *IO, args []string) int {
	type uniqOpts struct {
		Count bool `getopt:"-c prefix lines with occurrence counts"`
		Dups  bool `getopt:"-d only print duplicated lines"`
		Uniq  bool `getopt:"-u only print non-repeated lines"`
	}
	opts := &uniqOpts{}
	rest, ok := parseFlags("uniq", opts, args, sio)
	if !ok {
		return 2
	}
	out := &textOut{sio: sio, cmd: "uniq"}
	var line string // of the group being read, which has count lines so far
	count := 0
	endGroup := func() {
		if count == 0 || opts.Dups && count < 2 || opts.Uniq && count > 1 {
			return
		}
		if opts.Count {
			fmt.Fprintf(out, "%7d %s\n", count, line)
		} else {
			fmt.Fprintln(out, line)
		}
	}
	// A group can go on from one file to the next.
	st := s.forEachInput(out, rest, func(name string, r io.Reader) error {
		in := allLines(r)
		for out.err == nil && in.next() {
			if count == 0 || in.line != line {
				endGroup()
				line, count = in.line, 0
			}
			count++
		}
		return in.readErr()
	})
	endGroup()
	return out.finish(st)
}

// parseRanges parses a cut -f/-c list like "1,3-5,7-".
type cutRange struct{ lo, hi int } // 1-based

const noEnd = math.MaxInt // the hi of a range without an end

func parseRanges(spec string) ([]cutRange, error) {
	var out []cutRange
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := 1, noEnd
		if idx := strings.IndexByte(part, '-'); idx >= 0 {
			if idx > 0 {
				n, err := strconv.Atoi(part[:idx])
				if err != nil {
					return nil, fmt.Errorf("bad range %q", part)
				}
				lo = n
			}
			if idx+1 < len(part) {
				n, err := strconv.Atoi(part[idx+1:])
				if err != nil {
					return nil, fmt.Errorf("bad range %q", part)
				}
				hi = n
			}
		} else {
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil, fmt.Errorf("bad range %q", part)
			}
			lo, hi = n, n
		}
		if lo < 1 || hi < 1 && hi != noEnd {
			return nil, fmt.Errorf("bad range %q: the first is 1", part)
		}
		out = append(out, cutRange{lo, hi})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty list")
	}
	return out, nil
}

func inRanges(rs []cutRange, i int) bool {
	for _, r := range rs {
		if r.lo <= i && i <= r.hi {
			return true
		}
	}
	return false
}

func biCut(s *Shell, sio *IO, args []string) int {
	type cutOpts struct {
		Fields string `getopt:"-f=LIST select fields"`
		Chars  string `getopt:"-c=LIST select characters"`
		Delim  string `getopt:"-d=CHAR field delimiter (default TAB)"`
	}
	opts := &cutOpts{}
	rest, ok := parseFlags("cut", opts, args, sio)
	if !ok {
		return 2
	}
	if (opts.Fields == "") == (opts.Chars == "") {
		return errf(sio, "cut", "specify exactly one of -f or -c")
	}
	spec := opts.Fields
	if spec == "" {
		spec = opts.Chars
	}
	ranges, err := parseRanges(spec)
	if err != nil {
		return errf(sio, "cut", "%v", err)
	}
	delim := "\t"
	if opts.Delim != "" {
		delim = opts.Delim[:1]
	}
	out := &textOut{sio: sio, cmd: "cut"}
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		in := allLines(r)
		for out.err == nil && in.next() {
			if opts.Chars != "" {
				var b strings.Builder
				for i, line := 1, in.line; line != ""; i++ {
					_, size := utf8.DecodeRuneInString(line) // 1 for a byte that is not UTF-8
					if inRanges(ranges, i) {
						b.WriteString(line[:size])
					}
					line = line[size:]
				}
				fmt.Fprintln(out, b.String())
			} else {
				if !strings.Contains(in.line, delim) {
					fmt.Fprintln(out, in.line)
				} else {
					fields := strings.Split(in.line, delim)
					var keep []string
					for i, f := range fields {
						if inRanges(ranges, i+1) {
							keep = append(keep, f)
						}
					}
					fmt.Fprintln(out, strings.Join(keep, delim))
				}
			}
		}
		return in.readErr()
	}))
}

func biTee(s *Shell, sio *IO, args []string) int {
	type teeOpts struct {
		Append bool `getopt:"-a append to files instead of overwriting"`
	}
	opts := &teeOpts{}
	rest, ok := parseFlags("tee", opts, args, sio)
	if !ok {
		return 2
	}
	type output struct {
		what string // for the message if it fails
		w    io.Writer
	}
	outs := []output{{"write error", sio.out}}
	status := 0
	for _, p := range rest {
		flags := os.O_WRONLY | os.O_CREATE
		if opts.Append {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(s.path(p), flags, 0666)
		if err != nil {
			status = errf(sio, "tee", "%s: %v", p, pathErr(err))
			continue
		}
		defer f.Close()
		outs = append(outs, output{p, f})
	}
	// An output that fails, as on a full disk, is given up, and the others
	// still get everything. But a reader that leaves ends tee as it does any
	// stage of a pipeline, so in "tee f | head -n 1" f may be cut short.
	buf := make([]byte, 32*1024)
	for len(outs) > 0 {
		n, err := sio.in.Read(buf)
		if n > 0 {
			outs = slices.DeleteFunc(outs, func(o output) bool {
				_, werr := o.w.Write(buf[:n])
				if werr != nil {
					status = writeFailed(sio, "tee", o.what, werr)
				}
				return werr != nil
			})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return readFailed(sio, "tee", "", err)
		}
	}
	return status
}

func biBasename(s *Shell, sio *IO, args []string) int {
	args = afterDashes(args)
	if len(args) == 0 {
		return errf(sio, "basename", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	if p == "" && args[0] != "" {
		p = "/"
	}
	if i := strings.LastIndexByte(p, '/'); i >= 0 && p != "/" {
		p = p[i+1:]
	}
	if len(args) > 1 && args[1] != p {
		p = strings.TrimSuffix(p, args[1])
	}
	return printed(sio, "basename", p+"\n")
}

// afterDashes returns the arguments of a command without options, in which "--"
// can come first as in others.
func afterDashes(args []string) []string {
	if len(args) > 0 && args[0] == "--" {
		return args[1:]
	}
	return args
}

func biDirname(s *Shell, sio *IO, args []string) int {
	args = afterDashes(args)
	if len(args) == 0 {
		return errf(sio, "dirname", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	i := strings.LastIndexByte(p, '/')
	switch {
	case args[0] == "" || p != "" && i < 0:
		p = "."
	default:
		// "a//b" is in a.
		if p = strings.TrimRight(p[:max(i, 0)], "/"); p == "" {
			p = "/"
		}
	}
	return printed(sio, "dirname", p+"\n")
}
