package shell

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode/utf8"
)

func init() {
	reg("sed", "edit text with a script", biSed)
}

// biSed is a subset of POSIX sed. Where macOS and GNU differ it does what
// makes sense of a script written for either, and what it leaves out is an
// error, so that no script silently does something else.
func biSed(s *Shell, sio *IO, args []string) int {
	opts, err := parseSedArgs(args)
	if err != nil {
		return errf(sio, "sed", "%v", err)
	}
	cmds, err := parseSed(opts.script, opts.extended)
	if err != nil {
		return errf(sio, "sed", "%v", err)
	}
	e := &sedRun{
		s:     s,
		out:   &textOut{sio: sio, cmd: "sed"},
		cmds:  cmds,
		quiet: opts.quiet || strings.HasPrefix(opts.script, "#n"),
	}
	quits := false
	for _, c := range cmds {
		quits = quits || c.name == 'q'
		for _, a := range c.addrs {
			e.ahead = e.ahead || a.kind == sedLast
		}
	}
	status := s.forEachInput(e.out, opts.files, func(name string, r io.Reader) error {
		in := newSedInput(name, r, quits)
		for e.out.err == nil && in.next() {
			e.line(sedLine{in.line, in.whole()})
		}
		return in.readErr()
	})
	e.end()
	if e.out.err == errSedStop {
		e.out.err = nil
	}
	return e.out.finish(max(status, e.status))
}

const sedUsage = "usage: sed [-nEr] [-e script] ... [script] [file ...]"

type sedOpts struct {
	quiet, extended bool
	script          string
	files           []string
}

// parseSedArgs parses the arguments itself, as parseFlags would split the
// value of -e at commas and could not say what to do instead of -i.
func parseSedArgs(args []string) (*sedOpts, error) {
	o := &sedOpts{}
	var scripts []string
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			break
		}
		if arg[1] == '-' {
			return nil, fmt.Errorf("unknown option: %s\n%s", arg, sedUsage)
		}
		for i, c := range arg[1:] {
			switch c {
			case 'n':
				o.quiet = true
				continue
			case 'E', 'r':
				o.extended = true
				continue
			case 'e':
				value := arg[i+2:]
				if value == "" {
					if len(args) == 0 {
						return nil, fmt.Errorf("-e needs a script\n%s", sedUsage)
					}
					value, args = args[0], args[1:]
				}
				scripts = append(scripts, value)
			case 'i':
				return nil, errors.New("-i is not supported: write to another file, then mv that to the first")
			case 'f':
				return nil, errors.New("-f is not supported: give the script as an argument")
			default:
				return nil, fmt.Errorf("unknown option: -%c\n%s", c, sedUsage)
			}
			break
		}
	}
	if scripts == nil {
		if len(args) == 0 {
			return nil, errors.New(sedUsage)
		}
		scripts, args = args[:1], args[1:]
	}
	o.script, o.files = strings.Join(scripts, "\n"), args
	return o, nil
}

// sedInput gives the lines of one input and whether each had its newline.
type sedInput struct {
	*lineReader
	last *sedLastByte
}

// newSedInput reads ahead in standard input only if the script has no q,
// which leaves the rest to the next command.
func newSedInput(name string, r io.Reader, quits bool) sedInput {
	last := &sedLastByte{r: r}
	if quits {
		return sedInput{someLines(name, last), last}
	}
	return sedInput{allLines(last), last}
}

func (in sedInput) whole() bool {
	if in.buf != nil {
		return in.err == nil
	}
	return in.last.b == '\n'
}

// sedLastByte remembers the last byte read from r. A lineReader that does not
// read ahead does not tell whether the last line had a newline.
type sedLastByte struct {
	r io.Reader
	b byte
}

func (l *sedLastByte) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 && n <= len(p) {
		l.b = p[n-1]
	}
	return n, err
}

type sedLine struct {
	text  string
	whole bool // it had a newline
}

// sedCmd is one command of a script. A script is a flat list of them, so that
// groups in groups, however deep, take no stack.
type sedCmd struct {
	name  byte
	addrs []sedAddr // none, one, or the two of a range
	not   bool      // selects the lines that addrs do not
	open  bool      // in a range whose end is still to come

	end int // {: the index of the command after the group

	// s
	re     *sedRegexp // nil for the last one used
	repl   []sedPart
	nth    int // the first match to replace, from 1
	global bool
	print  bool

	chars map[string]string // y
}

type sedAddrKind int

const (
	sedNumber sedAddrKind = iota
	sedLast               // $
	sedMatch
)

