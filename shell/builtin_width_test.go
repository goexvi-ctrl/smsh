package shell

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/rivo/uniseg"

	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

const (
	family = "👩\u200d👩\u200d👧" // one character of five code points
	eAcute = "e\u0301"
)

func TestWidthCommands(t *testing.T) {
	const tabError = ": bad tab stops: "
	for _, tc := range []struct {
		src, in, want string
		status        int
	}{
		{"fold", strings.Repeat("a", 81), strings.Repeat("a", 80) + "\na", 0},
		{"fold -w 3", "abcdefg\n\nab\n", "abc\ndef\ng\n\nab\n", 0},
		{"fold -w 3", "abc", "abc", 0},
		{"fold -w 010", "123456789012", "1234567890\n12", 0},
		{"fold -w 3", "漢字漢\n", "漢\n字\n漢\n", 0},
		{"fold -w 1", "漢a漢字", "漢\na\n漢\n字", 0}, // wider than the line
		{"fold -w 2", eAcute + eAcute + eAcute, eAcute + eAcute + "\n" + eAcute, 0},
		{"fold -w 2", "a" + family + "b", "a\n" + family + "\nb", 0},
		{"fold -w 1", "\xff\xfe\xe6\xbc", "\xff\n\xfe\n\xe6\n\xbc", 0},
		{"fold -w 8", "a\tb", "a\t\nb", 0},
		{"fold -w 4", "\ta\tb", "\t\na\n\t\nb", 0},
		{"fold -w 3", "abc\bde", "abc\bd\ne", 0},
		{"fold -w 3", "abc\rdef\r\n", "abc\rdef\r\n", 0},
		{"fold -b -w 3", "漢a\tbc\bd", "漢\na\tb\nc\bd", 0},
		{"fold -b -w 2", eAcute + "漢", eAcute + "\n漢", 0}, // not inside a character
		{"fold -s -w 5", "ab cd ef\n", "ab \ncd ef\n", 0},
		{"fold -s -w 5", "abcdefg hi jk\n", "abcde\nfg \nhi jk\n", 0},
		{"fold -s -w 5", "a\tbc d", "a\n\t\nbc d", 0},
		{"fold -s -w 4", "a bcd\te", "a \nbcd\n\t\ne", 0},
		{"fold -s -w 4", "ab \u0301cde", "ab \u0301c\nde", 0}, // an accent on a space
		{"fold -bs -w 4", "漢 漢 a", "漢 \n漢 \na", 0},
		{"fold -w 0", "", "fold: bad width: \"0\" is not a number from 1 to 1000000\n", 2},
		{"fold -w -3", "", "fold: bad width: \"-3\" is not a number from 1 to 1000000\n", 2},
		{"fold -w 99999999999999999999", "", "fold: bad width: \"99999999999999999999\" is not a number from 1 to 1000000\n", 2},

		{"rev", "abc\n\nde", "cba\n\ned\n", 0},
		{"rev", "a" + eAcute + family + "🇩🇪🇫🇷漢\n", "漢🇫🇷🇩🇪" + family + eAcute + "a\n", 0},
		{"rev", "a\xff\u0301\xfeb\xc3\n", "\xc3b\xfe\u0301\xffa\n", 0},
		{"rev", "\u0600\xffa\x00\r\n", "\r\x00a\xff\u0600\n", 0},

		{"expand", "a\tb\n\tc", "a       b\n        c", 0},
		{"expand -t 4", "\ta\tb\n", "    a   b\n", 0},
		{"expand -4", "\ta\tb\n", "    a   b\n", 0},
		{"expand -i -4", "\ta\tb\n", "    a\tb\n", 0},
		{"expand -t 3,6", "\ta\tb\tc\n", "   a  b c\n", 0},
		{"expand -3,6", "\ta\tb\tc\n", "   a  b c\n", 0},
		{"expand -t '3 6'", "\ta\tb\tc\n", "   a  b c\n", 0},
		{"expand -t 3 -t 6", "\ta\tb\tc\n", "   a  b c\n", 0},
		{"expand -t 010", "\ta", "          a", 0},
		{"expand -i", " \ta\t \n\tb\t", "        a\t \n        b\t", 0},
		{"expand", "漢\ta\n" + eAcute + "\ta\n" + family + "\ta\n", "漢      a\n" + eAcute + "       a\n" + family + "      a\n", 0},
		{"expand", "ab\b\tc\rd\te\n", "ab\b       c\rd       e\n", 0},
		{"expand", "\b\b\ta\xff\t", "\b\b        a\xff      ", 0},
		{"expand -t 0", "", "expand" + tabError + "\"0\" is not a number from 1 to 10000\n", 2},
		{"expand -t 99999999999", "", "expand" + tabError + "\"99999999999\" is not a number from 1 to 10000\n", 2},
		{"expand -t +4", "", "expand" + tabError + "\"+4\" is not a number from 1 to 10000\n", 2},
		{"expand -t 8,4", "", "expand" + tabError + "4 comes after 8\n", 2},
		{"expand -t 4,4", "", "expand" + tabError + "4 comes after 4\n", 2},
		{"expand -t ''", "", "expand" + tabError + "the list is empty\n", 2},

		{"unexpand", "        a        b\n", "\ta        b\n", 0},
		{"unexpand", "         a", "\t a", 0},
		{"unexpand", "   \t  a\n  \t\n", "\t  a\n\t\n", 0},
		{"unexpand", "                ", "\t\t", 0},
		{"unexpand -a", "        a       b\n", "\ta\tb\n", 0},
		{"unexpand -t 4", "    a   b\n", "\ta\tb\n", 0},
		{"unexpand -a", "1234567 a\n", "1234567 a\n", 0}, // one space
		{"unexpand -a", "1234567\ta\n", "1234567\ta\n", 0},
		{"unexpand -a", "1234567  a\n", "1234567\t a\n", 0},
		{"unexpand -a", "1234567 \ta\n", "1234567\t\ta\n", 0},
		{"unexpand -t 2,5", "     a  b", "\t\ta  b", 0},
		{"unexpand -t 2,5", "       a", "\t\t  a", 0},
		{"unexpand -t 2,5", "\t\t\t a", "\t\t\t a", 0},
		{"unexpand -a", "漢      a\n" + eAcute + "       a\n", "漢\ta\n" + eAcute + "\ta\n", 0},
		{"unexpand -a", "ab\b       c\n", "ab\b\tc\n", 0},
		{"unexpand -t ''", "", "unexpand" + tabError + "the list is empty\n", 2},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q: status %d\n got %q\nwant %q", tc.src, tc.in, status, got, tc.want)
		}
	}
	for _, cmd := range []string{"fold", "fold -s", "rev", "expand", "unexpand", "unexpand -a"} {
		if got, status := runIn(t, cmd, ""); got != "" || status != 0 {
			t.Errorf("%s of nothing: status %d, output %q", cmd, status, got)
		}
		if got, status := runIn(t, cmd+" -Z", ""); status != 2 || !strings.Contains(got, "Z") {
			t.Errorf("%s -Z: status %d, output %q", cmd, status, got)
		}
	}
}

