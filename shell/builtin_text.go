package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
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

func biGrep(s *Shell, sio *IO, args []string) int {
	type grepOpts struct {
		IgnoreCase bool `getopt:"-i ignore case"`
		Invert     bool `getopt:"-v select non-matching lines"`
		LineNum    bool `getopt:"-n prefix output with line numbers"`
		Count      bool `getopt:"-c print only a count of matching lines"`
		Quiet      bool `getopt:"-q suppress output; exit status only"`
		Fixed      bool `getopt:"-F match a fixed string, not a pattern"`
		Extended   bool `getopt:"-E extended regular expression (default)"`
		FilesWith  bool `getopt:"-l print only names of files with matches"`
	}
	opts := &grepOpts{}
	rest, ok := parseFlags("grep", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "grep", "usage: grep [-ivncqFEl] pattern [file...]")
	}
	pat := rest[0]
	if opts.Fixed {
		pat = regexp.QuoteMeta(pat)
	}
	if opts.IgnoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		errf(sio, "grep", "bad pattern: %v", err)
		return 2
	}
	files := rest[1:]
	multi := len(files) > 1
	matched := false
	out := &textOut{sio: sio, cmd: "grep"}
	st := s.forEachInput(out, files, func(name string, r io.Reader) error {
		var in *lineReader
		if opts.Quiet || opts.FilesWith {
			in = someLines(name, r) // it stops at the first match
		} else {
			in = allLines(r)
		}
		prefix := ""
		if multi {
			prefix = name + ":"
		}
		count := 0
		lineNo := 0
		for out.err == nil && in.next() {
			lineNo++
			if re.MatchString(in.line) == opts.Invert {
				continue
			}
			matched = true
			count++
			switch {
			case opts.Quiet:
				return nil
			case opts.FilesWith:
				fmt.Fprintln(out, name)
				return nil
			case opts.Count:
			case opts.LineNum:
				fmt.Fprintln(out, prefix+strconv.Itoa(lineNo)+":"+in.line)
			default:
				fmt.Fprintln(out, prefix+in.line)
			}
		}
		if opts.Count && !opts.Quiet {
			fmt.Fprintln(out, prefix+strconv.Itoa(count))
		}
		return in.readErr()
	})
	if out.finish(st) != 0 {
		return 2
	}
	if matched {
		return 0
	}
	return 1
}

func biHead(s *Shell, sio *IO, args []string) int {
	type headOpts struct {
		Lines int `getopt:"-n=NUM number of lines to print"`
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
		for i := 0; i < opts.Lines && out.err == nil && in.next(); i++ {
			fmt.Fprintln(out, in.line)
		}
		return in.readErr()
	}))
}

func biTail(s *Shell, sio *IO, args []string) int {
	type tailOpts struct {
		Lines int `getopt:"-n=NUM number of lines to print"`
	}
	opts := &tailOpts{Lines: 10}
	rest, ok := parseFlags("tail", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Lines < 0 {
		errf(sio, "tail", "the number of lines cannot be negative: %d", opts.Lines)
		return 2
	}
	multi := len(rest) > 1
	out := &textOut{sio: sio, cmd: "tail"}
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		if multi {
			fmt.Fprintf(out, "==> %s <==\n", name)
		}
		if out.err != nil {
			return nil
		}
		in := allLines(r)
		older, newer := lastLines(in, opts.Lines)
		w := bufio.NewWriter(out)
		for _, lines := range [][]string{older, newer} {
			for _, l := range lines {
				fmt.Fprintln(w, l)
			}
		}
		w.Flush()
		return in.readErr()
	}))
}

// lastLines reads in to the end and returns its last n lines, holding no more
// than those. They are in two parts, because once there are n the next one
// takes the place of the oldest.
func lastLines(in *lineReader, n int) (older, newer []string) {
	var lines []string
	oldest := 0
	for in.next() {
		if len(lines) < n {
			lines = append(lines, in.line)
		} else if n > 0 {
			lines[oldest] = in.line
			oldest = (oldest + 1) % n
		}
	}
	return lines[oldest:], lines[:oldest]
}

func biWc(s *Shell, sio *IO, args []string) int {
	type wcOpts struct {
		Lines bool `getopt:"-l count lines"`
		Words bool `getopt:"-w count words"`
		Bytes bool `getopt:"-c count bytes"`
	}
	opts := &wcOpts{}
	rest, ok := parseFlags("wc", opts, args, sio)
	if !ok {
		return 2
	}
	all := !opts.Lines && !opts.Words && !opts.Bytes
	var tl, tw, tc int64
	count := func(r io.Reader) (l, w, c int64, err error) {
		buf := make([]byte, 32*1024)
		inWord := false
		for {
			n, err := r.Read(buf)
			for _, b := range buf[:n] {
				c++
				if b == '\n' {
					l++
				}
				space := b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
				if space {
					inWord = false
				} else if !inWord {
					inWord = true
					w++
				}
			}
			if err == io.EOF {
				return l, w, c, nil
			}
			if err != nil {
				return l, w, c, err
			}
		}
	}
	out := &textOut{sio: sio, cmd: "wc"}
	show := func(l, w, c int64, name string) {
		var parts []string
		if all || opts.Lines {
			parts = append(parts, fmt.Sprintf("%8d", l))
		}
		if all || opts.Words {
			parts = append(parts, fmt.Sprintf("%8d", w))
		}
		if all || opts.Bytes {
			parts = append(parts, fmt.Sprintf("%8d", c))
		}
		if name != "" {
			parts = append(parts, " "+name)
		}
		fmt.Fprintln(out, strings.Join(parts, ""))
	}
	st := s.forEachInput(out, rest, func(name string, r io.Reader) error {
		l, w, c, err := count(r)
		tl, tw, tc = tl+l, tw+w, tc+c
		show(l, w, c, name)
		return err
	})
	if len(rest) > 1 {
		show(tl, tw, tc, "total")
	}
	return out.finish(st)
}

