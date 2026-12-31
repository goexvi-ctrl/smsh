package shell

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	getopt "github.com/pborman/getopt/v2"
)

// biSort is sort as POSIX has it, in the order of the C locale: by bytes,
// which for UTF-8 is the order of the characters' numbers. What is not
// obvious, and the same for GNU and macOS unless it says otherwise:
//
//   - A key with letters of its own takes none of the global options.
//   - A character position may lie beyond its field. It then counts on into
//     the next one.
//   - Lines whose keys are all equal are ordered by their bytes, which only a
//     global -r reverses. With -u the first of them in the input is printed.
//   - A number has no plus sign, exponent or thousands separators: "+5" is 0
//     and "1,000" is 1. "-0" is 0.
//   - -f compares capitals, so "_" comes after all letters.
//   - -t takes one character. GNU rejects -t '\t', and macOS takes it for a
//     "t", so it is an error here and not a tab.
func biSort(s *Shell, sio *IO, args []string) int {
	type sortOpts struct {
		Blanks  bool     `getopt:"-b ignore blanks at the start of a key"`
		Fold    bool     `getopt:"-f ignore case"`
		Numeric bool     `getopt:"-n compare numerically"`
		Reverse bool     `getopt:"-r reverse the result"`
		Unique  bool     `getopt:"-u output only the first of the lines that compare equal"`
		Keys    sortKeys `getopt:"-k=KEY sort by part of the line: field[.char][bfnr][,field[.char][bfnr]]; may be repeated"`
		Sep     sortSep  `getopt:"-t=CHAR field separator (default: fields begin with blanks)"`
	}
	opts := &sortOpts{}
	names, ok := parseFlags("sort", opts, args, sio)
	if !ok {
		return 2
	}
	global := sortKey{fold: opts.Fold, numeric: opts.Numeric, reverse: opts.Reverse}
	global.start.blanks, global.end.blanks = opts.Blanks, opts.Blanks
	l := &sortLines{
		ctx:     s.ctx,
		sep:     string(opts.Sep),
		keys:    opts.Keys.with(global),
		reverse: opts.Reverse,
		unique:  opts.Unique,
	}
	out := &textOut{sio: sio, cmd: "sort"}
	status := s.forEachInput(out, names, func(name string, r io.Reader) error {
		in := allLines(r)
		for in.next() {
			l.lines = append(l.lines, in.line)
		}
		return in.readErr()
	})
	if len(l.keys) == 0 {
		l.sortText()
	} else {
		l.sortByKeys()
	}
	if s.ctx.Err() != nil {
		return status // interrupted: nobody will see the output
	}
	w := bufio.NewWriter(out)
	l.print(w)
	w.Flush()
	return out.finish(status)
}

// sortSep is the value of -t, or "" to separate fields by blanks.
type sortSep string

func (t *sortSep) String() string { return "" }

func (t *sortSep) Set(value string, _ getopt.Option) error {
	_, n := utf8.DecodeRuneInString(value)
	switch {
	case value == "":
		return errors.New("-t: the separator is empty")
	case value == `\t`:
		return errors.New(`-t: \t is two characters; for a tab write -t "$(printf '\t')"`)
	case n < len(value):
		return fmt.Errorf("-t: the separator is more than one character: %q", value)
	}
	*t = sortSep(value)
	return nil
}

// sortKey is the part of a line that a -k names, and how to compare it.
type sortKey struct {
	start, end             sortPos
	fold, numeric, reverse bool
	letters                bool // it has some, so the global options do not apply
}

// sortPos is where a key starts, or the last character in it.
type sortPos struct {
	field  int  // from 1; as an end, 0 is the end of the line
	char   int  // from 1; as an end, 0 is the end of the field
	blanks bool // count characters from the first that is not a blank
}

// sortKeys are the values of -k. They are parsed here because parseFlags would
// split those of a list of strings at their commas.
type sortKeys []sortKey

func (k *sortKeys) String() string { return "" }