type sedAddr struct {
	kind   sedAddrKind
	number int
	re     *sedRegexp // nil for the last one used
}

// sedPart is a piece of a replacement: text, or a group of the match, of
// which 0 is all of it.
type sedPart struct {
	text  string
	group int // -1 for text
}

// errSedStop is the error of the output after q or a failure, which is what
// stops forEachInput before it opens another file.
var errSedStop = errors.New("sed: stop")

// sedRun is a script at work.
type sedRun struct {
	s      *Shell
	out    *textOut
	cmds   []sedCmd
	quiet  bool // -n
	status int

	ahead   bool       // the script has a $, so a line waits until the next is read
	waits   bool       // there is a line in waiting
	waiting sedLine    // the line read last
	number  int        // of the current line, over all files
	atEnd   bool       // the current line is the last
	re      *sedRegexp // the last one used
	owed    bool       // what was written last lacks its newline
}

// line takes the next line of the input.
func (e *sedRun) line(l sedLine) {
	if e.ahead {
		waits := e.waits
		e.waits, e.waiting, l = true, l, e.waiting
		if !waits {
			return
		}
	}
	e.edit(l)
}

// end is called after the last line.
func (e *sedRun) end() {
	if e.waits && e.out.err == nil {
		e.atEnd = true
		e.edit(e.waiting)
	}
}

// edit runs the script on one line.
func (e *sedRun) edit(l sedLine) {
	e.number++
	if e.owed { // a file ended without a newline, but another followed
		e.owed = false
		io.WriteString(e.out, "\n")
	}
	quit := false
	for i := 0; i < len(e.cmds) && !quit; i++ {
		c := &e.cmds[i]
		selected := e.selects(c, l.text) != c.not
		if e.out.err != nil {
			return
		}
		if !selected {
			if c.name == '{' {
				i = c.end - 1
			}
			continue
		}
		switch c.name {
		case 'd':
			return
		case 'p':
			e.write(l.text, l.whole)
		case '=':
			e.write(strconv.Itoa(e.number), true)
		case 'q':
			quit = true
		case 's':
			text, changed := e.substitute(c, l.text)
			if changed {
				l.text = text
				if c.print {
					e.write(l.text, l.whole)
				}
			}
		case 'y':
			l.text = c.translate(l.text)
		}
		if e.out.err != nil {
			return
		}
	}
	if !e.quiet {
		e.write(l.text, l.whole)
	}
	if quit {
		e.stop()
	}
}

// write writes a line, after the newline that the one before may lack.
func (e *sedRun) write(text string, whole bool) {
	if e.owed {
		text = "\n" + text
	}
	if whole {
		text += "\n"
	}
	e.owed = !whole
	io.WriteString(e.out, text)
}

func (e *sedRun) stop() {
	if e.out.err == nil {
		e.out.err = errSedStop
	}
}

// fail reports an error that shows only once the script runs.
func (e *sedRun) fail(format string, args ...any) {
	e.status = errf(e.out.sio, "sed", format, args...)
	e.stop()
}

// selects reports whether the addresses of c select the current line, which
// is now text. The end of a range is looked for from the line after its first
// on, and a number that is not after the first ends it at once.
func (e *sedRun) selects(c *sedCmd, text string) bool {
	if len(c.addrs) == 0 {
		return true
	}
	if len(c.addrs) == 1 {
		return e.at(&c.addrs[0], text)
	}
	to := &c.addrs[1]
	if c.open {
		if to.kind == sedNumber {
			// In a group the command may not have seen the line of that number.
			c.open = e.number < to.number
			return e.number <= to.number
		}
		c.open = !e.at(to, text)
		return true
	}
	if !e.at(&c.addrs[0], text) {
		return false
	}
	c.open = to.kind != sedNumber || e.number < to.number
	return true
}

func (e *sedRun) at(a *sedAddr, text string) bool {
	switch a.kind {
	case sedNumber:
		return e.number == a.number
	case sedLast:
		return e.atEnd
	}
	re := e.use(a.re)
	return re != nil && re.start.MatchString(text)
}

// use returns re, or the last one used if re is nil, or nil if there is none.
func (e *sedRun) use(re *sedRegexp) *sedRegexp {
	if re != nil {
		e.re = re
	} else if e.re == nil {
		e.fail("an empty pattern stands for the last one used, but there was none")
	}
	return e.re
}

