package shell

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"
)

func TestWcChars(t *testing.T) {
	for _, tc := range []struct{ src, in, want string }{
		{"wc -m", "", "       0\n"},
		{"wc -m", "h\u00e9\u6f22\U0001f44d\n", "       5\n"},
		{"wc -m", "a\xff\x80b", "       4\n"}, // a byte that is part of no character is one
		{"wc -m", "\xed\xa0\x80\xc0\x80", "       5\n"},
		{"wc -m", "a\xe6\xbc", "       3\n"}, // cut short
		{"wc -c", "\u00e9\n", "       3\n"},
		{"wc", "\u00e9 a\n", "       1       2       5\n"},
		{"wc -cm", "\u00e9 a\n", "       4       5\n"},
		{"wc -mlwc", "\u00e9 a\n", "       1       2       4       5\n"},
		{"wc -w", "a\u00a0b\u3000c\n", "       1\n"},
		{"wc -m -", "\u00e9\n", "       2 -\n"},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != 0 {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
	}
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("\u00e9\n"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("\u6f22\u6f22"), 0o666)
	const want = "       2 f\nwc: nope: no such file or directory\n       2 g\n       4 total\n"
	if got := output(inDir(t, dir), "wc -m f nope g"); got != want {
		t.Errorf("got %q", got)
	}
}

// It makes no difference where the input is cut into blocks.
func TestWcBlocks(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 2000; i++ {
		text := mixedText(r, 40)
		n, err := countText(iotest.OneByteReader(strings.NewReader(text)), true)
		if err != nil || n.chars != int64(utf8.RuneCountInString(text)) || n.bytes != int64(len(text)) {
			t.Fatalf("%q: %+v, %v", text, n, err)
		}
	}
	long := strings.Repeat("a\u6f22\U0001f44d\xe6", 20000)
	n, _ := countText(strings.NewReader(long), true)
	if n.chars != 80000 {
		t.Errorf("%d characters", n.chars)
	}
}

// mixedText returns up to n pieces of text, some of them not UTF-8.
func mixedText(r *rand.Rand, n int) string {
	pieces := []string{
		"a", "a", "b", "c", "z", "A", "B", "-", "0", "9", " ", "\n", "\x00", "\x7f",
		"\u00e0", "\u00e9", "\u00c9", "\u6f22", "\u20ac", "\U0001f44d", "\xc3", "\xa9", "\xff", "\xe6\xbc", "\xf0\x9f",
	}
	var b strings.Builder
	for i := r.Intn(n + 1); i > 0; i-- {
		piece := pieces[r.Intn(len(pieces))]
		b.WriteString(strings.Repeat(piece, 1+r.Intn(3)))
	}
	return b.String()
}
