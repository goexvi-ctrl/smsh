package shell

import (
	"io"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"
)

func TestTr(t *testing.T) {
	for _, tc := range []struct{ args, in, want string }{
		// Two sets.
		{`a-c x-z`, "abcd", "xyzd"},
		{`abc xy`, "abcd", "xyyd"},
		{`a xyz`, "abc", "xbc"},
		{`aba 123`, "abc", "32c"}, // the last one holds
		{`a-cb 1234`, "abc", "143"},
		{`'' x`, "abc", "abc"},
		{`a -`, "abc", "-bc"},
		{`-- -a x-z`, "a-", "yx"},
		{`a-b-c 1-5`, "abc-", "1243"},
		{`a- 12`, "a-", "12"},
		{`'a\-c' 123`, "a-bc", "12b3"},
		{`'[a-z]' '[A-Z]'`, "[ab]", "[AB]"},

		// Characters, whole ones.
		{"\u00e9 e", "\u00e9\u00e8\u6f22", "e\u00e8\u6f22"},
		{"e \u6f22", "ee\u00e9", "\u6f22\u6f22\u00e9"},
		{"\u00e0-\u00e9 a-j", "\u00e0\u00e8\u00e9\u00ea", "aij\u00ea"},
		{"\u00c0-\u00de \u00e0-\u00fe", "\u00c9\u00ca", "\u00e9\u00ea"},
		{"-d \u00e9", "\u00e8\u00e9\xc3\xa9\xc3", "\u00e8\xc3"},
		{"a b", "a\xe6\xbc", "b\xe6\xbc"}, // cut short
		{"\x01-\U0010ffff x", "a\u6f22\U0001f44d\x00\xff", "xxx\x00\xff"},
		{"\x01-\U0010ffff \x02-\U0010ffff", "a\ud7ff\ue000", "b\ue000\ue001"},

		// Bytes.
		{`'\303\251' e`, "\u00e9\xc3", "e\xc3"},
		{`-d '\303'`, "\u00e9\xc3a", "\u00e9a"},
		{`'\377' x`, "a\xff\u00ff", "ax\u00ff"},
		{`a '\377'`, "ab", "\xffb"},
		{`-d '\200-\377'`, "a\u00e9\u6f22\xffb", "ab"},
		{`'\200-\377' '?'`, "a\u00e9b\xff", "a??b?"},
		{`'\200-\377' '\0-\177'`, "\u00e9\xe1", "C)a"},
		{`-d '\1-\11\13-\377'`, "a\u00e9\n\x00", "\n\x00"},
		{`-cd '\0-\177'`, "a\u00e9\n\xff", "a\n"},
		{`-cd '\200-\377'`, "a\u00e9\n\xff", "\u00e9\xff"},
		{`-c '\200-\377' x`, "a\u00e9\xff", "x\u00e9\xff"},
		{`-s '\200-\377'`, "aa\u00e9\u00e9\xff\xff\U0001f3cf", "aa\u00e9\xff\U0001f3cf"},

		// Escapes.
		{`'\n\t' '\t\n'`, "a\n\t", "a\t\n"},
		{`'\\' /`, `a\b`, "a/b"},
		{`'a\' 12`, `a\b`, "12b"},
		{`'\[\z\c' 123`, "[zc", "123"},
		{`'\60-\62' a-c`, "0123", "abc3"},

		// -d
		{`-d a-c`, "abcdcba", "d"},
		{`-d ''`, "abc", "abc"},
		{`-d '[x*2]'`, "ax*2[]", "a"},
		{`-d '[:lower'`, "a:b[l", "ab"},
		{`-d '[.a.]'`, "[a.]b", "b"},
		{`-d '[=]'`, "[=]b", "b"},

		// -c
		{`-cd 'a-zA-Z0-9\n'`, "a-b \u00e9\xff_9\n", "ab9\n"},
		{`-Cd a`, "a\u00e9b", "a"},
		{`-cs 'a-zA-Z' '\n'`, "one, two\u2014three\n\n", "one\ntwo\nthree\n"},
		{`-c a xyz`, "\x00\x01ab\u6f22\xff", "zzazzz"},
		{`-c a '\377'`, "ab\u00e9", "a\xff\xff"},
		{`-c '' x`, "ab\u00e9", "xxx"},
		{`-c -d ''`, "ab\u00e9", ""},
		{`-cs a`, "aabb\u00e9\u00e9\xff\xff", "aab\u00e9\xff"},
		{`-cds a a`, "aabbaa", "a"},

		// -s
		{`-s a`, "aabb", "abb"},
		{`-s ''`, "aabb", "aabb"},
		{`-s ab xy`, "aabbcc", "xycc"},
		{`-s ab xy`, "xxyyaab", "xyxy"},
		{`-s a b`, "abab", "b"},
		{`-s ' ' '\n'`, "a  b \n c", "a\nb\nc"},
		{"-s \u00e9", "\u00e9\u00e9ee", "\u00e9ee"},
		{"-s \u00e9 e", "\u00e9\u00e9eeaa", "eaa"},
		{`-ds a b`, "aabbabcc", "bcc"},
		{`-ds '[:upper:]' '[:alpha:]'`, "AAbbAb11", "b11"},

		// Classes.
		{`'[:lower:]' '[:upper:]'`, "a\u00e9\u00dfz\u00c91\u044f\u03c9\xff", "A\u00c9\u00dfZ\u00c91\u042f\u03a9\xff"},
		{`'[:upper:]' '[:lower:]'`, "A\u00c9b\u042f", "a\u00e9b\u044f"},
		{`'[:lower:][:upper:]' '[:upper:][:lower:]'`, "aBc\u00c9", "AbC\u00e9"},
		{`'x-z[:lower:]' '123[:upper:]'`, "axz", "AXZ"}, // the last one holds
		{`'[:lower:]0-2' '[:upper:]a-c'`, "z012", "Zabc"},
		{`-s '[:upper:]' '[:lower:]'`, "AAbb\u00c9\u00e9--", "ab\u00e9--"},
		{`'[:upper:]_' a-z-`, "ABZ_\u00c9", "abz-\u00c9"},
		{`'[:digit:]' a-j`, "0909x", "ajajx"},
		{`'[:space:]' '\n'`, "a b\tc\u3000d", "a\nb\nc\nd"},
		{`'[:space:][:punct:]' _`, "a b,\u201cc", "a_b__c"},
		{`-cd '[:alnum:]-_'`, "a-_.b\u00e9", "a-_b\u00e9"},
		{`-d '[:digit:]-z'`, "a1-z", "a"},
	} {
		if got, status := runIn(t, "tr "+tc.args, tc.in); got != tc.want || status != 0 {
			t.Errorf("tr %s of %q: status %d\n got %q\nwant %q", tc.args, tc.in, status, got, tc.want)
		}
	}
}

