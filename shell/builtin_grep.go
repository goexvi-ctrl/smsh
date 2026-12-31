package shell

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pborman/getopt/v2"
)

// The files of a tree can be anything, so with -r a file that has a NUL in its
// first grepHead bytes is taken for a binary one, and there a line longer than
// grepLongest is broken: a disk image can be gigabytes of zeros.
const (
	grepHead    = 32 * 1024
	grepLongest = 1 << 20
)

type grepOpts struct {
	IgnoreCase bool         `getopt:"-i ignore case"`
	Invert     bool         `getopt:"-v select non-matching lines"`
	LineNum    bool         `getopt:"-n prefix output with line numbers"`
	Count      bool         `getopt:"-c print only a count of matching lines"`
	Quiet      bool         `getopt:"-q suppress output; exit status only"`
	Fixed      bool         `getopt:"-F match a fixed string, not a pattern"`
	Extended   bool         `getopt:"-E extended regular expression (default)"`
	FilesWith  bool         `getopt:"-l print only names of files with matches"`
	Only       bool         `getopt:"-o print only the matching parts of lines"`
	Word       bool         `getopt:"-w match only whole words"`
	NoNames    bool         `getopt:"-h never prefix output with file names"`
	Names      bool         `getopt:"-H always prefix output with file names"`
	Recursive  bool         `getopt:"-r search the files in directories"`
	Follow     bool         `getopt:"-R the same, following symbolic links"`
	Patterns   grepPatterns `getopt:"-e=PATTERN a pattern; can be given several times"`
	After      grepContext  `getopt:"-A=NUM print also NUM lines after a match"`
	Before     grepContext  `getopt:"-B=NUM print also NUM lines before a match"`
	Around     grepContext  `getopt:"-C=NUM print also NUM lines before and after a match"`
}

// grepPatterns collects the values of -e. A []string would split them at commas.
type grepPatterns []string

func (p *grepPatterns) String() string { return strings.Join(*p, "\n") }

func (p *grepPatterns) Set(value string, _ getopt.Option) error {
	*p = append(*p, strings.Split(value, "\n")...)
	return nil
}

// grepContext is a number of lines, or "" if the option was not given. An int
// would take 010 for 8, and fail where the number is only larger than any file.
type grepContext string

func (c *grepContext) String() string { return string(*c) }

func (c *grepContext) Set(value string, _ getopt.Option) error {
	if value == "" || strings.Trim(value, "0123456789") != "" {
		return errors.New("not a number of lines")
	}
	*c = grepContext(value)
	return nil
}

func (c grepContext) lines(otherwise grepContext) int {
	if c == "" {
		c = otherwise
	}
	if c == "" {
		return 0
	}
	n, err := strconv.Atoi(string(c))
	if err != nil {
		return math.MaxInt // Set has seen that it is a number
	}
	return n
}