// slowFold is fold as its description reads, one line at a time.
func slowFold(line string, width int, bytes, spaces bool) string {
	var chars []string
	for line != "" {
		n, _, _ := firstChar([]byte(line), true)
		chars = append(chars, line[:n])
		line = line[n:]
	}
	column := func(chars []string) int {
		col := 0
		for _, c := range chars {
			switch {
			case bytes:
				col += len(c)
			case c == "\t":
				col = col/8*8 + 8
			case c == "\b":
				col = max(0, col-1)
			case c == "\r":
				col = 0
			default:
				col += textfmt.Width(c)
			}
		}
		return col
	}
	var out strings.Builder
	for {
		// The longest start of the line that fits, but at least so much that
		// the next character does not start at column 0.
		n := 0
		for n < len(chars) && (column(chars[:n]) == 0 || column(chars[:n+1]) <= width) {
			n++
		}
		if n == len(chars) {
			return out.String() + strings.Join(chars, "")
		}
		if spaces {
			for i := n; i > 0; i-- {
				if chars[i-1] == " " || chars[i-1] == "\t" {
					n = i
					break
				}
			}
		}
		out.WriteString(strings.Join(chars[:n], "") + "\n")
		chars = chars[n:]
	}
}

func randomWidths(rnd *rand.Rand, most int) string {
	alphabet := []string{"a", "b", "c", "x", " ", " ", "\t", "\b", "\r", "漢", eAcute, "\u0301", family,
		"\u200d", "🇩", "\xff", "\xe6\xbc", "\u0600", "한", "\x00", "\u0e33"}
	var b strings.Builder
	for n := rnd.Intn(most); n > 0; n-- {
		b.WriteString(alphabet[rnd.Intn(len(alphabet))])
	}
	return b.String()
}

