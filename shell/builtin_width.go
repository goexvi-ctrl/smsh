package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

func init() {
	reg("fold", "break long lines", biFold)
	reg("rev", "reverse the characters of each line", biRev)
	reg("expand", "change tabs to spaces", biExpand)
	reg("unexpand", "change spaces to tabs", biUnexpand)
}

// These bound the numbers that a user can mistype. A tab becomes up to
// maxTabStop spaces, so a small file of tabs stays below a size that fits in
// memory; fold -s holds a word of up to maxFoldWidth columns.
const (
	maxFoldWidth = 1000000
	maxTabStop   = 10000
)

// parseCount reads a decimal number from 1 to most. An option of type int
// would take 010 for 8.
func parseCount(text string, most int) (int, error) {
	n, err := strconv.ParseUint(text, 10, 32)
	if err != nil || n < 1 || n > uint64(most) {
		return 0, fmt.Errorf("%q is not a number from 1 to %d", text, most)
	}
	return int(n), nil
}

// flushFirst is the input r of a command that writes to w. Before each read,
// which may have to wait, it writes out what w holds, so that output comes in
// blocks but never late. An error in writing ends the input.
type flushFirst struct {
	r io.Reader
	w *bufio.Writer
}

func (f flushFirst) Read(p []byte) (int, error) {
	if err := f.w.Flush(); err != nil {
		return 0, err
	}
	return f.r.Read(p)
}

// firstChar measures the character that text begins with: its length in bytes
// and its width on the screen. A character is what the user sees as one, a
// grapheme cluster. A control character is one by itself, with no width, and
// so is a byte that is not UTF-8, with a width of 1.
//
// all says that nothing follows text. If it is false, ok is false when what
// follows could belong to the character.
func firstChar(text []byte, all bool) (size, width int, ok bool) {
	if len(text) == 0 {
		return 0, 0, false
	}
	switch c := text[0]; {
	case c < ' ' || c == 0x7f:
		return 1, 0, true
	case c < utf8.RuneSelf && len(text) > 1 && text[1] < utf8.RuneSelf:
		return 1, 1, true // quickly, as nearly all text is ASCII
	}
	if !all {
		text = wholeRunes(text)
		if len(text) == 0 {
			return 0, 0, false
		}
	}
	if r, n := utf8.DecodeRune(text); r == utf8.RuneError && n == 1 {
		return 1, 1, true
	}
	char, _, width, _ := uniseg.FirstGraphemeCluster(text, -1)
	// A few characters join with whatever follows them.
	for i := 0; i < len(char); {
		r, n := utf8.DecodeRune(char[i:])
		if r == utf8.RuneError && n == 1 {
			return i, textfmt.Width(string(char[:i])), true
		}
		i += n
	}
	return len(char), width, all || len(char) < len(text)
}

// wholeRunes returns text without the incomplete character at its end.
func wholeRunes(text []byte) []byte {
	for i := len(text) - 1; i >= 0 && i > len(text)-utf8.UTFMax; i-- {
		if utf8.RuneStart(text[i]) {
			if !utf8.FullRune(text[i:]) {
				return text[:i]
			}
			break
		}
	}
	return text
}

// maxChar is the most bytes that charReader takes for one character. There is
// no limit to the marks that can follow a letter, but there is to memory.
const maxChar = 4096

// charReader hands a command its input character by character, however long
// the lines are.
type charReader struct {
	r          io.Reader
	buf        []byte
	start, end int   // of what is left in buf
	err        error // that ended the input, io.EOF included
}

func newCharReader(r io.Reader) *charReader {
	return &charReader{r: r, buf: make([]byte, 32*1024)}
}

// next returns the next character, which is valid until the call after, and
// its width. At the end of the input it returns nil.
func (c *charReader) next() (char []byte, width int) {
	for {
		text, all := c.buf[c.start:c.end], c.err != nil
		if len(text) >= maxChar {
			text = wholeRunes(text[:maxChar])
		}
		size, width, ok := firstChar(text, all)
		if !ok && c.end-c.start >= maxChar {
			size, width, ok = firstChar(text, true)
		}
		if ok {
			c.start += size
			return text[:size], width
		}
		if all {
			return nil, 0
		}
		c.fill()
	}
}

func (c *charReader) fill() {
	c.end = copy(c.buf, c.buf[c.start:c.end])
	c.start = 0
	for i := 0; i < 100; i++ {
		n, err := c.r.Read(c.buf[c.end:])
		c.end += n
		c.err = err
		if n > 0 || err != nil {
			return
		}
	}
	c.err = io.ErrNoProgress
}

func (c *charReader) readErr() error {
	if c.err == io.EOF {
		return nil
	}
	return c.err
}

// forEachChar runs fn over the characters of the files named, taken as one
// text: a line can go on from one file to the next.
func (s *Shell) forEachChar(out *textOut, w *bufio.Writer, names []string, fn func(char []byte, width int)) int {
	return s.forEachInput(out, names, func(name string, r io.Reader) error {
		in := newCharReader(flushFirst{r, w})
		for out.err == nil {
			char, width := in.next()
			if char == nil {
				break
			}
			fn(char, width)
		}
		w.Flush()
		return in.readErr()
	})
}