func (k *sortKeys) Set(value string, _ getopt.Option) error {
	var key sortKey
	start, end, hasEnd := strings.Cut(value, ",")
	err := key.parsePos(&key.start, start)
	switch {
	case err != nil:
	case key.start.char == 0 && strings.Contains(start, "."):
		err = errors.New("characters are counted from 1")
	case hasEnd:
		err = key.parsePos(&key.end, end)
	}
	if err != nil {
		return fmt.Errorf("-k: bad key %q: %v", value, err)
	}
	*k = append(*k, key)
	return nil
}

// parsePos parses field[.char][letters]. The letters are those of the whole
// key, except for b.
func (k *sortKey) parsePos(pos *sortPos, text string) error {
	var ok bool
	if pos.field, text, ok = sortInt(text); !ok {
		return errors.New("a field number is missing")
	}
	if pos.field == 0 {
		return errors.New("fields are counted from 1")
	}
	if rest, dot := strings.CutPrefix(text, "."); dot {
		if pos.char, text, ok = sortInt(rest); !ok {
			return errors.New("a character number is missing")
		}
	}
	for _, c := range text {
		switch c {
		case 'b':
			pos.blanks = true
		case 'f':
			k.fold = true
		case 'n':
			k.numeric = true
		case 'r':
			k.reverse = true
		default:
			return fmt.Errorf("%q is not one of the letters b, f, n and r", c)
		}
		k.letters = true
	}
	return nil
}

// sortInt splits off the number that text starts with. One too big for an
// int is as good as the biggest: no line is that long.
func sortInt(text string) (n int, rest string, ok bool) {
	i := 0
	for ; i < len(text) && sortDigit(text[i]); i++ {
		if d := int(text[i] - '0'); n > (math.MaxInt-d)/10 {
			n = math.MaxInt
		} else {
			n = n*10 + d
		}
	}
	return n, text[i:], i > 0
}

// with returns the keys to sort by. Without a -k, global options other than -r
// make the whole line one. Without either there is none.
func (k sortKeys) with(global sortKey) sortKeys {
	if len(k) == 0 && (global.fold || global.numeric || global.start.blanks) {
		k = sortKeys{{start: sortPos{field: 1}}}
	}
	for i := range k {
		if !k[i].letters {
			k[i].fold, k[i].numeric, k[i].reverse = global.fold, global.numeric, global.reverse
			k[i].start.blanks, k[i].end.blanks = global.start.blanks, global.end.blanks
		}
	}
	return k
}

// sortLines are the lines and how to sort them.
type sortLines struct {
	ctx             context.Context
	sep             string // between fields, or "" for blanks
	keys            sortKeys
	reverse, unique bool

	lines []string
	// With keys the lines stay where they are, and order is sorted instead.
	order []sortItem
	// values has the keys of every line: those of line i start at i*len(keys).
	values []sortValue
	steps  int // comparisons, to look for an interrupt now and then
	halted bool
}

// sortItem stands for a line. It has the rank of the line's first key, which
// settles most comparisons without a look at anything else.
type sortItem struct {
	rank uint64
	line int
}

// sortValue is a key of a line, made ready to compare. Of two values, the one
// with the lower rank is less, and text decides if the ranks are the same.
type sortValue struct {
	rank uint64
	text string
}

// stopped reports whether the command was interrupted. It is called for each
// step of the work, and looks only now and then.
func (l *sortLines) stopped() bool {
	l.steps++
	if l.steps&0xfff == 0 && l.ctx.Err() != nil {
		l.halted = true
	}
	return l.halted
}

// sortText sorts the lines by their bytes. After an interrupt all lines are
// called equal, which ends the sorting quickly.
func (l *sortLines) sortText() {
	slices.SortFunc(l.lines, func(a, b string) int {
		if l.stopped() {
			return 0
		}
		return l.compareText(a, b)
	})
}

func (l *sortLines) compareText(a, b string) int {
	if l.reverse {
		a, b = b, a
	}
	return strings.Compare(a, b)
}

