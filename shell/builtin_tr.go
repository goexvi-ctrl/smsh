package shell

import (
	"errors"
	"fmt"
	"io"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// biTr works on characters, whatever the locale says. A byte that is not part
// of one, in the input or in a set, stands for itself.
func biTr(s *Shell, sio *IO, args []string) int {
	type trOpts struct {
		Complement bool `getopt:"-c use the characters that are not in set1"`
		Same       bool `getopt:"-C the same as -c"`
		Delete     bool `getopt:"-d delete the characters in set1"`
		Squeeze    bool `getopt:"-s squeeze repeated characters of the last set"`
	}
	opts := &trOpts{}
	rest, ok := parseFlags("tr", opts, args, sio)
	if !ok {
		return 2
	}
	oneSet := len(rest) == 1 && opts.Delete != opts.Squeeze
	twoSets := len(rest) == 2 && (opts.Squeeze || !opts.Delete)
	if !oneSet && !twoSets {
		return errf(sio, "tr", "usage: tr [-cs] set1 set2, tr [-c] -d set1, tr [-c] -s set1, tr [-c] -ds set1 set2")
	}
	t, err := newTrRun(rest, opts.Complement || opts.Same, opts.Delete, opts.Squeeze)
	if err != nil {
		return errf(sio, "tr", "%v", err)
	}
	out := &textOut{sio: sio, cmd: "tr"}
	buf := make([]byte, 32*1024)
	held := 0 // bytes at the start of buf of a character not yet complete
	for {
		n, err := sio.in.Read(buf[held:])
		text := buf[:held+n]
		whole := len(text)
		if err == nil {
			whole -= cutRune(text)
		}
		if done := t.text(text[:whole]); len(done) > 0 {
			if _, werr := out.Write(done); werr != nil {
				return out.finish(0)
			}
		}
		held = copy(buf, text[whole:])
		if err == io.EOF {
			return 0
		}
		if err != nil {
			return readFailed(sio, "tr", "", err)
		}
	}
}

const (
	// trByte + b stands for the byte b, always 0x80 or more, if it is not
	// part of a character.
	trByte = unicode.MaxRune + 1

	trNone = -1 // no character
)

// appendTr appends what c stands for.
func appendTr(p []byte, c rune) []byte {
	if c >= trByte {
		return append(p, byte(c-trByte))
	}
	return utf8.AppendRune(p, c)
}

// trRun is tr at work.
type trRun struct {
	set1      trSet
	delete    bool
	translate bool
	others    rune  // with -c, what the characters not in set1 become
	squeeze   trSet // those that are written once if they come repeatedly

	// The same for ASCII, for speed: what a character becomes, which is
	// trNone if it is deleted, and whether it is in squeeze.
	ascii        [utf8.RuneSelf]rune
	asciiSqueeze [utf8.RuneSelf]bool

	last rune // the last one written, or trNone
	out  []byte
}

func newTrRun(sets []string, complement, del, squeeze bool) (*trRun, error) {
	t := &trRun{delete: del, translate: len(sets) == 2 && !del, last: trNone}
	set1, err := parseTrSet(sets[0], false)
	if err != nil {
		return nil, err
	}
	var set2 []trItem
	if len(sets) == 2 {
		if set2, err = parseTrSet(sets[1], true); err != nil {
			return nil, err
		}
	}
	spans := trItemSpans(set1)
	if t.translate {
		if len(set2) == 0 {
			return nil, errors.New("set2 is empty")
		}
		if complement {
			if i := slices.IndexFunc(set2, trItem.isClass); i >= 0 {
				return nil, fmt.Errorf("%s in set2 cannot be used with -c", set2[i].class)
			}
			t.others = set2[len(set2)-1].hi
		} else if spans, err = pairTrSets(set1, set2); err != nil {
			return nil, err
		}
	}
	t.set1 = trSet{newTrSpans(spans), complement}
	if squeeze {
		t.squeeze = t.set1
		if len(sets) == 2 {
			t.squeeze = trSet{spans: newTrSpans(trItemSpans(set2))}
		}
	}
	for c := range rune(utf8.RuneSelf) {
		t.ascii[c] = c
		if del && t.set1.has(c) {
			t.ascii[c] = trNone
		} else if t.translate {
			t.ascii[c] = t.translated(c)
		}
		t.asciiSqueeze[c] = t.squeeze.has(c)
	}
	return t, nil
}

// text returns what p becomes, until the next call.
func (t *trRun) text(p []byte) []byte {
	t.out = t.out[:0]
	for i := 0; i < len(p); {
		if p[i] < utf8.RuneSelf {
			c := t.ascii[p[i]]
			i++
			if c >= utf8.RuneSelf {
				t.put(c)
			} else if c != trNone && !(c == t.last && t.asciiSqueeze[c]) {
				t.last = c
				t.out = append(t.out, byte(c))
			}
			continue
		}
		c, n := utf8.DecodeRune(p[i:])
		if n == 1 {
			c = trByte + rune(p[i])
		}
		t.char(c, p[i:i+n])
		i += n
	}
	return t.out
}

// char handles a character c that is not ASCII, and consists of the bytes p.
func (t *trRun) char(c rune, p []byte) {
	switch {
	case t.delete && t.set1.has(c):
	case t.translate && !t.set1.not && t.set1.spans.find(c) == nil && t.set1.spans.hasBytes(c):
		for _, b := range p {
			t.put(t.translated(trByte + rune(b)))
		}
	case t.translate:
		t.put(t.translated(c))
	default:
		t.put(c)
	}
}

func (t *trRun) translated(c rune) rune {
	if t.set1.not {
		if t.set1.has(c) {
			return t.others
		}
	} else if s := t.set1.spans.find(c); s != nil {
		return s.translate(c)
	}
	return c
}

func (t *trRun) put(c rune) {
	if c != t.last || !t.squeeze.has(c) {
		t.last = c
		t.out = appendTr(t.out, c)
	}
}

// trSet is a set of characters: those in spans, or if not is set all others.
//
// A script may know nothing but bytes, as in tr -d '\200-\377'. So that this
// does what it does elsewhere, a character is also in a set if all its bytes
// are. If only some are it is not, as nothing may cut it apart.
type trSet struct {
	spans trSpans
	not   bool
}

func (s *trSet) has(c rune) bool {
	return (s.spans.find(c) != nil || s.spans.hasBytes(c)) != s.not
}

// trSpan is a range of characters, and what they are translated to.
type trSpan struct {
	lo, hi rune
	to     rune            // for lo
	step   rune            // 1 if lo+1 becomes to+1 and so on, 0 if all become to
	conv   func(rune) rune // if not nil, used instead of to and step
}

func (s *trSpan) translate(c rune) rune {
	if s.conv != nil {
		return s.conv(c)
	}
	return s.to + (c-s.lo)*s.step
}

// trSpans are in order and do not overlap.
type trSpans []trSpan

// newTrSpans puts spans in order. Where some overlap the last one holds, as
// in tr aa bc. It may change spans.
func newTrSpans(spans []trSpan) trSpans {
	if len(spans) < 2 {
		return spans
	}
	half := len(spans) / 2
	under, over := newTrSpans(spans[:half]), newTrSpans(spans[half:])
	all := make(trSpans, 0, len(spans))
	for len(under) > 0 && len(over) > 0 {
		u, o := &under[0], over[0]
		if o.hi < u.lo {
			all = append(all, o)
			over = over[1:]
			continue
		}
		if u.lo < o.lo {
			before := *u
			before.hi = min(u.hi, o.lo-1)
			all = append(all, before)
		}
		if u.hi <= o.hi {
			under = under[1:]
		} else if u.lo <= o.hi {
			u.to += (o.hi + 1 - u.lo) * u.step
			u.lo = o.hi + 1
		}
	}
	return append(append(all, under...), over...)
}

// find returns the span that c is in, or nil.
func (s trSpans) find(c rune) *trSpan {
	lo, hi := 0, len(s)
	for lo < hi {
		if m := (lo + hi) / 2; s[m].hi < c {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(s) && s[lo].lo <= c {
		return &s[lo]
	}
	return nil
}

// hasBytes reports whether c has several bytes, and all are in s as bytes.
func (s trSpans) hasBytes(c rune) bool {
	if c < utf8.RuneSelf || c >= trByte || len(s) == 0 || s[len(s)-1].hi < trByte {
		return false
	}
	var p [utf8.UTFMax]byte
	for _, b := range p[:utf8.EncodeRune(p[:], c)] {
		if s.find(trByte+rune(b)) == nil {
			return false
		}
	}
	return true
}

// trItem is a part of a set as it was written: a range, which may be of one
// character, or a class such as [:alpha:].
type trItem struct {
	lo, hi rune
	class  string
}

func (it trItem) isClass() bool { return it.class != "" }

// spans returns the characters of it in order.
func (it trItem) spans() []trSpan {
	if !it.isClass() {
		return []trSpan{{lo: it.lo, hi: it.hi}}
	}
	// Those that sed takes the class to have.
	re, err := syntax.Parse("["+sedClass(it.class)+"]", syntax.Perl)
	if err != nil {
		return nil
	}
	var spans []trSpan
	for i := 0; i+1 < len(re.Rune); i += 2 {
		spans = append(spans, trSpan{lo: re.Rune[i], hi: re.Rune[i+1]})
	}
	return spans
}

func trItemSpans(items []trItem) []trSpan {
	var spans []trSpan
	for _, it := range items {
		spans = append(spans, it.spans()...)
	}
	return spans
}

// pairTrSets returns the characters of set1 with what they become: the ones in
// the same places in set2, whose last character is repeated as needed.
func pairTrSets(set1, set2 []trItem) ([]trSpan, error) {
	last := set2[len(set2)-1]
	set2 = slices.Clone(set2) // what is left of it
	var pairs []trSpan
	for _, it := range set1 {
		if len(set2) > 0 && set2[0].isClass() {
			conv := trCase(it.class, set2[0].class)
			if conv == nil {
				return nil, trClassError(set2[0])
			}
			for _, s := range it.spans() {
				s.conv = conv
				pairs = append(pairs, s)
			}
			set2 = set2[1:]
			continue
		}
		several := len(set2) > 1 || len(set2) == 1 && set2[0].lo < set2[0].hi
		for _, s := range it.spans() {
			if it.isClass() && several {
				// In tr '[:upper:]_' 'a-z-' places can only mean those of
				// ASCII. All others would become the last character.
				if s.lo >= utf8.RuneSelf {
					break
				}
				s.hi = min(s.hi, utf8.RuneSelf-1)
			}
			for more := true; more; {
				if len(set2) == 0 {
					if last.isClass() {
						return nil, fmt.Errorf("set1 goes on after %s in set2", last.class)
					}
					s.to = last.hi
					pairs = append(pairs, s)
					break
				}
				to := &set2[0]
				if to.isClass() {
					return nil, trClassError(*to)
				}
				n := min(s.hi-s.lo, to.hi-to.lo) // and one more
				pairs = append(pairs, trSpan{lo: s.lo, hi: s.lo + n, to: to.lo, step: 1})
				more = s.lo+n < s.hi
				s.lo += n + 1
				if to.lo += n + 1; to.lo > to.hi {
					set2 = set2[1:]
				}
			}
		}
	}
	if i := slices.IndexFunc(set2, trItem.isClass); i >= 0 {
		return nil, trClassError(set2[i])
	}
	return pairs, nil
}

func trClassError(it trItem) error {
	return fmt.Errorf("%s in set2 has to be in the place of [:lower:] or [:upper:] in set1, to convert case", it.class)
}

// trCase returns the conversion from one class to another, or nil.
func trCase(from, to string) func(rune) rune {
	switch {
	case from == "[:lower:]" && to == "[:upper:]":
		return unicode.ToUpper
	case from == "[:upper:]" && to == "[:lower:]":
		return unicode.ToLower
	}
	return nil
}

// parseTrSet parses a set. What has a meaning in other versions of tr but not
// here is an error.
func parseTrSet(set string, second bool) ([]trItem, error) {
	var items []trItem
	for set != "" {
		if name, _ := sedBracketName(set); name != "" && name[1] != '.' {
			if name[1] == '=' {
				return nil, fmt.Errorf("%s is not supported", name)
			}
			if sedClass(name) == "" {
				return nil, fmt.Errorf("unknown class %s", name)
			}
			items = append(items, trItem{class: name})
			set = set[len(name):]
			continue
		}
		if text := trRepeat(set); second && text != "" {
			return nil, fmt.Errorf("%s is not supported; the last character of set2 is repeated as needed", text)
		}
		text := set
		lo, n, err := trChar(set)
		if err != nil {
			return nil, err
		}
		set = set[n:]
		if len(set) < 2 || set[0] != '-' {
			items = append(items, trItem{lo: lo, hi: lo})
			continue
		}
		if name, _ := sedBracketName(set[1:]); name != "" {
			return nil, fmt.Errorf("a range that ends with %s", name)
		}
		hi, n, err := trChar(set[1:])
		if err != nil {
			return nil, err
		}
		set = set[1+n:]
		text = text[:len(text)-len(set)]
		ranges, err := trRange(lo, hi)
		if err != nil {
			return nil, fmt.Errorf("the range %s %v", text, err)
		}
		items = append(items, ranges...)
	}
	return items, nil
}

// trRange returns the range from lo to hi without the codes in it that stand
// for no character.
func trRange(lo, hi rune) ([]trItem, error) {
	const surrogates, afterSurrogates = 0xd800, 0xe000
	switch {
	case lo > hi:
		return nil, errors.New("is empty")
	case lo < trByte && hi >= trByte:
		// The bytes from lo on, as in \1-\377.
		if lo >= utf8.RuneSelf {
			return nil, errors.New("goes from a character to a byte")
		}
		return []trItem{{lo: lo, hi: utf8.RuneSelf - 1}, {lo: trByte + utf8.RuneSelf, hi: hi}}, nil
	case lo < surrogates && hi >= afterSurrogates && hi < trByte:
		return []trItem{{lo: lo, hi: surrogates - 1}, {lo: afterSurrogates, hi: hi}}, nil
	}
	return []trItem{{lo: lo, hi: hi}}, nil
}

// trRepeat returns the [x*] or [x*n] that set starts with, if it does.
func trRepeat(set string) string {
	if set[0] != '[' || len(set) == 1 {
		return ""
	}
	_, n, err := trChar(set[1:])
	if err != nil {
		return ""
	}
	count, ok := strings.CutPrefix(set[1+n:], "*")
	count = strings.TrimLeft(count, "0123456789")
	if !ok || !strings.HasPrefix(count, "]") {
		return ""
	}
	return set[:len(set)-len(count)+1]
}

// trChar returns the first character of set, which must not be empty, and the
// number of bytes it takes there. Bytes that make up a character are one,
// even if they are written as escapes, as in \303\251.
func trChar(set string) (c rune, n int, err error) {
	var p [utf8.UTFMax]byte
	for i := range p {
		if n == len(set) {
			break
		}
		b, size, err := trCharByte(set[n:])
		if err != nil {
			return 0, 0, err
		}
		if i == 0 && b < utf8.RuneSelf {
			return rune(b), size, nil
		}
		p[i] = b
		n += size
		if c, size := utf8.DecodeRune(p[:i+1]); size > 1 {
			return c, n, nil
		}
		if utf8.FullRune(p[:i+1]) {
			break
		}
	}
	_, n, err = trCharByte(set)
	return trByte + rune(p[0]), n, err
}

// trCharByte returns the first byte of set, or the one that the escape there
// stands for, and the length of that. The escapes are those of printf, and
// any other character after a backslash stands for itself.
func trCharByte(set string) (b byte, n int, err error) {
	if set[0] != '\\' || len(set) == 1 {
		return set[0], 1, nil
	}
	text, n, _ := unescape(set, false, true)
	if len(text) != 1 {
		return set[1], 2, nil
	}
	if n == 4 && '4' <= set[1] && set[1] <= '7' {
		return 0, 0, fmt.Errorf("%s is too large for a byte", set[:n])
	}
	return text[0], n, nil
}