func biSort(s *Shell, sio *IO, args []string) int {
	type sortOpts struct {
		Reverse bool `getopt:"-r reverse the result"`
		Numeric bool `getopt:"-n compare numerically"`
		Unique  bool `getopt:"-u output only unique lines"`
	}
	opts := &sortOpts{}
	rest, ok := parseFlags("sort", opts, args, sio)
	if !ok {
		return 2
	}
	var lines []string
	out := &textOut{sio: sio, cmd: "sort"}
	st := s.forEachInput(out, rest, func(name string, r io.Reader) error {
		in := allLines(r)
		for in.next() {
			lines = append(lines, in.line)
		}
		return in.readErr()
	})
	if s.ctx.Err() != nil {
		return st // interrupted: nobody will see the output
	}
	numPrefix := func(l string) float64 {
		l = strings.TrimLeft(l, " \t")
		end := 0
		for end < len(l) && (l[end] >= '0' && l[end] <= '9' || l[end] == '-' || l[end] == '+' || l[end] == '.') {
			end++
		}
		f, _ := strconv.ParseFloat(l[:end], 64)
		return f
	}
	sort.SliceStable(lines, func(i, j int) bool {
		var less bool
		if opts.Numeric {
			a, b := numPrefix(lines[i]), numPrefix(lines[j])
			if a != b {
				less = a < b
			} else {
				less = lines[i] < lines[j]
			}
		} else {
			less = lines[i] < lines[j]
		}
		if opts.Reverse {
			return !less
		}
		return less
	})
	w := bufio.NewWriter(out)
	for i, l := range lines {
		if opts.Unique && i > 0 && l == lines[i-1] {
			continue
		}
		if _, err := fmt.Fprintln(w, l); err != nil {
			break
		}
	}
	w.Flush()
	return out.finish(st)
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

// expandTrSet expands ranges like a-z in a tr set.
func expandTrSet(set string) []byte {
	var out []byte
	for i := 0; i < len(set); i++ {
		c := set[i]
		if c == '\\' && i+1 < len(set) {
			s, n, _ := unescape(set[i:], false, true)
			out = append(out, s...)
			i += n - 1
			continue
		}
		if i+2 < len(set) && set[i+1] == '-' && set[i+2] >= c {
			for r := c; r <= set[i+2]; r++ {
				out = append(out, r)
			}
			i += 2
			continue
		}
		out = append(out, c)
	}
	return out
}

func biTr(s *Shell, sio *IO, args []string) int {
	type trOpts struct {
		Delete  bool `getopt:"-d delete characters in set1"`
		Squeeze bool `getopt:"-s squeeze repeated output characters"`
	}
	opts := &trOpts{}
	rest, ok := parseFlags("tr", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) < 1 || (!opts.Delete && len(rest) < 2) {
		return errf(sio, "tr", "usage: tr [-ds] set1 [set2]")
	}
	set1 := expandTrSet(rest[0])
	var set2 []byte
	if len(rest) > 1 {
		set2 = expandTrSet(rest[1])
	}
	tbl := map[byte]int{} // -1 = delete
	for i, c := range set1 {
		if opts.Delete {
			tbl[c] = -1
		} else if len(set2) > 0 {
			j := i
			if j >= len(set2) {
				j = len(set2) - 1
			}
			tbl[c] = int(set2[j])
		}
	}
	stdout := &textOut{sio: sio, cmd: "tr"}
	buf := make([]byte, 32*1024)
	var lastOut int = -1
	for {
		n, err := sio.in.Read(buf)
		var out []byte
		for _, b := range buf[:n] {
			v, hit := tbl[b]
			if hit && v == -1 {
				continue
			}
			ob := b
			if hit {
				ob = byte(v)
			}
			if opts.Squeeze && int(ob) == lastOut {
				continue
			}
			out = append(out, ob)
			lastOut = int(ob)
		}
		if len(out) > 0 {
			if _, werr := stdout.Write(out); werr != nil {
				return stdout.finish(0)
			}
		}
		if err == io.EOF {
			return 0
		}
		if err != nil {
			return readFailed(sio, "tr", "", err)
		}
	}
}

// parseRanges parses a cut -f/-c list like "1,3-5,7-".
type cutRange struct{ lo, hi int } // 1-based, hi = -1 means open

func parseRanges(spec string) ([]cutRange, error) {
	var out []cutRange
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := 1, -1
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
		out = append(out, cutRange{lo, hi})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty list")
	}
	return out, nil
}

func inRanges(rs []cutRange, i int) bool {
	for _, r := range rs {
		if i >= r.lo && (r.hi == -1 || i <= r.hi) {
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
				for i, ch := range []rune(in.line) {
					if inRanges(ranges, i+1) {
						b.WriteRune(ch)
					}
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
	if len(args) == 0 {
		return errf(sio, "basename", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	if p == "" {
		p = "/"
	}
	if i := strings.LastIndexByte(p, '/'); i >= 0 && p != "/" {
		p = p[i+1:]
	}
	if len(args) > 1 && args[1] != p {
		p = strings.TrimSuffix(p, args[1])
	}
	fmt.Fprintln(sio.out, p)
	return 0
}

func biDirname(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "dirname", "missing operand")
	}
	p := strings.TrimRight(args[0], "/")
	i := strings.LastIndexByte(p, '/')
	switch {
	case p == "":
		p = "/"
	case i < 0:
		p = "."
	case i == 0:
		p = "/"
	default:
		p = p[:i]
	}
	fmt.Fprintln(sio.out, p)
	return 0
}