func (l *sortLines) sortByKeys() {
	l.order = make([]sortItem, 0, len(l.lines))
	l.values = make([]sortValue, 0, len(l.lines)*len(l.keys))
	for i, line := range l.lines {
		if l.stopped() {
			return
		}
		for k := range l.keys {
			l.values = append(l.values, l.keys[k].value(line, l.sep))
		}
		l.order = append(l.order, sortItem{l.values[i*len(l.keys)].rank, i})
	}
	slices.SortFunc(l.order, func(a, b sortItem) int {
		if l.stopped() {
			return 0
		}
		c := l.compareKeys(a, b)
		if c == 0 && !l.unique {
			c = l.compareText(l.lines[a.line], l.lines[b.line])
		}
		if c == 0 {
			c = cmp.Compare(a.line, b.line) // so that -u keeps the first
		}
		return c
	})
}

func (l *sortLines) compareKeys(a, b sortItem) int {
	if a.rank != b.rank {
		if (a.rank < b.rank) != l.keys[0].reverse {
			return -1
		}
		return 1
	}
	n := len(l.keys)
	for i := range l.keys {
		if c := l.keys[i].compare(l.values[a.line*n+i], l.values[b.line*n+i]); c != 0 {
			return c
		}
	}
	return 0
}

// print writes the sorted lines until w fails.
func (l *sortLines) print(w *bufio.Writer) {
	for i := range l.lines {
		line := l.lines[i]
		if len(l.keys) > 0 {
			line = l.lines[l.order[i].line]
		}
		if l.unique && i > 0 {
			if len(l.keys) > 0 && l.compareKeys(l.order[i-1], l.order[i]) == 0 ||
				len(l.keys) == 0 && line == l.lines[i-1] {
				continue
			}
		}
		w.WriteString(line)
		if w.WriteByte('\n') != nil {
			return
		}
	}
}

// value finds the key in line.
func (k *sortKey) value(line, sep string) sortValue {
	text := k.find(line, sep)
	if k.numeric {
		return numberValue(text)
	}
	if k.fold {
		text = sortFold(text)
	}
	v := sortValue{text: text}
	for i := range 8 {
		v.rank <<= 8
		if i < len(text) {
			c := text[i]
			if k.fold {
				c = sortUpper(c)
			}
			v.rank |= uint64(c)
		}
	}
	return v
}

func (k *sortKey) compare(a, b sortValue) int {
	c := cmp.Compare(a.rank, b.rank)
	if c == 0 {
		switch {
		case k.numeric:
			c = sortNumbers(a.text, b.text, a.rank)
			if a.rank < zeroRank {
				c = -c
			}
		case k.fold:
			c = sortFolded(a.text, b.text)
		default:
			c = strings.Compare(a.text, b.text)
		}
	}
	if k.reverse {
		return -c
	}
	return c
}

// find returns the part of line that the key names.
func (k *sortKey) find(line, sep string) string {
	start := k.start.find(line, sep, k.start.char-1)
	end := len(line)
	switch {
	case k.end.field == 0:
	case k.end.char == 0:
		end = fieldEnd(line, sep, k.end.field)
	default:
		end = k.end.find(line, sep, k.end.char)
	}
	return line[start:max(start, end)]
}

// find returns the index in line after the first skip characters of the field.
func (p *sortPos) find(line, sep string, skip int) int {
	i := 0
	if p.field > 1 {
		i = fieldEnd(line, sep, p.field-1)
		if i < len(line) {
			i += len(sep)
		}
	}
	for p.blanks && i < len(line) && sortBlank(line[i]) {
		i++
	}
	for ; skip > 0 && i < len(line); skip-- {
		if line[i] < utf8.RuneSelf {
			i++
			continue
		}
		_, n := utf8.DecodeRuneInString(line[i:])
		i += n
	}
	return i
}

// fieldEnd returns the index in line of the end of field n, or its length if
// it has fewer fields. The blanks before a field belong to it; a separator
// belongs to none.
func fieldEnd(line, sep string, n int) int {
	i := 0
	if sep == "" {
		for ; n > 0 && i < len(line); n-- {
			for i < len(line) && sortBlank(line[i]) {
				i++
			}
			for i < len(line) && !sortBlank(line[i]) {
				i++
			}
		}
		return i
	}
	for ; ; n-- {
		next := strings.Index(line[i:], sep)
		if next < 0 {
			return len(line)
		}
		i += next
		if n <= 1 {
			return i
		}
		i += len(sep)
	}
}