// The classes in ASCII are those of C.
func TestTrClasses(t *testing.T) {
	var ascii strings.Builder
	for c := range rune(128) {
		ascii.WriteRune(c)
	}
	between := func(ranges string) string {
		return strings.Map(func(c rune) rune {
			for i := 0; i < len(ranges); i += 2 {
				if rune(ranges[i]) <= c && c <= rune(ranges[i+1]) {
					return c
				}
			}
			return -1
		}, ascii.String())
	}
	for class, ranges := range map[string]string{
		"alpha": "AZaz", "digit": "09", "alnum": "09AZaz", "upper": "AZ", "lower": "az", "space": "\t\r  ",
		"blank": "\t\t  ", "punct": "!/:@[`{~", "print": " ~", "graph": "!~", "cntrl": "\x00\x1f\x7f\x7f", "xdigit": "09AFaf",
	} {
		if got, status := runIn(t, "tr -cd '[:"+class+":]'", ascii.String()); got != between(ranges) || status != 0 {
			t.Errorf("%s: %q, status %d", class, got, status)
		}
	}
}

func TestTrErrors(t *testing.T) {
	const usage = "usage: tr [-cs] set1 set2, tr [-c] -d set1, tr [-c] -s set1, tr [-c] -ds set1 set2"
	const place = " in set2 has to be in the place of [:lower:] or [:upper:] in set1, to convert case"
	for _, tc := range []struct{ args, want string }{
		{``, usage},
		{`a`, usage},
		{`-c a`, usage},
		{`a b c`, usage},
		{`-d a b`, usage},
		{`-ds a`, usage},
		{`-s a b c`, usage},
		{`a ''`, "set2 is empty"},
		{`z-a x`, "the range z-a is empty"},
		{`x '\172-a'`, `the range \172-a is empty`},
		{"'\u00e9-\\377' x", "the range \u00e9-\\377 goes from a character to a byte"},
		{`-d '\400'`, `\400 is too large for a byte`},
		{`'[:foo:]' x`, "unknown class [:foo:]"},
		{`-d '[::]'`, "unknown class [::]"},
		{`-d '[=a=]'`, "[=a=] is not supported"},
		{`-d 'a-[:digit:]'`, "a range that ends with [:digit:]"},
		{`a '[x*3]'`, "[x*3] is not supported; the last character of set2 is repeated as needed"},
		{`-c a '[\n*]'`, `[\n*] is not supported; the last character of set2 is repeated as needed`},
		{`a-z '[:upper:]'`, "[:upper:]" + place},
		{`'[:lower:]' '[:lower:]'`, "[:lower:]" + place},
		{`'[:alpha:]' '[:upper:]'`, "[:upper:]" + place},
		{`'xy[:lower:]' 'x[:upper:]'`, "[:upper:]" + place},
		{`a 'b[:upper:]'`, "[:upper:]" + place},
		{`'[:lower:]x' '[:upper:]'`, "set1 goes on after [:upper:] in set2"},
		{`-c '[:lower:]' '[:upper:]'`, "[:upper:] in set2 cannot be used with -c"},
	} {
		if got, status := runIn(t, "tr "+tc.args, "abc"); got != "tr: "+tc.want+"\n" || status != 1 {
			t.Errorf("tr %s: status %d\n got %q\nwant %q", tc.args, status, got, tc.want)
		}
	}
}