// substitute returns text after c, an s, and whether it replaced anything.
func (e *sedRun) substitute(c *sedCmd, text string) (string, bool) {
	re := e.use(c.re)
	if re == nil {
		return "", false
	}
	var b strings.Builder
	copied := 0      // how much of text is in b
	matchEnd := -1   // of the last match
	count := 0       // of matches
	find := re.start // at pos
	for pos := 0; pos <= len(text) && e.s.ctx.Err() == nil; find = re.later {
		m := find.FindStringSubmatchIndex(text[pos:])
		if m == nil {
			break
		}
		from, to := pos+m[0], pos+m[1]
		// Nothing matches between a match and the character after it.
		if from != to || from != matchEnd {
			matchEnd = to
			count++
			if count >= c.nth {
				b.WriteString(text[copied:from])
				if !e.expand(&b, c.repl, text[pos:], m) {
					return "", false
				}
				copied = to
				if !c.global {
					break
				}
			}
		}
		pos = to
		if from == to {
			_, n := utf8.DecodeRuneInString(text[to:])
			pos += max(n, 1)
		}
	}
	if count < c.nth {
		return "", false
	}
	b.WriteString(text[copied:])
	return b.String(), true
}

// expand appends the replacement for the match m in text. It fails if a group
// does not exist, which for an empty pattern cannot be known before.
func (e *sedRun) expand(b *strings.Builder, repl []sedPart, text string, m []int) bool {
	for _, p := range repl {
		switch {
		case p.group < 0:
			b.WriteString(p.text)
		case 2*p.group >= len(m):
			e.fail("\\%d in the replacement: the last pattern used has no such group", p.group)
			return false
		case m[2*p.group] >= 0:
			b.WriteString(text[m[2*p.group]:m[2*p.group+1]])
		}
	}
	return true
}

// translate does a y.
func (c *sedCmd) translate(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); {
		_, n := utf8.DecodeRuneInString(text[i:])
		char := text[i : i+n]
		if to, ok := c.chars[char]; ok {
			char = to
		}
		b.WriteString(char)
		i += n
	}
	return b.String()
}

// sedParser parses a script, all of it before anything is read.
type sedParser struct {
	src      string
	pos      int
	extended bool
	cmds     []sedCmd
	groups   []sedGroup // those not yet closed
}

type sedGroup struct{ cmd, pos int }

func parseSed(script string, extended bool) ([]sedCmd, error) {
	p := &sedParser{src: script, extended: extended}
	for p.skip(" \t\n;"); p.pos < len(p.src); p.skip(" \t\n;") {
		if err := p.command(); err != nil {
			return nil, err
		}
	}
	if n := len(p.groups); n > 0 {
		return nil, p.fail(p.groups[n-1].pos, "{ without }")
	}
	return p.cmds, nil
}

// fail returns an error about what is at pos.
func (p *sedParser) fail(pos int, format string, args ...any) error {
	before := p.src[:pos]
	line := strings.Count(before, "\n")
	char := utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1
	where := fmt.Sprintf("character %d of the script", char)
	if strings.Contains(p.src, "\n") {
		where = fmt.Sprintf("line %d of the script, character %d", line+1, char)
	}
	return fmt.Errorf("%s: %s", where, fmt.Sprintf(format, args...))
}

func (p *sedParser) skip(chars string) {
	for p.pos < len(p.src) && strings.IndexByte(chars, p.src[p.pos]) >= 0 {
		p.pos++
	}
}