func TestRandomWidth(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 1500; i++ {
		text := randomWidths(rnd, 60)
		width := 1 + rnd.Intn(20)
		for _, flags := range []string{"", "-b ", "-s ", "-bs "} {
			cmd := "fold " + flags + "-w " + strconv.Itoa(width)
			want := slowFold(text, width, strings.Contains(flags, "b"), strings.Contains(flags, "s"))
			if got, _ := runIn(t, cmd, text); got != want {
				t.Fatalf("%s of %q\n got %q\nwant %q", cmd, text, got, want)
			}
		}

		// unexpand changes nothing that expand can see.
		for _, stops := range []string{"1", "2", "8", "3,4,9", "1,20"} {
			want, _ := runIn(t, "expand -t "+stops, text)
			if strings.Contains(want, "\t") {
				t.Fatalf("expand -t %s of %q gives %q", stops, text, want)
			}
			if got, _ := runIn(t, "unexpand -t "+stops+" | expand -t "+stops, text); got != want {
				t.Fatalf("unexpand -t %s of %q\n got %q\nwant %q", stops, text, got, want)
			}
		}
	}
}

// Characters are the same however the input arrives.
func FuzzCharReader(f *testing.F) {
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		f.Add([]byte(randomWidths(rnd, 40)))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		if len(text) > maxChar/2 {
			return
		}
		var got []byte
		rest := text
		in := newCharReader(iotest.OneByteReader(bytes.NewReader(text)))
		for {
			char, width := in.next()
			if char == nil {
				break
			}
			n, w, ok := firstChar(rest, true)
			if !ok || !bytes.Equal(char, rest[:n]) || width != w {
				t.Fatalf("%q: at %q got %q, width %d, not %q, width %d", text, rest, char, width, rest[:n], w)
			}
			if w != textfmt.Width(string(char)) {
				t.Fatalf("%q: width %d, not %d", char, w, textfmt.Width(string(char)))
			}
			rest = rest[n:]
			got = append(got, char...)
		}
		if !bytes.Equal(got, text) {
			t.Fatalf("%q became %q", text, got)
		}
		// Text without the characters that firstChar treats by itself.
		if clean := strings.ToValidUTF8(string(text), "?"); !strings.ContainsAny(clean, "\r\n") {
			if got := string(reverseChars([]byte(clean))); got != uniseg.ReverseString(clean) {
				t.Fatalf("%q reversed is %q, not %q", clean, got, uniseg.ReverseString(clean))
			}
		}
	})
}

func TestWidthFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("ab"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("\tc\n"), 0o666)
	const nope, isDir = "nope: no such file or directory\n", ".: is a directory\n"
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"expand f g", "ab      c\n", 0}, // one line goes on in the next file
		{"unexpand -a f g", "ab\tc\n", 0},
		{"fold -w 8 f g", "ab\t\nc\n", 0},
		{"rev f g", "ba\nc\t\n", 0},
		{"expand - g <f", "ab      c\n", 0},
		{"expand nope . g", "expand: " + nope + "expand: " + isDir + "        c\n", 1},
		{"unexpand nope . g", "unexpand: " + nope + "unexpand: " + isDir + "\tc\n", 1},
		{"fold nope . g", "fold: " + nope + "fold: " + isDir + "\tc\n", 1},
		{"rev nope . g", "rev: " + nope + "rev: " + isDir + "c\t\n", 1},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, sh.Status(), got, tc.want)
		}
	}
}

// The commands of this file and of builtin_columns.go, as filters.
var widthFilters = []string{"fold", "fold -s", "rev", "expand", "unexpand", "unexpand -a", "paste", "paste -s", "paste - -", "comm - /dev/null"}