// slowTr is the definition of tr, for sets without classes.
type slowTr struct {
	set1, set2                  []rune
	complement, delete, squeeze bool
}

func (s slowTr) run(text string) string {
	has := func(set []rune, c rune) bool {
		if slices.Contains(set, c) {
			return true
		}
		if c < utf8.RuneSelf || c >= trByte {
			return false
		}
		for _, b := range []byte(string(c)) {
			if !slices.Contains(set, trByte+rune(b)) {
				return false
			}
		}
		return true
	}
	last := rune(trNone)
	var out []byte
	put := func(c rune) {
		squeezed := has(s.set1, c) != s.complement
		if s.set2 != nil {
			squeezed = has(s.set2, c)
		}
		if c != last || !s.squeeze || !squeezed {
			out = appendTr(out, c)
		}
		last = c
	}
	become := func(c rune) rune {
		for i, from := range slices.Backward(s.set1) {
			if from == c {
				return s.set2[min(i, len(s.set2)-1)]
			}
		}
		return c
	}
	for _, c := range trRunes(text) {
		in := has(s.set1, c) != s.complement
		switch {
		case in && s.delete:
		case s.delete || s.set2 == nil || !in:
			put(c)
		case s.complement:
			put(s.set2[len(s.set2)-1])
		case slices.Contains(s.set1, c):
			put(become(c))
		default:
			for _, b := range []byte(string(c)) {
				put(become(trByte + rune(b)))
			}
		}
	}
	return string(out)
}

func trRunes(text string) []rune {
	var runes []rune
	for i, c := range text {
		if c == utf8.RuneError && text[i] >= utf8.RuneSelf && !strings.HasPrefix(text[i:], "\ufffd") {
			c = trByte + rune(text[i])
		}
		runes = append(runes, c)
	}
	return runes
}

