package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

func init() {
	reg("more", "show text a screen at a time", biMore)
}

func biMore(s *Shell, sio *IO, args []string) int {
	names, ok := parseFlags("more", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	if s.term != nil && len(names) == 0 && s.term.Is(rawReader(sio.in)) {
		errf(sio, "more", "name a file, or put more at the end of a pipe")
		return 2
	}
	out := &textOut{sio: sio, cmd: "more"}
	if s.term == nil || !s.term.Is(rawWriter(sio.out)) {
		return out.finish(s.forEachInput(out, names, func(name string, r io.Reader) error {
			_, err := io.Copy(out, r)
			return err
		}))
	}
	w := bufio.NewWriter(out)
	p := &pager{
		s:    s,
		out:  w,
		text: &heldText{s: s, sio: sio, w: w, names: names, headers: len(names) > 1, most: maxHeld},
	}
	if len(names) == 0 {
		p.text.names = []string{"-"}
	}
	err := p.run()
	w.Flush()
	p.text.closeFile()
	if p.prompted {
		io.WriteString(rawWriter(sio.out), eraseLine) // even after an interrupt
	}
	if s.ctx.Err() != nil || errors.Is(err, ErrInterrupted) {
		return statusInterrupted
	}
	if err != nil && err != errGone {
		p.text.failed = append(p.text.failed, "keyboard: "+pathErr(err))
	}
	// Only now, as they would have moved the text on the screen.
	for _, msg := range p.text.failed {
		errf(sio, "more", "%s", msg)
	}
	return out.finish(min(len(p.text.failed), 1))
}

const (
	// maxHeld is about how much text more keeps for going back. An input can be
	// endless. Of a longer one it forgets the start.
	maxHeld = 64 << 20

	// maxHeldLine is where a longer line is broken in two.
	maxHeldLine = 64 << 10
)

// heldText is the text that more shows: the lines of its files, as far as they
// have been read. It reads no further than it is asked to.
type heldText struct {
	s       *Shell
	sio     *IO
	w       *bufio.Writer // what to flush before waiting for input
	names   []string      // of the files not opened yet
	headers bool          // print the names of the files
	failed  []string      // what went wrong in reading them

	in    *bufio.Reader // the file being read, or nil
	name  string
	file  io.Closer // or nil
	atEnd bool      // there is no more to read

	lines []string
	first int // the number of lines[0]; those before it are forgotten
	size  int // of lines, in bytes
	most  int // that size may be
}

// lineSize is what a line takes in memory, about.
func lineSize(line string) int { return len(line) + 16 }

// line returns line n, counted from 0, or false if there are not so many. It
// reads as far as that. n must not be less than first.
func (t *heldText) line(n int) (string, bool) {
	for n >= t.first+len(t.lines) {
		if !t.read() {
			return "", false
		}
	}
	return t.lines[n-t.first], true
}

func (t *heldText) end() int { return t.first + len(t.lines) }

func (t *heldText) add(line string) {
	t.lines = append(t.lines, line)
	t.size += lineSize(line)
	if t.size <= t.most {
		return
	}
	n := 0
	for ; n < len(t.lines)-1 && t.size > t.most/2; n++ {
		t.size -= lineSize(t.lines[n])
	}
	t.lines = slices.Clone(t.lines[n:])
	t.first += n
}

// read adds at least one line, or reports false at the end of the last file.
func (t *heldText) read() bool {
	for !t.atEnd {
		if t.in == nil {
			t.open()
			if t.in != nil && t.headers {
				const rule = "::::::::::::::"
				t.add(rule)
				t.add(t.name)
				t.add(rule)
				return true
			}
			continue
		}
		data, err := t.in.ReadSlice('\n')
		full := err == bufio.ErrBufferFull
		line, whole := strings.CutSuffix(string(data), "\n")
		if whole {
			line = strings.TrimSuffix(line, "\r")
		}
		if err != nil && !full {
			if err != io.EOF {
				name := t.name
				if isStdin(name) {
					name = "standard input"
				}
				t.failed = append(t.failed, name+": "+pathErr(err))
			}
			t.closeFile()
			if t.s.ctx.Err() != nil {
				t.atEnd = true
			}
		}
		if whole || full || line != "" {
			t.add(line)
			return true
		}
	}
	return false
}

// open opens the next file, or sets atEnd if there is none.
func (t *heldText) open() {
	if len(t.names) == 0 {
		t.atEnd = true
		return
	}
	t.name, t.names = t.names[0], t.names[1:]
	r := t.sio.in
	if !isStdin(t.name) {
		f, err := t.s.open(t.name)
		if err != nil {
			t.failed = append(t.failed, t.name+": "+pathErr(err))
			return
		}
		r, t.file = f, f
	}
	t.in = bufio.NewReaderSize(flushFirst{r, t.w}, maxHeldLine)
}

func (t *heldText) closeFile() {
	if t.file != nil {
		t.file.Close()
	}
	t.in, t.file = nil, nil
}

const (
	clearScreen = "\x1b[H\x1b[J"
	eraseLine   = "\r\x1b[K"
	reverse     = "\x1b[7m"
	normal      = "\x1b[m"
)

const moreHelp = `Space, f, Page Down   the next screen
b, Page Up            the screen before
d, u                  half a screen down, or up
Return, j, Down       the next line
k, Up                 the line before
g, Home               the start
G, End                the end
/pattern              search forward; the pattern is one of grep
?pattern              search backward
n, N                  search again, or in the other direction
h                     this help
q                     quit`

// A place is where a row of the screen begins in the text: a line, and a row
// of those it takes up.
type place struct{ line, row int }

func (a place) before(b place) bool {
	return a.line < b.line || a.line == b.line && a.row < b.row
}

// pager shows a text. The last line of the screen is for the prompt, and the
// others are its page.
type pager struct {
	s    *Shell
	out  *bufio.Writer
	text *heldText

	height, width int   // of the page
	top, bottom   place // the first row on the screen, and that after the last
	shown         int   // the number of rows between them
	prompted      bool  // the cursor is in the prompt
	message       string

	pattern  *regexp.Regexp // searched for last, or nil
	backward bool           // with ?

	keys   io.Reader
	typed  []byte // read from keys but not used yet
	rows   []string
	rowsOf int // the line that rows are those of, if rows is not nil
}

// run shows the text until the user has seen it all or quits. An error is one
// of the keyboard.
func (p *pager) run() error {
	p.resize()
	p.forward(p.height)
	if p.atEnd() {
		return nil // all of it is on the screen
	}
	keys, release, err := p.s.term.Keys()
	if err != nil {
		// Someone else has the keyboard.
		for !p.atEnd() && p.s.ctx.Err() == nil {
			p.forward(p.height)
		}
		return nil
	}
	defer release()
	p.keys = ctxReader{p.s.ctx, keys}
	for p.s.ctx.Err() == nil {
		end := p.atEnd()
		if p.s.ctx.Err() != nil {
			break
		}
		switch {
		case p.message != "":
			p.prompt(p.message)
			p.message = ""
		case end:
			p.prompt("(END)")
		default:
			p.prompt("--More--")
		}
		key, err := p.key()
		if err != nil {
			return err
		}
		p.erasePrompt()
		if p.resize() {
			p.draw(p.top)
			end = p.atEnd()
		}
		switch key {
		case ' ', 'f', 'F' & 0x1f:
			if end {
				return nil
			}
			p.forward(p.height)
		case 'd', 'D' & 0x1f:
			if end {
				return nil
			}
			p.forward(max(p.height/2, 1))
		case '\r', '\n', 'j':
			if end {
				return nil
			}
			p.forward(1)
		case 'b', 'B' & 0x1f:
			p.back(p.height)
		case 'u', 'U' & 0x1f:
			p.back(max(p.height/2, 1))
		case 'k':
			p.back(1)
		case 'g':
			p.draw(place{})
			if p.text.first > 0 {
				p.message = "The start is too far back"
			}
		case 'G':
			for p.text.read() {
			}
			p.draw(p.above(place{p.text.end(), 0}, p.height))
		case '/', '?':
			if err := p.askPattern(key == '?'); err != nil {
				return err
			}
		case 'n':
			p.search(p.backward)
		case 'N':
			p.search(!p.backward)
		case 'h', 'H':
			if err := p.help(); err != nil {
				return err
			}
			p.draw(p.top)
		case 'q', 'Q':
			return nil
		}
	}
	return nil
}

// resize asks for the size of the screen, and reports whether it has changed.
func (p *pager) resize() bool {
	lines, columns := p.s.term.Size()
	if lines <= 0 || columns <= 0 {
		lines, columns = 24, 80
	}
	height, width := max(lines-1, 1), columns
	if height == p.height && width == p.width {
		return false
	}
	if width != p.width {
		// The row at the top is not the same text now.
		p.rows, p.top.row = nil, 0
	}
	p.height, p.width = height, width
	return true
}

// lineRows returns the rows that line n takes up, or nil if there is no such
// line.
func (p *pager) lineRows(n int) []string {
	if p.rows == nil || p.rowsOf != n {
		line, ok := p.text.line(n)
		if !ok {
			return nil
		}
		p.rows, p.rowsOf = screenRows(line, p.width, p.pattern), n
	}
	return p.rows
}

// atEnd reports whether the end of the text is on the screen.
func (p *pager) atEnd() bool { return p.lineRows(p.bottom.line) == nil }

// after returns the place of the row after the one at a, which exists.
func (p *pager) after(a place) place {
	if a.row+1 < len(p.lineRows(a.line)) {
		return place{a.line, a.row + 1}
	}
	return place{a.line + 1, 0}
}

// above returns the place n rows before a, or the start.
func (p *pager) above(a place, n int) place {
	for ; n > 0; n-- {
		if a.row > 0 {
			a.row--
		} else if a.line > p.text.first {
			a.line--
			a.row = len(p.lineRows(a.line)) - 1
		} else {
			break
		}
	}
	return a
}

// forward shows the next n rows below the others, or as many as there are.
func (p *pager) forward(n int) {
	for ; n > 0; n-- {
		rows := p.lineRows(p.bottom.line)
		if rows == nil {
			return
		}
		p.out.WriteString(rows[p.bottom.row])
		if _, err := p.out.WriteString("\n"); err != nil {
			return
		}
		p.bottom = p.after(p.bottom)
		if p.shown < p.height {
			p.shown++
			continue
		}
		if p.top.line < p.text.first {
			p.top = place{p.text.first, 0}
		} else {
			p.top = p.after(p.top)
		}
	}
}

// back goes n rows back.
func (p *pager) back(n int) {
	top := p.above(p.top, n)
	if top.before(p.top) {
		p.draw(top)
	} else if p.text.first > 0 {
		p.message = "The text before this is too far back"
	}
}

// draw shows the page that begins at top.
func (p *pager) draw(top place) {
	if top.line < p.text.first {
		top = place{p.text.first, 0}
	}
	p.out.WriteString(clearScreen)
	p.top, p.bottom, p.shown = top, top, 0
	p.forward(p.height)
}

// help shows the list of keys, in several pages if the screen is small.
func (p *pager) help() error {
	rows := helpRows(p.width)
	for len(rows) > 0 {
		n := min(len(rows), p.height)
		p.out.WriteString(clearScreen)
		for _, row := range rows[:n] {
			p.out.WriteString(row + "\n")
		}
		rows = rows[n:]
		p.prompt("Press a key to go on")
		key, err := p.key()
		if err != nil {
			return err
		}
		p.erasePrompt()
		if key == 'q' || key == 'Q' {
			break
		}
	}
	return nil
}

// helpRows returns moreHelp in rows of at most width columns. What a key does is
// next to it, or if there is no room, below it.
func helpRows(width int) []string {
	const column = 22 // where that begins in moreHelp
	var rows []string
	for _, line := range strings.Split(moreHelp, "\n") {
		row, indent := line[:column], column
		if width < column+14 {
			rows = append(rows, screenRows(strings.TrimRight(row, " "), width, nil)...)
			indent = min(2, width-1)
			row = strings.Repeat(" ", indent)
		}
		empty := true
		for _, word := range strings.Fields(line[column:]) {
			switch {
			case empty:
				row += word
			case len(row)+1+len(word) <= width:
				row += " " + word
			default:
				rows = append(rows, screenRows(row, width, nil)...)
				row = strings.Repeat(" ", indent) + word
			}
			empty = false
		}
		rows = append(rows, screenRows(row, width, nil)...)
	}
	return rows
}

// prompt shows text in the last line.
func (p *pager) prompt(text string) {
	p.out.WriteString(reverse + screenRows(text, max(p.width-1, 1), nil)[0] + normal)
	p.prompted = true
}

func (p *pager) erasePrompt() {
	p.out.WriteString(eraseLine)
	p.prompted = false
}

// askPattern lets the user type a pattern and searches for it, or if it is
// empty for the one before.
func (p *pager) askPattern(backward bool) error {
	var text []byte
	sign := "/"
	if backward {
		sign = "?"
	}
	for {
		// If it is too long, its end.
		rows := screenRows(sign+string(text), max(p.width-1, 1), nil)
		p.out.WriteString(eraseLine + rows[len(rows)-1])
		p.prompted = true
		key, typed, err := p.nextKey()
		if err != nil {
			return err
		}
		if !typed {
			continue // the letter of an arrow key is not part of the pattern
		}
		switch key {
		case '\r', '\n':
			p.erasePrompt()
			if len(text) > 0 {
				pattern, err := regexp.Compile(string(text))
				if err != nil {
					p.message = "Not a pattern: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ")
					return nil
				}
				p.pattern, p.rows = pattern, nil
			}
			p.backward = backward
			p.search(backward)
			return nil
		case 0x7f, '\b':
			if len(text) == 0 {
				p.erasePrompt()
				return nil
			}
			_, n := utf8.DecodeLastRune(text)
			text = text[:len(text)-n]
		case 'U' & 0x1f:
			text = nil
		case 0x1b:
			p.erasePrompt()
			return nil
		default:
			if (key >= ' ' || key == '\t') && len(text) < 1000 {
				text = append(text, byte(key))
			}
		}
	}
}