// biGrep is grep -E with the patterns of Go. Where the systems differ:
//
//   - -r prints the names even for a single file, and without a file it
//     searches ".", which is part of the names, as on macOS.
//   - -R follows the symbolic links in a tree, as GNU grep does. On macOS it is
//     the same as -r.
//   - -o prints the context lines, and with -v the lines selected, whole, as on
//     macOS. GNU grep prints nothing for them.
//   - -A and -B count for more than -C wherever they are, as in GNU grep, and
//     -h for more than -H, as on macOS.
//   - Only what -r finds is looked at for being binary. Files named without it,
//     and standard input, are text.
func biGrep(s *Shell, sio *IO, args []string) int {
	opts := &grepOpts{}
	files, ok := parseFlags("grep", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Patterns == nil {
		if len(files) == 0 {
			errf(sio, "grep", "usage: grep [-EFHRchilnoqrvw] [-A n] [-B n] [-C n] pattern [file...], or -e pattern")
			return 2
		}
		opts.Patterns.Set(files[0], nil)
		files = files[1:]
	}
	m, err := newGrepMatcher(opts)
	if err != nil {
		errf(sio, "grep", "bad pattern: %v", err)
		return 2
	}
	g := &grepper{
		s:         s,
		out:       &textOut{sio: sio, cmd: "grep"},
		opts:      opts,
		matcher:   m,
		recursive: opts.Recursive || opts.Follow,
		after:     opts.After.lines(opts.Around),
		before:    opts.Before.lines(opts.Around),
	}
	g.names = !opts.NoNames && (opts.Names || g.recursive || len(files) > 1)
	if len(files) == 0 {
		files = []string{"-"}
		if g.recursive {
			files = []string{"."}
		}
	}
	for _, name := range files {
		if g.stopped() {
			break
		}
		g.operand(name)
	}
	if opts.Quiet && g.matched {
		return 0 // even after an error, as POSIX has it
	}
	if g.out.finish(g.status) != 0 {
		return 2
	}
	if g.matched {
		return 0
	}
	return 1
}

// A grepMatcher finds the matches in a line.
type grepMatcher struct {
	re      *regexp.Regexp
	longest bool       // of the matches at one place, the longest counts
	words   *grepWords // for -w, or nil
}

// newGrepMatcher makes one regular expression of all patterns.
func newGrepMatcher(opts *grepOpts) (*grepMatcher, error) {
	pats := make([]string, len(opts.Patterns))
	flags := syntax.Perl
	if opts.IgnoreCase {
		flags |= syntax.FoldCase
	}
	lazy := false
	for i, pat := range opts.Patterns {
		if opts.Fixed {
			pat = regexp.QuoteMeta(pat)
		}
		// Each has to be valid by itself: "a)(b" would be in parentheses.
		// Written anew, none has a \Q that would go on into the next one.
		re, err := syntax.Parse(pat, flags)
		if err != nil {
			return nil, err
		}
		pats[i] = re.String()
		lazy = lazy || isLazy(re)
	}
	src := pats[0]
	if len(pats) > 1 {
		src = "(?:" + strings.Join(pats, ")|(?:") + ")"
	}

	// -o prints the longest match, as other greps do, whatever the order in
	// a|ab. In Go that would make .*? the same as .*, so a pattern that has
	// one, which no other grep -E knows, gets the matches of Go.
	m := &grepMatcher{longest: opts.Only && !lazy}
	var err error
	if m.re, err = m.compile(src); err == nil && opts.Word {
		m.words, err = m.newWords(src)
	}
	return m, err
}

// isLazy reports whether re has a repetition such as *? that prefers less.
func isLazy(re *syntax.Regexp) bool {
	switch re.Op {
	case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
		if re.Flags&syntax.NonGreedy != 0 {
			return true
		}
	}
	for _, sub := range re.Sub {
		if isLazy(sub) {
			return true
		}
	}
	return false
}

func (m *grepMatcher) compile(src string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(src)
	if err == nil && m.longest {
		re.Longest()
	}
	return re, err
}

func (m *grepMatcher) match(line string) bool {
	// Most lines have no match at all, which re finds out sooner.
	return m.re.MatchString(line) && (m.words == nil || m.words.match(line))
}

// each calls fn with each part of line that matches and is not empty.
func (m *grepMatcher) each(line string, fn func(part string)) {
	if m.words != nil {
		m.words.each(line, m.longest, fn)
		return
	}
	// Unlike FindAllString this does not collect the matches, of which a long
	// line can have millions.
	m.re.ReplaceAllStringFunc(line, func(part string) string {
		if part != "" {
			fn(part)
		}
		return ""
	})
}

// grepWords finds the matches that have no letter, digit or _ on either side,
// for -w. As that is part of the regular expressions, one that fails for its
// neighbors does not hide a shorter or a later one. The match is group 1.
type grepWords struct {
	first, later       *regexp.Regexp // at the start of the text, and after another character
	firstEnd, laterEnd *regexp.Regexp // the same for one that goes on to the end of the text
}

func (m *grepMatcher) newWords(src string) (*grepWords, error) {
	const other = `[^\pL\p{Nd}_]`
	w := &grepWords{}
	for _, r := range []struct {
		re  **regexp.Regexp
		src string
	}{
		{&w.first, `^(` + src + `)(?:$|` + other + `)`},
		{&w.later, other + `(` + src + `)(?:$|` + other + `)`},
		{&w.firstEnd, `^(` + src + `)$`},
		{&w.laterEnd, `^` + other + `(` + src + `)$`},
	} {
		var err error
		if *r.re, err = m.compile(r.src); err != nil {
			return nil, err
		}
	}
	return w, nil
}

func (w *grepWords) match(line string) bool {
	return w.first.MatchString(line) || w.later.MatchString(line)
}

func (w *grepWords) each(line string, longest bool, fn func(part string)) {
	for pos := 0; pos <= len(line); {
		// The text begins with the character before pos, so that ^ and \b
		// mean the same as in the whole line.
		text, end := line, w.firstEnd
		var m []int
		if pos == 0 {
			m = w.first.FindStringSubmatchIndex(text)
		}
		if m == nil {
			_, n := utf8.DecodeLastRuneInString(line[:pos])
			text, end = line[pos-n:], w.laterEnd
			if m = w.later.FindStringSubmatchIndex(text); m == nil {
				return
			}
		}
		from, to := m[2], m[3]
		// If the last character can be the end of the match or what follows
		// it, the whole is as long, and which one Go chooses is not defined.
		if longest && to < len(text) && m[1] == len(text) && end.MatchString(text[m[0]:]) {
			to = len(text)
		}
		if from < to {
			fn(text[from:to])
		} else {
			_, n := utf8.DecodeRuneInString(text[to:])
			to += max(n, 1)
		}
		pos = len(line) - len(text) + to
	}
}

// A grepper is one grep command at work.
type grepper struct {
	s             *Shell
	out           *textOut
	opts          *grepOpts
	matcher       *grepMatcher
	recursive     bool
	names         bool // print them
	before, after int  // how many context lines

	status  int
	matched bool   // some line was selected
	groups  bool   // a group of lines was printed, so -- comes before the next
	buf     []byte // output not yet written
}

// stopped reports whether to read no further.
func (g *grepper) stopped() bool {
	return g.out.err != nil || g.s.ctx.Err() != nil || g.opts.Quiet && g.matched
}

func (g *grepper) failed(path string, err error) {
	g.status = errf(g.out.sio, "grep", "%s: %s", path, pathErr(err))
}

// operand searches what an argument names.
func (g *grepper) operand(name string) {
	if g.recursive && name != "-" {
		info, err := os.Stat(g.s.path(name))
		if err != nil {
			g.failed(name, err)
			return
		}
		if info.IsDir() {
			g.tree(name)
			return
		}
	}
	g.input(name)
}

func (g *grepper) input(name string) {
	if st := g.s.forEachInput(g.out, []string{name}, g.search); st != 0 {
		g.status = st
	}
}

// A grepLevel is a directory that the search is in.
type grepLevel struct {
	findLevel
	info fs.FileInfo // for -R only
}

// tree searches the files below the directory path, in the order of find.
// It opens no FIFOs and devices, which might never end.
func (g *grepper) tree(path string) {
	stack := g.enter(nil, path)
	for len(stack) > 0 && !g.stopped() {
		dir := &stack[len(stack)-1]
		if len(dir.todo) == 0 {
			*dir = grepLevel{} // the array of the stack would keep it
			stack = stack[:len(stack)-1]
			continue
		}
		e := dir.todo[0]
		dir.todo = dir.todo[1:]
		file, typ := joinName(dir.path, e.Name()), e.Type()
		if typ == fs.ModeSymlink && g.opts.Follow {
			info, err := os.Stat(g.s.path(file))
			if err != nil {
				g.failed(file, err)
				continue
			}
			typ = info.Mode().Type()
		}
		switch typ {
		case fs.ModeDir:
			stack = g.enter(stack, file)
		case 0:
			g.input(file)
		}
	}
}

// enter puts the directory path on the stack, unless links have led from it to
// itself. If it cannot be read to the end, what was read counts.
func (g *grepper) enter(stack []grepLevel, path string) []grepLevel {
	level := grepLevel{}
	if g.opts.Follow {
		info, err := os.Stat(g.s.path(path))
		if err != nil {
			g.failed(path, err)
			return stack
		}
		for _, above := range stack {
			if os.SameFile(above.info, info) {
				errf(g.out.sio, "grep", "%s: warning: recursive directory loop", path)
				return stack
			}
		}
		level.info = info
	}
	entries, err := os.ReadDir(g.s.path(path)) // sorted by name
	if err != nil {
		g.failed(path, err)
	}
	level.findLevel = findLevel{path, entries}
	return append(stack, level)
}

// search searches one input.
func (g *grepper) search(name string, r io.Reader) error {
	opts := g.opts
	var in *lineReader
	binary := false
	check := g.recursive && !isStdin(name)
	switch {
	case check:
		in, binary = grepLines(r)
	case opts.Quiet || opts.FilesWith:
		in = someLines(name, r) // it stops at the first match
	default:
		in = allLines(r)
	}
	if isStdin(name) {
		name = "(standard input)"
	}
	plain := !opts.Quiet && !opts.FilesWith && !opts.Count // print lines
	context := plain && (g.before > 0 || g.after > 0)

	var before recentLines
	lineNo, count := 0, 0
	last := 0 // the last line printed
	after := 0
	for g.out.err == nil && in.next() {
		lineNo++
		if check && !binary {
			binary = strings.IndexByte(in.line, 0) >= 0
		}
		if g.matcher.match(in.line) == opts.Invert {
			switch {
			case !context || binary:
			case after > 0:
				after--
				last = lineNo
				g.print(name, '-', lineNo, in.line)
				g.flush()
			case g.before > 0:
				before.add(in.line, g.before)
			}
			continue
		}
		g.matched = true
		count++
		switch {
		case opts.Quiet:
			return nil
		case opts.FilesWith:
			fmt.Fprintln(g.out, name)
			return nil
		case opts.Count:
			continue
		case binary:
			fmt.Fprintf(g.out, "Binary file %s matches\n", name)
			return nil
		}
		if context {
			first := lineNo - len(before.lines)
			if g.groups && (last == 0 || first > last+1) {
				g.buf = append(g.buf, "--\n"...)
			}
			before.take(func(i int, line string) { g.print(name, '-', first+i, line) })
			g.groups, last, after = true, lineNo, g.after
		}
		if opts.Only && !opts.Invert {
			g.matcher.each(in.line, func(part string) { g.print(name, ':', lineNo, part) })
		} else {
			g.print(name, ':', lineNo, in.line)
		}
		g.flush()
	}
	if opts.Count && !opts.Quiet && !opts.FilesWith {
		if g.names {
			name += ":"
		} else {
			name = ""
		}
		fmt.Fprintln(g.out, name+strconv.Itoa(count))
	}
	return in.readErr()
}

// print adds a line, or a part of one, to the output. Before it come the name
// and the number, each with sep, that are asked for.
func (g *grepper) print(name string, sep byte, lineNo int, text string) {
	if g.out.err != nil {
		return
	}
	if g.names {
		g.buf = append(append(g.buf, name...), sep)
	}
	if g.opts.LineNum {
		g.buf = append(strconv.AppendInt(g.buf, int64(lineNo), 10), sep)
	}
	g.buf = append(append(g.buf, text...), '\n')
	if len(g.buf) >= 32*1024 {
		g.flush()
	}
}

// flush writes what is in buf. It is called for every line of the input, since
// the next one may take its time.
func (g *grepper) flush() {
	if len(g.buf) == 0 {
		return
	}
	g.out.Write(g.buf)
	g.buf = g.buf[:0]
}

// recentLines are the lines before the current one, for -B.
type recentLines struct {
	lines  []string
	oldest int // where the next one goes once there are enough
}

// add adds a line, in place of the oldest if there are n.
func (r *recentLines) add(line string, n int) {
	if len(r.lines) < n {
		r.lines = append(r.lines, line)
		return
	}
	r.lines[r.oldest] = line
	r.oldest = (r.oldest + 1) % n
}

// take calls fn with each line, the oldest first, and forgets them.
func (r *recentLines) take(fn func(i int, line string)) {
	for i := range r.lines {
		fn(i, r.lines[(r.oldest+i)%len(r.lines)])
	}
	clear(r.lines)
	*r = recentLines{lines: r.lines[:0]}
}

// grepLines returns the lines of a file that may be a binary one, and whether
// its start shows that it is.
func grepLines(r io.Reader) (in *lineReader, binary bool) {
	buf := bufio.NewReaderSize(r, grepHead)
	head, _ := buf.Peek(grepHead) // an error comes again with the next read
	if bytes.IndexByte(head, 0) < 0 {
		return &lineReader{r: r, buf: buf}, false
	}
	return allLines(&lineBreaker{r: buf, room: grepLongest}), true
}

// A lineBreaker reads r and puts a newline where a line would get longer than
// grepLongest.
type lineBreaker struct {
	r    io.Reader
	room int // left in this line
}

func (b *lineBreaker) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.room == 0 {
		p[0] = '\n'
		b.room = grepLongest
		return 1, nil
	}
	n, err := b.r.Read(p[:min(len(p), b.room)])
	b.room -= n
	if i := bytes.LastIndexByte(p[:n], '\n'); i >= 0 {
		b.room = grepLongest - (n - i - 1)
	}
	return n, err
}