// randomTrSet returns a set as it is written, and its characters.
func randomTrSet(r *rand.Rand) (string, []rune) {
	var b strings.Builder
	set := []rune{}
	for i := r.Intn(5); i > 0; i-- {
		var from, to rune
		switch r.Intn(4) {
		case 0:
			from = '0' + r.Int31n(70)
		case 1:
			from = 0xe0 + r.Int31n(12)
		case 2:
			from = trByte + 0x80 + r.Int31n(0x80)
		default:
			from = 'a' + r.Int31n(4)
		}
		to = from
		if r.Intn(2) == 0 {
			to += r.Int31n(6)
			if from >= trByte {
				to = min(trByte+0xff, from+r.Int31n(128))
			}
		}
		write := func(c rune) {
			for _, c := range appendTr(nil, c) {
				b.WriteString(`\` + string([]byte{'0' + c>>6, '0' + c>>3&7, '0' + c&7}))
			}
		}
		write(from)
		if to != from {
			b.WriteByte('-')
			write(to)
		}
		for c := from; c <= to; c++ {
			set = append(set, c)
		}
		// Two bytes in a row could make a character.
		b.WriteByte('.')
		set = append(set, '.')
	}
	return b.String(), set
}

func TestTrRandom(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	changed := 0
	for i := 0; i < 50000; i++ {
		s := slowTr{complement: r.Intn(3) == 0, delete: r.Intn(3) == 0, squeeze: r.Intn(2) == 0}
		text1, set1 := randomTrSet(r)
		s.set1 = set1
		sets := []string{text1}
		if s.delete == s.squeeze || !s.delete && r.Intn(2) == 0 {
			var text2 string
			text2, s.set2 = randomTrSet(r)
			if len(s.set2) == 0 {
				continue
			}
			sets = append(sets, text2)
		}
		run, err := newTrRun(sets, s.complement, s.delete, s.squeeze)
		if err != nil {
			t.Fatalf("%q: %v", sets, err)
		}
		in := mixedText(r, 30)
		want := s.run(in)
		if want != in {
			changed++
		}
		if got := string(run.text([]byte(in))); got != want {
			t.Fatalf("%q %+v of %q\n got %q\nwant %q", sets, s, in, got, want)
		}
	}
	if changed < 10000 {
		t.Errorf("only %d changed anything", changed)
	}
}

// No set makes it panic, and it makes no difference where the input is cut
// into blocks.
func FuzzTr(f *testing.F) {
	for _, set := range []string{`a-z`, `[:lower:]`, `[:upper:]`, `\303-\377`, "\u00e0-\u6f22", `[x*]`, `[=a=]`, `\`, `a-`, "\xe6-\xe7", `[:`} {
		f.Add(set, `[:upper:]`, "ab\u00e9\xe6\xbc", uint8(0))
		f.Add(set, `\0-\377`, "ab\u00e9\u00e9\xe6\xbc", uint8(5))
	}
	f.Fuzz(func(t *testing.T, set1, set2, text string, flags uint8) {
		for _, sets := range [][]string{{set1}, {set1, set2}} {
			var got [2]strings.Builder
			for i, in := range []io.Reader{strings.NewReader(text), iotest.OneByteReader(strings.NewReader(text))} {
				args := []string{"-C", "-d", "-s"}
				for bit := 2; bit >= 0; bit-- {
					if flags>>bit&1 == 0 {
						args = slices.Delete(args, bit, bit+1)
					}
				}
				args = append(append(args, "--"), sets...)
				biTr(New(), NewIO(in, &got[i], &got[i]), args)
			}
			if got[0].String() != got[1].String() {
				t.Errorf("%q of %q: %q, byte by byte %q", sets, text, got[0].String(), got[1].String())
			}
		}
	})
}

// A character may be cut by the end of a block.
func TestTrBlocks(t *testing.T) {
	in := "a" + strings.Repeat("\u6f22\u00e9", 40000)
	if got, _ := runIn(t, "tr \u6f22 x", in); got != "a"+strings.Repeat("x\u00e9", 40000) {
		t.Errorf("wrong output, %d bytes", len(got))
	}
}

func TestTrStreams(t *testing.T) {
	if got, _ := timedRun(t, tempDir(t), "while :; do echo y; done | tr -c '\\n' z | head -n 1"); got != "z\n" {
		t.Errorf("got %q", got)
	}
}

// A long set does not take the square of its length.
func TestTrLongSet(t *testing.T) {
	start := time.Now()
	set := strings.Repeat("abcdefghij\u6f22", 30000)
	run, err := newTrRun([]string{set, set}, false, false, true)
	if err != nil || string(run.text([]byte("aab\u6f22"))) != "ab\u6f22" {
		t.Errorf("wrong output, or %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}