// peek returns the next byte of the script, or 0 at its end.
func (p *sedParser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

// char returns the next character of the script and moves on, or "" at the
// end. A byte that is not UTF-8 counts as a character.
func (p *sedParser) char() string {
	_, n := utf8.DecodeRuneInString(p.src[p.pos:])
	p.pos += n
	return p.src[p.pos-n : p.pos]
}

func (p *sedParser) command() error {
	start := p.pos
	if p.peek() == '#' {
		p.comment()
		return nil
	}
	var c sedCmd
	if err := p.addresses(&c); err != nil {
		return err
	}
	at := p.pos
	name := p.char()
	if name == "" || name == "\n" || name == ";" {
		return p.fail(at, "a command is missing")
	}
	c.name = name[0]
	switch name {
	case "{":
		p.groups = append(p.groups, sedGroup{len(p.cmds), start})
		p.cmds = append(p.cmds, c)
		return nil
	case "}":
		if c.addrs != nil || c.not {
			return p.fail(start, "} takes no address")
		}
		n := len(p.groups)
		if n == 0 {
			return p.fail(at, "} without {")
		}
		p.cmds[p.groups[n-1].cmd].end = len(p.cmds)
		p.groups = p.groups[:n-1]
		return p.commandEnd()
	case "#":
		return p.fail(start, "a comment takes no address")
	case "p", "d", "=":
	case "q":
		if len(c.addrs) == 2 {
			return p.fail(start, "q takes one address, not a range")
		}
	case "s":
		if err := p.substitution(&c); err != nil {
			return err
		}
	case "y":
		if err := p.transliteration(&c); err != nil {
			return err
		}
	default:
		if strings.Contains("abcDeFgGhHilnNPQrRtTvwWxz:", name) {
			return p.fail(at, "the command %s is not supported", name)
		}
		return p.fail(at, "there is no command %q", name)
	}
	p.cmds = append(p.cmds, c)
	return p.commandEnd()
}

func (p *sedParser) comment() {
	if n := strings.IndexByte(p.src[p.pos:], '\n'); n >= 0 {
		p.pos += n
	} else {
		p.pos = len(p.src)
	}
}

// commandEnd checks that nothing else follows a command. As in GNU sed, } and
// a comment may.
func (p *sedParser) commandEnd() error {
	p.skip(" \t")
	at := p.pos
	switch c := p.char(); c {
	case "", "\n", ";":
	case "}", "#":
		p.pos = at
	default:
		return p.fail(at, "unexpected %q after a command", c)
	}
	return nil
}

func (p *sedParser) addresses(c *sedCmd) error {
	start := p.pos
	a, ok, err := p.address()
	if err != nil {
		return err
	}
	if ok {
		if a.kind == sedNumber && a.number == 0 {
			return p.fail(start, "there is no line 0")
		}
		c.addrs = append(c.addrs, a)
		p.skip(" \t")
		if p.peek() == ',' {
			p.pos++
			p.skip(" \t")
			at := p.pos
			a, ok, err := p.address()
			if err != nil {
				return err
			}
			if !ok {
				return p.fail(at, "the second address must be a number, $ or a pattern")
			}
			c.addrs = append(c.addrs, a)
			p.skip(" \t")
		}
	}
	if p.peek() == '!' {
		c.not = true
		p.pos++
		p.skip(" \t")
		if p.peek() == '!' {
			return p.fail(p.pos, "more than one !")
		}
	}
	return nil
}

// address parses an address, if there is one.
func (p *sedParser) address() (a sedAddr, ok bool, err error) {
	switch c := p.peek(); {
	case c >= '0' && c <= '9':
		return sedAddr{kind: sedNumber, number: p.number()}, true, nil
	case c == '$':
		p.pos++
		return sedAddr{kind: sedLast}, true, nil
	case c != '/' && c != '\\':
		return a, false, nil
	case c == '\\':
		p.pos++
	}
	delim, err := p.delimiter()
	if err != nil {
		return a, false, err
	}
	start := p.pos
	pat, err := p.pattern(delim)
	if err != nil {
		return a, false, err
	}
	fold := p.peek() == 'I'
	if fold {
		p.pos++
	}
	re, err := p.compile(start, pat, fold)
	return sedAddr{kind: sedMatch, re: re}, true, err
}

// number parses digits. No input has as many lines as the largest int, which
// is what a number too large for one becomes.
func (p *sedParser) number() int {
	n := 0
	for ; p.peek() >= '0' && p.peek() <= '9'; p.pos++ {
		if n > (math.MaxInt-9)/10 {
			n = math.MaxInt / 10
			continue
		}
		n = n*10 + int(p.peek()-'0')
	}
	return n
}

func (p *sedParser) delimiter() (string, error) {
	at := p.pos
	delim := p.char()
	if delim == "" || delim == "\n" || delim == "\\" {
		return "", p.fail(at, "a delimiter such as / is missing")
	}
	return delim, nil
}

// pattern reads a regular expression up to delim, which has been read once.
// A delimiter in it after a backslash loses that, and then means what it does
// without one: in s|a\|b|| the pattern is a|b. In brackets it needs none, and
// one there is part of the set. Both are so in macOS and GNU sed.
func (p *sedParser) pattern(delim string) (string, error) {
	start := p.pos
	var b strings.Builder
	for {
		at := p.pos
		switch c := p.char(); c {
		case "", "\n":
			return "", p.fail(start, "the pattern has no closing %s", delim)
		case delim:
			return b.String(), nil
		case "\\":
			next := p.char()
			if next == "" || next == "\n" {
				return "", p.fail(at, "\\ at the end of a line of the pattern")
			}
			if next != delim {
				b.WriteString(c)
			}
			b.WriteString(next)
		case "[":
			n := sedBracketEnd(p.src[p.pos:])
			if n < 0 || strings.Contains(p.src[p.pos:p.pos+n], "\n") {
				return "", p.fail(at, "[ without ] in the pattern")
			}
			p.pos += n
			b.WriteString(p.src[at:p.pos])
		default:
			b.WriteString(c)
		}
	}
}

// compile compiles pat, which starts at pos. An empty one gives nil.
func (p *sedParser) compile(pos int, pat string, fold bool) (*sedRegexp, error) {
	if pat == "" {
		if fold {
			return nil, p.fail(pos, "an empty pattern, for the last one used, takes no I")
		}
		return nil, nil
	}
	re, err := compileSed(pat, p.extended, fold)
	if err != nil {
		return nil, p.fail(pos, "pattern %s: %v", pat, err)
	}
	return re, nil
}

func (p *sedParser) substitution(c *sedCmd) error {
	delim, err := p.delimiter()
	if err != nil {
		return err
	}
	start := p.pos
	pat, err := p.pattern(delim)
	if err != nil {
		return err
	}
	at := p.pos
	if c.repl, err = p.replacement(delim); err != nil {
		return err
	}
	fold, err := p.flags(c)
	if err != nil {
		return err
	}
	if c.re, err = p.compile(start, pat, fold); err != nil {
		return err
	}
	for _, part := range c.repl {
		if c.re != nil && part.group > c.re.start.NumSubexp() {
			return p.fail(at, "\\%d in the replacement: the pattern has no such group", part.group)
		}
	}
	return nil
}

func (p *sedParser) replacement(delim string) ([]sedPart, error) {
	start := p.pos
	var parts []sedPart
	var text strings.Builder
	group := func(n int) {
		if text.Len() > 0 {
			parts = append(parts, sedPart{text.String(), -1})
			text.Reset()
		}
		parts = append(parts, sedPart{group: n})
	}
	for {
		at := p.pos
		switch c := p.char(); c {
		case "":
			return nil, p.fail(start, "the replacement has no closing %s", delim)
		case "\n":
			return nil, p.fail(at, "a new line in the replacement needs a \\ before it")
		case delim:
			if text.Len() > 0 {
				parts = append(parts, sedPart{text.String(), -1})
			}
			return parts, nil
		case "&":
			group(0)
		case "\\":
			next := p.char()
			if next != delim && next >= "1" && next <= "9" {
				group(int(next[0] - '0'))
				continue
			}
			t, ok := sedEscape(next, delim)
			if !ok {
				return nil, p.fail(at, "\\%s in the replacement is not supported", next)
			}
			text.WriteString(t)
		default:
			text.WriteString(c)
		}
	}
}

// sedEscape returns what the character next stands for after a backslash in
// text: itself, but for n, t and r. It fails for other letters and digits, which
// mean something else to one sed or another.
func sedEscape(next, delim string) (string, bool) {
	switch {
	case next == "":
		return "", false
	case next == delim:
	case next == "n":
		return "\n", true
	case next == "t":
		return "\t", true
	case next == "r":
		return "\r", true
	case sedAlnum(rune(next[0])):
		return "", false
	}
	return next, true
}

func sedAlnum(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func (p *sedParser) flags(c *sedCmd) (fold bool, err error) {
	for {
		p.skip(" \t")
		switch f := p.peek(); {
		case f == 'g' && c.global, f == 'p' && c.print, f >= '0' && f <= '9' && c.nth > 0:
			return false, p.fail(p.pos, "s has this flag twice")
		case f == 'g':
			c.global = true
		case f == 'p':
			c.print = true
		case f == 'i' || f == 'I':
			fold = true
		case f >= '0' && f <= '9':
			at := p.pos
			if c.nth = p.number(); c.nth == 0 {
				return false, p.fail(at, "there is no match 0")
			}
			continue
		case f != 0 && strings.IndexByte("wemM", f) >= 0:
			return false, p.fail(p.pos, "the flag %c of s is not supported", f)
		default:
			c.nth = max(c.nth, 1)
			return fold, nil
		}
		p.pos++
	}
}

func (p *sedParser) transliteration(c *sedCmd) error {
	start := p.pos
	delim, err := p.delimiter()
	if err != nil {
		return err
	}
	from, err := p.characters(delim)
	if err != nil {
		return err
	}
	to, err := p.characters(delim)
	if err != nil {
		return err
	}
	if len(from) != len(to) {
		return p.fail(start, "y with %d characters and %d to replace them", len(from), len(to))
	}
	c.chars = map[string]string{}
	for i, char := range from {
		if _, ok := c.chars[char]; !ok { // the first counts, as in GNU sed
			c.chars[char] = to[i]
		}
	}
	return nil
}

// characters reads one of the lists of a y.
func (p *sedParser) characters(delim string) ([]string, error) {
	start := p.pos
	var chars []string
	for {
		at := p.pos
		switch c := p.char(); c {
		case "", "\n":
			return nil, p.fail(start, "the characters of y have no closing %s", delim)
		case delim:
			return chars, nil
		case "\\":
			next := p.char()
			t, ok := sedEscape(next, delim)
			// The others are two characters to macOS and one to GNU.
			if !ok || t == next && next != delim && next != "\\" {
				return nil, p.fail(at, "\\%s in y is not supported", strings.TrimSuffix(next, "\n"))
			}
			chars = append(chars, t)
		default:
			chars = append(chars, c)
		}
	}
}

// sedRegexp is a pattern of a script in Go's syntax.
type sedRegexp struct {
	start *regexp.Regexp // for a match from the start of the line on
	later *regexp.Regexp // for one in the rest of it, where no ^ matches
}

// sedMaxRepeat is the largest count that Go's regexp takes in {n}. POSIX asks
// for 255.
const sedMaxRepeat = 1000

// compileSed translates a POSIX regular expression, a basic one unless
// extended is set. Every literal character that is not a letter or a digit is
// written as its number, so nothing in pat can become a feature of Go's.
//
// Two things differ from POSIX. A byte that is not UTF-8 is a character that
// only . and sets match. And the match is the longest of the leftmost, as in
// POSIX, but where there are several ways to divide it among the groups, Go
// does not always choose that of POSIX: \(a*\)\{0,2\} leaves the group empty.
func compileSed(pat string, extended, fold bool) (*sedRegexp, error) {
	t := sedTranslator{pat: pat, extended: extended}
	if err := t.translate(); err != nil {
		return nil, err
	}
	flags := "(?s)" // . matches a newline, which s can put in a line
	if fold {
		flags = "(?si)"
	}
	compile := func(src string) (*regexp.Regexp, error) {
		re, err := regexp.Compile(flags + src)
		if err != nil {
			var se *syntax.Error
			if errors.As(err, &se) {
				err = errors.New(se.Code.String()) // the rest shows the translation
			}
			return nil, err
		}
		re.Longest()
		return re, nil
	}
	src := string(t.out)
	start, err := compile(src)
	if err != nil {
		return nil, err
	}
	re := &sedRegexp{start, start}
	// Nothing else gives \A, as a literal backslash is a number too.
	if strings.Contains(src, `\A`) {
		re.later, err = compile(strings.ReplaceAll(src, `\A`, `[^\x00-\x{10FFFF}]`))
	}
	return re, err
}

// sedBefore is what comes before a repetition such as *.
type sedBefore int

const (
	sedNothing sedBefore = iota // the start, \( or \|
	sedAnchor                   // ^
	sedAtom
	sedRepeat   // * + or ?, which is the last character of out
	sedInterval // {n,m}
)

type sedTranslator struct {
	pat      string // what is left to translate
	extended bool
	depth    int // of groups
	before   sedBefore
	out      []byte
}

func (t *sedTranslator) translate() error {
	for t.pat != "" {
		op, lit, err := t.token()
		if err != nil {
			return err
		}
		switch op {
		case 0:
			t.literal(lit)
			t.before = sedAtom
		case '.':
			t.out = append(t.out, '.')
			t.before = sedAtom
		case '^':
			t.out = append(t.out, `\A`...)
			t.before = sedAnchor
		case '$':
			t.out = append(t.out, '$')
			t.before = sedAnchor
		case '(':
			t.out = append(t.out, '(')
			t.depth++
			t.before = sedNothing
		case ')':
			if t.depth == 0 {
				return errors.New(`\) without \(`)
			}
			t.out = append(t.out, ')')
			t.depth--
			t.before = sedAtom
		case '|':
			t.out = append(t.out, '|')
			t.before = sedNothing
		case '[':
			if err := t.bracket(); err != nil {
				return err
			}
			t.before = sedAtom
		default:
			if err := t.repeat(op); err != nil {
				return err
			}
		}
	}
	if t.depth > 0 {
		return errors.New("a group is not closed")
	}
	return nil
}

// token takes the next operator, or else a literal character, from pat.
func (t *sedTranslator) token() (op, lit rune, err error) {
	c, n := utf8.DecodeRuneInString(t.pat)
	if c == utf8.RuneError && n == 1 {
		return 0, 0, errors.New("it is not UTF-8")
	}
	t.pat = t.pat[n:]
	switch {
	case c == '\\':
		return t.escaped()
	case c == '.' || c == '[':
		return c, 0, nil
	case c == '*':
		if !t.extended && t.before <= sedAnchor {
			return 0, c, nil
		}
		return c, 0, nil
	case c == '^':
		if t.extended || t.before == sedNothing {
			return c, 0, nil
		}
	case c == '$':
		if t.extended || t.pat == "" || strings.HasPrefix(t.pat, `\)`) || strings.HasPrefix(t.pat, `\|`) {
			return c, 0, nil
		}
	case !t.extended:
	case c == '(' || c == '|' || c == '+' || c == '?':
		return c, 0, nil
	case c == ')' && t.depth > 0:
		return c, 0, nil
	case c == '{' && t.pat != "" && (t.pat[0] == ',' || t.pat[0] >= '0' && t.pat[0] <= '9'):
		// Otherwise it is literal, as in macOS; it is an error in GNU sed.
		return c, 0, nil
	}
	return 0, c, nil
}

// escaped takes what follows a backslash.
func (t *sedTranslator) escaped() (op, lit rune, err error) {
	c, n := utf8.DecodeRuneInString(t.pat)
	if c == utf8.RuneError && n <= 1 {
		return 0, 0, errors.New(`\ without a character after it`)
	}
	t.pat = t.pat[n:]
	switch {
	case c == 'n':
		return 0, '\n', nil
	case c == 't':
		return 0, '\t', nil
	case c == 'r':
		return 0, '\r', nil
	case c >= '1' && c <= '9':
		return 0, 0, fmt.Errorf(`the back-reference \%c is not supported`, c)
	case sedAlnum(c), strings.ContainsRune("<>`'", c):
		// Such as \w and \<, which mean something to GNU sed and are literal
		// in that of macOS.
		return 0, 0, fmt.Errorf(`\%c is not supported`, c)
	case !t.extended && (c == '+' || c == '?') && t.before <= sedAnchor:
		return 0, c, nil
	case !t.extended && strings.ContainsRune("(){|+?", c):
		return c, 0, nil
	}
	return 0, c, nil
}

func (t *sedTranslator) repeat(op rune) error {
	switch {
	case t.before <= sedAnchor:
		return fmt.Errorf("nothing before %c to repeat", op)
	case t.before == sedInterval || t.before == sedRepeat && op == '{':
		return errors.New("a repetition of a repetition")
	case op == '{':
		t.before = sedInterval
		return t.interval()
	case t.before == sedRepeat:
		// GNU sed takes a** and a+*. In Go a second ? or + changes the first.
		if last := &t.out[len(t.out)-1]; rune(*last) != op {
			*last = '*'
		}
		return nil
	}
	t.out = append(t.out, byte(op))
	t.before = sedRepeat
	return nil
}

// interval translates what follows a {.
func (t *sedTranslator) interval() error {
	end := `\}`
	if t.extended {
		end = "}"
	}
	counts, rest, ok := strings.Cut(t.pat, end)
	if !ok {
		return errors.New("{ without }")
	}
	t.pat = rest
	from, to, isRange := strings.Cut(counts, ",")
	if from == "" && to != "" {
		from = "0" // as in GNU sed
	}
	lo, ok := sedCount(from)
	hi := lo
	if ok && isRange && to != "" {
		hi, ok = sedCount(to)
	}
	if !ok || lo > hi {
		return fmt.Errorf("bad repetition count {%s}", counts)
	}
	if hi > sedMaxRepeat {
		return fmt.Errorf("a repetition count over %d", sedMaxRepeat)
	}
	if isRange && to == "" {
		t.out = fmt.Appendf(t.out, "{%d,}", lo)
	} else {
		t.out = fmt.Appendf(t.out, "{%d,%d}", lo, hi)
	}
	return nil
}

func sedCount(s string) (int, bool) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if errors.Is(err, strconv.ErrRange) {
		return math.MaxInt, true
	}
	return n, err == nil
}

// sedBracketEnd returns the length of the bracket expression that s is the rest
// of after its [, or -1 if it does not end.
func sedBracketEnd(s string) int {
	i := 0
	if strings.HasPrefix(s, "^") {
		i++
	}
	if strings.HasPrefix(s[i:], "]") {
		i++
	}
	for i < len(s) {
		if s[i] == ']' {
			return i + 1
		}
		if name, ok := sedBracketName(s[i:]); ok {
			if name == "" {
				return -1
			}
			i += len(name)
			continue
		}
		i++
	}
	return -1
}

// sedBracketName returns what s starts with if that is a name in a bracket
// expression, such as [:alpha:], [.x.] or [=x=]. It is empty if it has no end.
func sedBracketName(s string) (string, bool) {
	if len(s) < 2 || s[0] != '[' || strings.IndexByte(":.=", s[1]) < 0 {
		return "", false
	}
	n := strings.Index(s[2:], s[1:2]+"]")
	if n < 0 {
		return "", true
	}
	return s[:2+n+2], true
}

// sedClass returns a character class of POSIX, or "" for any other name.
// Letters are those of all languages, as elsewhere in a UTF-8 locale.
func sedClass(name string) string {
	switch name {
	case "[:alpha:]":
		return `\p{L}`
	case "[:digit:]":
		return `0-9`
	case "[:alnum:]":
		return `\p{L}0-9`
	case "[:lower:]":
		return `\p{Ll}`
	case "[:upper:]":
		return `\p{Lu}`
	case "[:punct:]":
		return `\p{P}$+<=>^` + "`" + `|~`
	case "[:graph:]":
		return `\p{L}\p{M}\p{N}\p{P}\p{S}`
	case "[:print:]":
		return `\p{L}\p{M}\p{N}\p{P}\p{S}\p{Zs}`
	case "[:blank:]":
		return ` \t`
	case "[:space:]":
		return `\t-\r\p{Z}`
	case "[:cntrl:]":
		return `\p{Cc}`
	case "[:xdigit:]":
		return `0-9A-Fa-f`
	}
	return ""
}

// bracket translates a bracket expression, after its [. A backslash in one is
// literal, but \n, \t and \r are what they are elsewhere, as in GNU sed, and \\ is
// one backslash, which makes no difference but for \\n.
func (t *sedTranslator) bracket() error {
	n := sedBracketEnd(t.pat)
	if n < 0 {
		return errors.New("[ without ]")
	}
	set := t.pat[:n-1]
	t.pat = t.pat[n:]
	t.out = append(t.out, '[')
	if strings.HasPrefix(set, "^") {
		t.out = append(t.out, '^')
		set = set[1:]
	}
	for afterRange := false; set != ""; {
		if afterRange && set[0] == '-' && set != "-" {
			return errors.New("- after a range in brackets")
		}
		afterRange = false
		if name, ok := sedBracketName(set); ok {
			class := sedClass(name)
			if class == "" {
				return fmt.Errorf("%s is not supported", name)
			}
			t.out = append(t.out, class...)
			set = set[len(name):]
			if len(set) > 1 && set[0] == '-' {
				return fmt.Errorf("a range that starts with %s", name)
			}
			continue
		}
		from, err := sedBracketRune(&set)
		if err != nil {
			return err
		}
		to := from
		if len(set) > 1 && set[0] == '-' {
			set = set[1:]
			if name, ok := sedBracketName(set); ok {
				return fmt.Errorf("a range that ends with %s", name)
			}
			if to, err = sedBracketRune(&set); err != nil {
				return err
			}
			if from > to {
				return fmt.Errorf("the range %c-%c is empty", from, to)
			}
			afterRange = true
		}
		t.literal(from)
		if from != to {
			t.out = append(t.out, '-')
			t.literal(to)
		}
	}
	t.out = append(t.out, ']')
	return nil
}

// sedBracketRune takes a character of a bracket expression from set.
func sedBracketRune(set *string) (rune, error) {
	s := *set
	for _, e := range []struct {
		text string
		c    rune
	}{{`\n`, '\n'}, {`\t`, '\t'}, {`\r`, '\r'}, {`\\`, '\\'}} {
		if strings.HasPrefix(s, e.text) {
			*set = s[len(e.text):]
			return e.c, nil
		}
	}
	c, n := utf8.DecodeRuneInString(s)
	if c == utf8.RuneError && n <= 1 {
		return 0, errors.New("it is not UTF-8")
	}
	*set = s[n:]
	return c, nil
}

func (t *sedTranslator) literal(c rune) {
	if sedAlnum(c) {
		t.out = append(t.out, byte(c))
	} else {
		t.out = fmt.Appendf(t.out, `\x{%X}`, c)
	}
}