// search goes to the next line after the top one, or the last before it, that
// matches the pattern.
func (p *pager) search(backward bool) {
	if p.pattern == nil {
		p.message = "No pattern to search for"
		return
	}
	step := 1
	if backward {
		step = -1
	}
	for n := max(p.top.line+step, p.text.first-1); n >= p.text.first; n += step {
		line, ok := p.text.line(n)
		if !ok || p.s.ctx.Err() != nil {
			break
		}
		if p.pattern.MatchString(line) {
			p.draw(place{n, 0})
			return
		}
	}
	p.draw(p.top) // the matches that it has are at the top
	p.message = "Not found"
}

// errGone is the error of key when there is no terminal any more.
var errGone = errors.New("the terminal is gone")

// Keys that are not characters stand for one of the others.
const noKey = -1

var otherKeys = map[string]int{
	"A": 'k', "B": 'j', "H": 'g', "F": 'G',
	"5~": 'b', "6~": ' ', "1~": 'g', "7~": 'g', "4~": 'G', "8~": 'G',
}

// key waits for a key. It returns a byte, of which a character that is not
// ASCII has several, 0x1b for the Escape key, or noKey for one without a use.
func (p *pager) key() (int, error) {
	key, _, err := p.nextKey()
	return key, err
}

// nextKey is key, and also reports whether the key is the one returned: for an
// arrow key and the like that is a letter that does the same.
func (p *pager) nextKey() (key int, typed bool, err error) {
	if err := p.out.Flush(); err != nil {
		return 0, false, errGone
	}
	for tries := 0; len(p.typed) == 0; tries++ {
		buf := make([]byte, 256)
		n, err := p.keys.Read(buf)
		p.typed = buf[:n]
		if n == 0 && err == io.EOF {
			return 0, false, errGone
		}
		if n == 0 && err != nil {
			return 0, false, err
		}
		if n == 0 && tries == 100 {
			return 0, false, io.ErrNoProgress
		}
	}
	c := p.typed[0]
	p.typed = p.typed[1:]
	if c != 0x1b || len(p.typed) == 0 || p.typed[0] != '[' && p.typed[0] != 'O' {
		return int(c), true, nil
	}
	rest := p.typed[1:]
	n := 0
	for n < len(rest) && rest[n] < '@' {
		n++
	}
	n = min(n+1, len(rest))
	p.typed = rest[n:]
	if key, ok := otherKeys[string(rest[:n])]; ok {
		return key, false, nil
	}
	return noKey, false, nil
}