// columnAfter returns the column that the cursor is in after char, printed at
// column col. A tab goes to a multiple of 8.
func columnAfter(col int, char []byte, width int) int {
	switch char[0] {
	case '\t':
		return (col/8 + 1) * 8
	case '\b':
		return max(col-1, 0)
	case '\r', '\n':
		return 0
	}
	return col + width
}

// isBlank reports whether char is a space or a tab. A space with an accent on
// it is not: it shows the accent.
func isBlank(char []byte) bool {
	return len(char) == 1 && (char[0] == ' ' || char[0] == '\t')
}

func biFold(s *Shell, sio *IO, args []string) int {
	type foldOpts struct {
		Bytes  bool   `getopt:"-b count bytes, not columns"`
		Spaces bool   `getopt:"-s break after a blank if there is one"`
		Width  string `getopt:"-w=N longest line (default 80)"`
	}
	opts := &foldOpts{Width: "80"}
	names, ok := parseFlags("fold", opts, args, sio)
	if !ok {
		return 2
	}
	width, err := parseCount(opts.Width, maxFoldWidth)
	if err != nil {
		errf(sio, "fold", "bad width: %v", err)
		return 2
	}
	out := &textOut{sio: sio, cmd: "fold"}
	w := bufio.NewWriter(out)
	f := &folder{out: w, width: width, bytes: opts.Bytes, spaces: opts.Spaces}
	status := s.forEachChar(out, w, names, f.add)
	f.endWord()
	w.Flush()
	return out.finish(status)
}

// folder writes text in lines of at most width columns. With spaces, it holds
// the word it is in: that moves to the next line as a whole if it does not fit
// and there is a blank before it.
type folder struct {
	out    *bufio.Writer
	width  int
	bytes  bool // width counts bytes
	spaces bool

	col     int    // where the line ends, with the word
	blank   bool   // the line has a blank to break it after, which is before word
	word    []byte // not written yet
	wordCol int    // where the word would end on a line of its own
}

// maxFoldWord is the most bytes that folder holds; of a longer word it writes
// what it has. In practice only characters without a width come to so much,
// such as the zeros of /dev/zero.
const maxFoldWord = 4 << 20

func (f *folder) add(char []byte, width int) {
	if char[0] == '\n' {
		f.endWord()
		f.out.WriteByte('\n')
		f.col, f.wordCol, f.blank = 0, 0, false
		return
	}
	// At column 0 a break would not make room, so a character wider than the
	// line stays where it is.
	for f.col > 0 && f.after(f.col, char, width) > f.width {
		if f.blank {
			f.out.WriteByte('\n')
			f.col, f.blank = f.wordCol, false
		} else {
			f.endWord()
			f.out.WriteByte('\n')
			f.col, f.wordCol = 0, 0
		}
	}
	f.col = f.after(f.col, char, width)
	if !f.spaces {
		f.out.Write(char)
		return
	}
	f.word = append(f.word, char...)
	f.wordCol = f.after(f.wordCol, char, width)
	if isBlank(char) {
		f.endWord()
		f.blank, f.wordCol = true, 0
	} else if len(f.word) > maxFoldWord {
		f.endWord()
		f.blank = false
	}
}

func (f *folder) after(col int, char []byte, width int) int {
	if f.bytes {
		return col + len(char)
	}
	return columnAfter(col, char, width)
}

func (f *folder) endWord() {
	f.out.Write(f.word)
	f.word = f.word[:0]
}

func biRev(s *Shell, sio *IO, args []string) int {
	names, ok := parseFlags("rev", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	out := &textOut{sio: sio, cmd: "rev"}
	w := bufio.NewWriter(out)
	return out.finish(s.forEachInput(out, names, func(name string, r io.Reader) error {
		in := allLines(flushFirst{r, w})
		for out.err == nil && in.next() {
			w.Write(reverseChars([]byte(in.line)))
			w.WriteByte('\n')
		}
		w.Flush()
		return in.readErr()
	}))
}

// reverseChars returns line with its characters in reverse order.
func reverseChars(line []byte) []byte {
	reversed := make([]byte, len(line))
	for end := len(line); end > 0; {
		n, _, _ := firstChar(line, true)
		copy(reversed[end-n:], line[:n])
		line, end = line[n:], end-n
	}
	return reversed
}

// tabStops are the columns that tabs go to: those of list, or if it is empty
// every multiple of every.
type tabStops struct {
	every int
	list  []int
}

// parseTabStops reads the argument of -t, which getopt has split at its commas:
// a number, or a list of ascending ones, which blanks can separate too. If there
// are several -t they make one list, as for GNU; for macOS the last one counts.
func parseTabStops(list []string) (tabStops, error) {
	var stops tabStops
	text := strings.Join(list, ",")
	for _, field := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		n, err := parseCount(field, maxTabStop)
		if err != nil {
			return stops, fmt.Errorf("bad tab stops: %v", err)
		}
		if k := len(stops.list); k > 0 && n <= stops.list[k-1] {
			return stops, fmt.Errorf("bad tab stops: %d comes after %d", n, stops.list[k-1])
		}
		stops.list = append(stops.list, n)
	}
	switch len(stops.list) {
	case 0:
		return stops, errors.New("bad tab stops: the list is empty")
	case 1:
		return tabStops{every: stops.list[0]}, nil
	}
	return stops, nil
}