func sortBlank(c byte) bool { return c == ' ' || c == '\t' }

func sortDigit(c byte) bool { return '0' <= c && c <= '9' }

// The rank of a number is zeroRank for 0, and further from it, up or down, the
// further the number is from 0. That distance has the count of digits before
// the point in the bits from rankDigits up, and the first rankLen digits, from
// before and after the point, in those below. A number up to that length has
// all of its value in the rank and no text; there is no rounding.
const (
	zeroRank   = uint64(1) << 63
	rankDigits = 54
	rankLen    = 16
	rankMax    = 1<<(63-rankDigits) - 1 // the most digits that can be counted
)

// numberValue reads the number that text starts with. If there is none it is 0.
func numberValue(text string) sortValue {
	for text != "" && sortBlank(text[0]) {
		text = text[1:]
	}
	text, negative := strings.CutPrefix(text, "-")
	for text != "" && text[0] == '0' {
		text = text[1:]
	}
	whole := sortDigits(text)
	end := whole
	if end < len(text) && text[end] == '.' {
		end++
		end += sortDigits(text[end:])
	}
	text = text[:end]

	var first uint64
	if whole < rankMax {
		i, n := 0, 0
		for ; i < len(text) && n < rankLen; i++ {
			if text[i] != '.' {
				first = first*10 + uint64(text[i]-'0')
				n++
			}
		}
		for ; n < rankLen; n++ {
			first *= 10
		}
		text = text[i:]
		if strings.Trim(text, "0.") == "" {
			text = ""
		}
	} else {
		whole = rankMax // the whole text decides
	}
	if whole == 0 && first == 0 && text == "" {
		return sortValue{rank: zeroRank}
	}
	// The 1 keeps a number that is 0 up to rankLen digits from being 0.
	far := uint64(whole)<<rankDigits + first + 1
	if negative {
		return sortValue{zeroRank - far, text}
	}
	return sortValue{zeroRank + far, text}
}

// sortDigits counts the digits that text starts with.
func sortDigits(text string) int {
	n := 0
	for n < len(text) && sortDigit(text[n]) {
		n++
	}
	return n
}

// sortNumbers compares the texts of two numbers with the same rank, by their
// distance from 0.
func sortNumbers(a, b string, rank uint64) int {
	if a == "" && b == "" {
		return 0
	}
	// With more digits before the point than a rank can count, the texts are
	// the whole numbers. Otherwise that count is the same, and the texts are
	// what follows the same number of digits.
	far := rank - zeroRank
	if rank < zeroRank {
		far = zeroRank - rank
	}
	if (far-1)>>rankDigits == rankMax {
		if c := cmp.Compare(sortDigits(a), sortDigits(b)); c != 0 {
			return c
		}
	}
	// The points are at the same place, so zeros at the end can go even
	// if they are before it.
	return strings.Compare(strings.TrimRight(a, "0."), strings.TrimRight(b, "0."))
}

// sortFold returns text with the letters that are not ASCII as capitals.
// sortFolded sees to the others, so that most lines need no copy. A byte that
// is not UTF-8 stays as it is.
func sortFold(text string) string {
	i := 0
	for i < len(text) && text[i] < utf8.RuneSelf {
		i++
	}
	if i == len(text) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	b.WriteString(text[:i])
	for i < len(text) {
		r, n := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError {
			b.WriteString(text[i : i+n])
		} else {
			b.WriteRune(unicode.ToUpper(r))
		}
		i += n
	}
	return b.String()
}

func sortUpper(c byte) byte {
	if 'a' <= c && c <= 'z' {
		return c - 'a' + 'A'
	}
	return c
}

// sortFolded compares what sortFold returned, without regard to case.
func sortFolded(a, b string) int {
	for i := range min(len(a), len(b)) {
		if x, y := sortUpper(a[i]), sortUpper(b[i]); x != y {
			return cmp.Compare(x, y)
		}
	}
	return cmp.Compare(len(a), len(b))
}