// screenRows returns line as it looks on a screen with so many columns, in one
// row or more. What matches pattern, if there is one, is in reverse video.
// Control characters, which could do anything to the screen, are printed as ^X
// and bytes that are not UTF-8 as <80>.
func screenRows(line string, columns int, pattern *regexp.Regexp) []string {
	var matches [][]int
	if pattern != nil {
		matches = pattern.FindAllStringIndex(line, -1)
	}
	var rows []string
	var row strings.Builder
	col, inMatch := 0, false
	endRow := func() {
		if inMatch {
			row.WriteString(normal)
		}
		rows = append(rows, row.String())
		row.Reset()
		if inMatch {
			row.WriteString(reverse)
		}
		col = 0
	}
	text := []byte(line)
	for at := 0; at < len(text); {
		size, width, _ := firstChar(text[at:], true)
		char := string(text[at : at+size])
		for len(matches) > 0 && matches[0][1] <= at {
			matches = matches[1:]
		}
		match := len(matches) > 0 && matches[0][0] < at+size
		at += size
		if match != inMatch {
			if inMatch = match; match {
				row.WriteString(reverse)
			} else {
				row.WriteString(normal)
			}
		}
		r, _ := utf8.DecodeRuneInString(char)
		switch {
		case char == "\t":
			if col >= columns {
				endRow()
			}
			width = min(8-col%8, columns-col)
			char = strings.Repeat(" ", width)
		case r < ' ' || r == 0x7f:
			char, width = "^"+string(r^0x40), 2
		case r == utf8.RuneError && size == 1:
			char, width = fmt.Sprintf("<%02X>", text[at-1]), 4
		case 0x80 <= r && r < 0xa0:
			char, width = fmt.Sprintf("<U+%04X>", r), 8
		}
		if col > 0 && col+width > columns {
			endRow()
		}
		row.WriteString(char)
		col += width
	}
	if inMatch {
		row.WriteString(normal)
	}
	return append(rows, row.String())
}