// next returns the first tab stop after col, or false if there is none.
func (t tabStops) next(col int) (int, bool) {
	if len(t.list) == 0 {
		return (col/t.every + 1) * t.every, true
	}
	i := sort.SearchInts(t.list, col+1)
	if i == len(t.list) {
		return 0, false
	}
	return t.list[i], true
}

// after returns the column after char, printed at col. Past the last tab stop
// a tab is as wide as a space.
func (t tabStops) after(col int, char []byte, width int) int {
	if char[0] != '\t' {
		return columnAfter(col, char, width)
	}
	if stop, ok := t.next(col); ok {
		return stop
	}
	return col + 1
}

func biExpand(s *Shell, sio *IO, args []string) int {
	type expandOpts struct {
		Initial bool     `getopt:"-i change only the tabs at the start of a line"`
		Tabs    []string `getopt:"-t=LIST distance of the tab stops (default 8), or their columns; -N is -t N"`
	}
	opts := &expandOpts{Tabs: []string{"8"}}
	names, ok := parseFlags("expand", opts, oldTabStops(args), sio)
	if !ok {
		return 2
	}
	stops, err := parseTabStops(opts.Tabs)
	if err != nil {
		errf(sio, "expand", "%v", err)
		return 2
	}
	out := &textOut{sio: sio, cmd: "expand"}
	w := bufio.NewWriter(out)
	col := 0
	initial := true // only blanks so far in this line
	status := s.forEachChar(out, w, names, func(char []byte, width int) {
		next := stops.after(col, char, width)
		if char[0] == '\t' && (initial || !opts.Initial) {
			writeSpaces(w, next-col)
		} else {
			w.Write(char)
		}
		col = next
		initial = char[0] == '\n' || initial && isBlank(char)
	})
	return out.finish(status)
}

// oldTabStops changes the historical option -4, or -4,8, to -t4.
func oldTabStops(args []string) []string {
	args = append([]string(nil), args...)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(arg) < 2 || arg[0] != '-' || arg == "--" {
			break
		}
		if '0' <= arg[1] && arg[1] <= '9' {
			args[i] = "-t" + arg[1:]
		} else if arg == "-t" || arg == "-it" {
			i++ // the next one is its value
		}
	}
	return args
}

func writeSpaces(w *bufio.Writer, n int) {
	for ; n > 0; n-- {
		w.WriteByte(' ')
	}
}

func biUnexpand(s *Shell, sio *IO, args []string) int {
	type unexpandOpts struct {
		All  bool     `getopt:"-a change all blanks, not only those at the start of a line"`
		Tabs []string `getopt:"-t=LIST distance of the tab stops (default 8), or their columns; implies -a"`
	}
	opts := &unexpandOpts{}
	names, ok := parseFlags("unexpand", opts, args, sio)
	if !ok {
		return 2
	}
	all := opts.All || opts.Tabs != nil
	if opts.Tabs == nil {
		opts.Tabs = []string{"8"}
	}
	stops, err := parseTabStops(opts.Tabs)
	if err != nil {
		errf(sio, "unexpand", "%v", err)
		return 2
	}
	out := &textOut{sio: sio, cmd: "unexpand"}
	w := bufio.NewWriter(out)
	u := &unexpander{out: w, stops: stops, all: all, convert: true}
	status := s.forEachChar(out, w, names, u.add)
	u.endRun()
	w.Flush()
	return out.finish(status)
}

// unexpander writes runs of blanks as tabs and then spaces. As POSIX says, a
// blank that stands alone stays as it is, even if it ends at a tab stop, and
// so do those past the last tab stop.
type unexpander struct {
	out     *bufio.Writer
	stops   tabStops
	all     bool // convert blanks after other characters too
	convert bool // convert blanks here

	col   int
	run   int  // blanks read but not written
	start int  // the column of the first
	first byte // the first
}

func (u *unexpander) add(char []byte, width int) {
	next := u.stops.after(u.col, char, width)
	_, inStops := u.stops.next(u.col)
	if u.convert && inStops && isBlank(char) {
		if u.run == 0 {
			u.start, u.first = u.col, char[0]
		}
		u.run++
	} else {
		u.endRun()
		u.out.Write(char)
		u.convert = char[0] == '\n' || u.convert && (u.all || isBlank(char))
	}
	u.col = next
}

// endRun writes the blanks read since the last other character.
func (u *unexpander) endRun() {
	if u.run == 1 {
		u.out.WriteByte(u.first)
	} else if u.run > 1 {
		col := u.start
		for {
			stop, ok := u.stops.next(col)
			if !ok || stop > u.col {
				break
			}
			u.out.WriteByte('\t')
			col = stop
		}
		writeSpaces(u.out, u.col-col)
	}
	u.run = 0
}