// A line of 10 MB takes well under a second, and even one of 256 KB would take
// minutes if the time grew with the square of its length.
func TestVeryLongLines(t *testing.T) {
	for _, unit := range []string{"a", " ", "\t", "a ", "漢", "\u0301", "\u0600", "\xff", "👩\u200d", "\x00"} {
		size := 256 << 10
		if unit == "a" {
			size = 10 << 20
		}
		text := strings.Repeat(unit, size/len(unit)) + "\n"
		for _, cmd := range append([]string{"fold -s -w 1000000", "expand -t 1"}, widthFilters...) {
			start := time.Now()
			out := &countWriter{}
			var errs strings.Builder
			New().Run(cmd, NewIO(strings.NewReader(text), out, &errs))
			if d := time.Since(start); d > 30*time.Second || errs.Len() > 0 {
				t.Errorf("%s of %d KB of %q: %v, errors %q", cmd, size>>10, unit, d, errs.String())
			}
		}
	}
}

func TestWidthInterrupt(t *testing.T) {
	dir := tempDir(t)
	for _, cmd := range []string{"fold", "fold -s", "fold -b", "rev", "expand", "unexpand -a", "paste", "paste -s", "paste - ", "comm /dev/null"} {
		for _, src := range []string{cmd + " /dev/zero >/dev/null", "while :; do echo ' a\tb'; done | " + cmd + " - >/dev/null"} {
			if out, status := interruptRun(t, dir, src); status != 130 || out != "" {
				t.Errorf("%s: status %d, output %q", src, status, out)
			}
		}
	}
}

// When the reader of the output leaves, the commands stop without a message.
func TestWidthClosedPipe(t *testing.T) {
	for _, cmd := range widthFilters {
		if cmd == "paste -s" {
			continue // its one line never ends
		}
		src := "while :; do echo a; done | " + cmd + " | head -n 1"
		if got, status := timedRun(t, tempDir(t), src); strings.TrimSpace(strings.ReplaceAll(got, "\ta", "")) != "a" || status != 0 {
			t.Errorf("%s: status %d, output %q", src, status, got)
		}
	}
	for _, cmd := range widthFilters {
		name, _, _ := strings.Cut(cmd, " ")
		for _, e := range []struct {
			err  error
			want string
		}{
			{io.ErrClosedPipe, ""},
			{errors.New("disk full"), name + ": write error: disk full\n"},
		} {
			in := &countReader{r: strings.NewReader(strings.Repeat("ab\n", 200000))}
			var errs strings.Builder
			status := New().Run(cmd, NewIO(in, &fullDisk{err: e.err}, &errs))
			if status != 1 || errs.String() != e.want || in.total == 600000 {
				t.Errorf("%s: %v: status %d, errors %q, %d bytes read", cmd, e.err, status, errs.String(), in.total)
			}
		}
	}
}

// Output does not wait for more input than it needs.
func TestWidthStreams(t *testing.T) {
	for _, cmd := range widthFilters {
		if cmd == "paste -s" {
			continue
		}
		in, w := io.Pipe()
		r, out := io.Pipe()
		go func() {
			New().Run(cmd, NewIO(in, out, io.Discard))
			out.Close()
		}()
		go io.WriteString(w, "a\nb\nc\n")
		got := make(chan string, 1)
		go func() {
			line, _ := readLine(r)
			got <- line
		}()
		select {
		case line := <-got:
			if line != "a" && line != "a\tb" {
				t.Errorf("%s: got %q", cmd, line)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: no output before the end of the input", cmd)
		}
		w.Close()
		io.Copy(io.Discard, r)
	}
}

// What has no line breaks is not held in memory, not even by fold -s, for
// which the zeros are a word without an end.
func TestWidthMemory(t *testing.T) {
	const size = 32 << 20
	for _, cmd := range []string{"fold -s", "unexpand -a"} {
		var before runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		in := &heapReader{r: io.LimitReader(zeros{}, size), left: size}
		New().Run(cmd, NewIO(in, io.Discard, io.Discard))
		if in.left != 0 || in.most > before.HeapAlloc+16<<20 {
			t.Errorf("%s: %d bytes unread, %d MB in use", cmd, in.left, (in.most-before.HeapAlloc)>>20)
		}
	}
}
