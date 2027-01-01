package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeTerm is a Terminal with a screen that can be looked at. The test calls
// next between the keys.
type fakeTerm struct {
	t              *testing.T
	lines, columns int
	rows           []string // the last ones, from the top of the screen
	col            int      // of the cursor, which is in the last of rows
	next           func(f *fakeTerm) string
	held           bool
	interrupt      func() bool
	keysErr        error
}

func (f *fakeTerm) Is(stream any) bool { return stream == any(f) }

func (f *fakeTerm) Size() (int, int) { return f.lines, f.columns }

func (f *fakeTerm) Keys() (io.Reader, func(), error) {
	if f.keysErr != nil {
		return nil, nil, f.keysErr
	}
	f.held = true
	return f, func() { f.held = false }, nil
}

func (f *fakeTerm) Read(p []byte) (int, error) {
	if !f.held {
		return 0, io.EOF // as standard input
	}
	keys := f.next(f)
	if keys == "^C" {
		f.interrupt()
		return 0, ErrInterrupted
	}
	return copy(p, keys), nil
}

var escapes = regexp.MustCompile("^\x1b\\[(H|J|K|7m|m)")

// Write is the screen, of ASCII only. It shows reverse video in { }.
func (f *fakeTerm) Write(p []byte) (int, error) {
	if len(f.rows) == 0 {
		f.rows = []string{""}
	}
	for text := string(p); text != ""; {
		last := &f.rows[len(f.rows)-1]
		c := text[0]
		if esc := escapes.FindString(text); esc != "" {
			text = text[len(esc):]
			switch esc[2:] {
			case "H":
				f.col = 0
				if !strings.HasPrefix(text, "\x1b[J") {
					f.t.Error("the cursor goes home and does not clear the screen")
				}
				f.rows = []string{""}
			case "K":
				*last = (*last)[:f.col]
			case "7m":
				*last += "{"
			case "m":
				*last += "}"
			}
			continue
		}
		text = text[1:]
		switch {
		case c == '\n':
			f.rows, f.col = append(f.rows, ""), 0
			f.rows = f.rows[max(0, len(f.rows)-f.lines):]
		case c == '\r':
			f.col = 0
		case c < ' ' || c > '~':
			f.t.Errorf("%q on the screen", c)
		default:
			*last += string(c)
			f.col++
			if n := len(strings.NewReplacer("{", "", "}", "").Replace(*last)); n > f.columns {
				f.t.Errorf("a row has %d columns: %q", n, *last)
			}
		}
	}
	return len(p), nil
}

func (f *fakeTerm) screen() string { return strings.Join(f.rows, "\n") }

// runMore runs src with f as its terminal and returns stderr and the status.
func runMore(f *fakeTerm, dir, src string) (string, int) {
	sh := New()
	sh.SetDir(dir)
	sh.SetTerminal(f)
	f.interrupt = sh.Interrupt
	var errs strings.Builder
	status := sh.Run(src, NewIO(f, f, &errs))
	if f.held {
		f.t.Error("the keyboard is not released")
	}
	return errs.String(), status
}

func TestMore(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) { os.WriteFile(dir+"/"+name, []byte(text), 0o666) }
	var text strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&text, "line %d\n", i)
	}
	write("f", text.String())
	write("short", "a\nb\nc\nd\n")
	write("x", "tab\there\x1b[31m\x80\r\n0123456789abcdefghijklmnopqrstuvwxyz\n\nend")
	// Each step is keys, and what the screen shows after them.
	for _, tc := range []struct {
		name, src string
		steps     []string
		last      string // on the screen at the end
	}{
		{"fits", "more short", nil, "a\nb\nc\nd\n"},
		{"forward", "more f; echo done", []string{
			"line 1\nline 2\nline 3\nline 4\n{--More--}",
			" ", "line 5\nline 6\nline 7\nline 8\n{--More--}",
			"\n", "line 6\nline 7\nline 8\nline 9\n{--More--}",
			"j", "line 7\nline 8\nline 9\nline 10\n{--More--}",
			"f\x1b[6~", "line 15\nline 16\nline 17\nline 18\n{--More--}",
			"d", "line 17\nline 18\nline 19\nline 20\n{(END)}",
			" "}, "line 18\nline 19\nline 20\ndone\n"},
		{"backward", "cat f | more", []string{
			"line 1\nline 2\nline 3\nline 4\n{--More--}",
			"b", "line 1\nline 2\nline 3\nline 4\n{--More--}",
			"G", "line 17\nline 18\nline 19\nline 20\n{(END)}",
			"b", "line 13\nline 14\nline 15\nline 16\n{--More--}",
			"k", "line 12\nline 13\nline 14\nline 15\n{--More--}",
			"\x1b[A", "line 11\nline 12\nline 13\nline 14\n{--More--}",
			"\x1bOB", "line 12\nline 13\nline 14\nline 15\n{--More--}",
			"u", "line 10\nline 11\nline 12\nline 13\n{--More--}",
			"g", "line 1\nline 2\nline 3\nline 4\n{--More--}",
			"q"}, "line 1\nline 2\nline 3\nline 4\n"},
		{"search", "more < f", []string{
			"line 1\nline 2\nline 3\nline 4\n{--More--}",
			"n", "line 1\nline 2\nline 3\nline 4\n{No pattern to search}",
			"/", "line 1\nline 2\nline 3\nline 4\n/",
			"9x\x7f", "line 1\nline 2\nline 3\nline 4\n/9",
			"\n", "line {9}\nline 10\nline 11\nline 12\n{--More--}",
			"n", "line 1{9}\nline 20\n{(END)}",
			"n", "line 1{9}\nline 20\n{Not found}",
			"N", "line {9}\nline 10\nline 11\nline 12\n{--More--}",
			"?^line .$\n", "{line 8}\n{line 9}\nline 10\nline 11\n{--More--}",
			"n", "{line 7}\n{line 8}\n{line 9}\nline 10\n{--More--}",
			"N", "{line 8}\n{line 9}\nline 10\nline 11\n{--More--}",
			"/\n", "{line 9}\nline 10\nline 11\nline 12\n{--More--}",
			"/(\n", "{line 9}\nline 10\nline 11\nline 12\n{Not a pattern: missi}",
			"/ab\x15\x7f", "{line 9}\nline 10\nline 11\nline 12\n{--More--}",
			"/ab\x1b", "{line 9}\nline 10\nline 11\nline 12\n{--More--}",
			"/7\x1b[B\x1b[5~\x1bOH8\x1b[9~", "{line 9}\nline 10\nline 11\nline 12\n/78",
			"\x1b", "{line 9}\nline 10\nline 11\nline 12\n{--More--}",
			"/0123456789abcdefghijklmnop", "{line 9}\nline 10\nline 11\nline 12\njklmnop",
			"\x15zz\n", "line 9\nline 10\nline 11\nline 12\n{Not found}",
			"q"}, "line 9\nline 10\nline 11\nline 12\n"},
		{"strange", "more x", []string{
			"tab     here^[[31m\n<80>\n0123456789abcdefghijk\nlmnopqrstuvwxyz\n{--More--}",
			"/m<|jkl|^e\n", "0123456789abcdefghi{jk}\n{l}mnopqrstuvwxyz\n\n{e}nd\n{(END)}",
			"q"}, "0123456789abcdefghi{jk}\n{l}mnopqrstuvwxyz\n\n{e}nd\n"},
		{"files", "more none short short", []string{
			"::::::::::::::\nshort\n::::::::::::::\na\n{--More--}",
			" ", "b\nc\nd\n::::::::::::::\n{--More--}",
			"h", "Space, f, Page Down\n  the next screen\nb, Page Up\n  the screen before\n{Press a key to go on}",
			"x", "d, u\n  half a screen down,\n  or up\nReturn, j, Down\n{Press a key to go on}",
			"q", "b\nc\nd\n::::::::::::::\n{--More--}",
			"q"}, "b\nc\nd\n::::::::::::::\n"},
		{"interrupt", "more f; echo no", []string{
			"line 1\nline 2\nline 3\nline 4\n{--More--}",
			"^C"}, "line 1\nline 2\nline 3\nline 4\n"},
		{"function", "f() { for i in 1 2; do more f; done; }; f", []string{
			"line 1\nline 2\nline 3\nline 4\n{--More--}",
			"q", "line 1\nline 2\nline 3\nline 4\n{--More--}",
			"q"}, "line 1\nline 2\nline 3\nline 4\n"},
		{"redirected", "more f f > g; wc -l < g; more f | wc -l; more f & wait; more nothing 2>/dev/null", nil,
			"line 17\nline 18\nline 19\nline 20\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			steps := tc.steps
			f := &fakeTerm{t: t, lines: 5, columns: 21}
			f.next = func(f *fakeTerm) string {
				if len(steps) < 2 {
					t.Fatalf("it waits for a key at\n%s", f.screen())
				}
				if f.screen() != steps[0] {
					t.Errorf("the screen shows\n%s\nand not\n%s", f.screen(), steps[0])
				}
				keys := steps[1]
				steps = steps[2:]
				return keys
			}
			errs, status := runMore(f, dir, tc.src)
			if len(steps) > 0 {
				t.Errorf("ended before %q", steps[0])
			}
			if f.screen() != tc.last {
				t.Errorf("at the end the screen shows\n%s\nand not\n%s", f.screen(), tc.last)
			}
			wantErrs, wantStatus := "", 0
			switch tc.name {
			case "files":
				wantErrs, wantStatus = "more: none: no such file or directory\n", 1
			case "interrupt":
				wantStatus = 130
			case "redirected":
				wantStatus = 1
			}
			if errs != wantErrs || status != wantStatus {
				t.Errorf("stderr %q, status %d", errs, status)
			}
		})
	}
}

func TestMoreWithoutTerminal(t *testing.T) {
	runTable(t, []shTest{
		{"pipe", `printf 'a\033\nb' | more`, "a\033\nb", 0},
		{"missing", `more /nowhere`, "more: /nowhere: no such file or directory\n", 1},
	})
	f := &fakeTerm{t: t, lines: 3, columns: 21, keysErr: errors.New("in use")}
	if errs, status := runMore(f, t.TempDir(), "seq 9 | more"); f.screen() != "8\n9\n" || errs != "" || status != 0 {
		t.Errorf("without a keyboard: %q, %q, %d", f.screen(), errs, status)
	}
	f = &fakeTerm{t: t, lines: 3, columns: 21}
	if errs, status := runMore(f, t.TempDir(), "more"); status != 2 {
		t.Errorf("at the keyboard: %q, %d", errs, status)
	}
}

func within10s(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("still running")
	}
}

// An input without an end can be looked at, and quitting ends what writes it.
func TestMoreEndless(t *testing.T) {
	keys := []string{" ", "/y\n", "b", "q"}
	f := &fakeTerm{t: t, lines: 5, columns: 21, next: func(*fakeTerm) string {
		key := keys[0]
		keys = keys[1:]
		return key
	}}
	within10s(t, func() {
		if errs, status := runMore(f, t.TempDir(), "while :; do echo y; done | more"); errs != "" || status != 0 {
			t.Errorf("%q, %d", errs, status)
		}
	})
}

// Of a long text only the end is kept.
func TestMoreForgets(t *testing.T) {
	sio := NewIO(strings.NewReader(strings.Repeat("0123456789\n", 1000)+strings.Repeat("x", 3*maxHeldLine)), nil, nil)
	text := &heldText{sio: sio, s: New(), w: bufio.NewWriter(io.Discard), names: []string{"-"}, most: 5000}
	for text.read() {
		if text.size > 5000 && len(text.lines) > 1 {
			t.Fatalf("holds %d bytes", text.size)
		}
	}
	if text.end() != 1003 || text.first == 0 {
		t.Errorf("lines %d to %d", text.first, text.end())
	}
}

// After any keys the screen shows consecutive rows of the text, and those that
// the keys lead to.
func TestMoreRandom(t *testing.T) {
	rnd := rand.New(rand.NewSource(5))
	dir := t.TempDir()
	for range 300 {
		var text strings.Builder
		for range rnd.Intn(60) {
			text.WriteString(strings.Repeat("ab\tc d"[:1+rnd.Intn(6)], rnd.Intn(8)) + fmt.Sprint(rnd.Intn(30)) + "\n")
		}
		os.WriteFile(dir+"/f", []byte(text.String()), 0o666)
		f := &fakeTerm{t: t, lines: 2 + rnd.Intn(9), columns: 5 + rnd.Intn(30)}
		var rows []string
		for line := range strings.Lines(text.String()) {
			rows = append(rows, screenRows(strings.TrimSuffix(line, "\n"), f.columns, nil)...)
		}
		page := f.lines - 1
		top, bottom := 0, min(page, len(rows))
		pages, pressed := 0, ""
		f.next = func(f *fakeTerm) string {
			pages++
			got := f.rows[:len(f.rows)-1]
			if !slices.Equal(got, rows[top:bottom]) {
				t.Fatalf("after %q in\n%s\nthe screen shows\n%s\nand not\n%s", pressed, text.String(),
					strings.Join(got, "\n"), strings.Join(rows[top:bottom], "\n"))
			}
			end := bottom == len(rows)
			key := []string{" ", "j", "b", "k", "d", "u", "g", "G"}[rnd.Intn(8)]
			if pages == 40 || end && strings.Contains(" jd", key) {
				key = "q"
			}
			half := max(page/2, 1)
			down := map[string]int{" ": page, "j": 1, "d": half}[key]
			up := map[string]int{"b": page, "k": 1, "u": half, "g": len(rows)}[key]
			switch {
			case down > 0:
				bottom = min(bottom+down, len(rows))
				top = max(top, bottom-page)
			case key == "G":
				bottom = len(rows)
				top = max(0, bottom-page)
			case up > 0:
				top = max(0, top-up)
				bottom = min(top+page, len(rows))
			}
			pressed += key
			return key
		}
		if errs, status := runMore(f, dir, "more f"); errs != "" || status != 0 {
			t.Errorf("%q, %d", errs, status)
		}
		if len(rows) > page && pages == 0 {
			t.Errorf("%d rows on a page of %d, and no prompt", len(rows), page)
		}
	}
}

func TestMoreResize(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/f", []byte("0123456789\nabcdefghij\nk\nl\nm\nn\no\np\n"), 0o666)
	step := 0
	f := &fakeTerm{t: t, lines: 4, columns: 20}
	f.next = func(f *fakeTerm) string {
		step++
		want := []string{"0123456789\nabcdefghij\nk\n{--More--}", "01234\n56789\nabcde\nfghij\n{--Mo}", "0123456789\nabcdefghij\n{--More--}"}
		if f.screen() != want[step-1] {
			t.Errorf("step %d shows\n%s", step, f.screen())
		}
		switch step {
		case 1:
			f.lines, f.columns = 5, 5
			return "x" // no key of more: the text is drawn anew
		case 2:
			f.lines, f.columns = 3, 20
			return "k"
		}
		return "q"
	}
	runMore(f, dir, "more f")
}

func TestMoreGone(t *testing.T) {
	within10s(t, func() {
		f := &fakeTerm{t: t, lines: 3, columns: 20, next: func(*fakeTerm) string { return "/" }}
		sh := New()
		sh.SetTerminal(brokenTerm{f})
		if status := sh.Run("seq 100 | more", NewIO(nil, brokenTerm{f}, nil)); status != 1 {
			t.Errorf("status %d", status)
		}
	})
}

// brokenTerm is a terminal that cannot be written to.
type brokenTerm struct{ *fakeTerm }

func (b brokenTerm) Is(stream any) bool { return stream == any(b) }

func (b brokenTerm) Write([]byte) (int, error) { return 0, errors.New("gone") }

func TestHelpRows(t *testing.T) {
	if got := strings.Join(helpRows(80), "\n"); got != moreHelp {
		t.Errorf("at 80 columns it is\n%s", got)
	}
	words := strings.Fields(moreHelp)
	for width := 1; width < 100; width++ {
		rows := helpRows(width)
		for _, row := range rows {
			if len(row) > width {
				t.Errorf("%q is longer than %d", row, width)
			}
		}
		if width >= 20 && !slices.Equal(strings.Fields(strings.Join(rows, " ")), words) {
			t.Errorf("at %d columns it is\n%s", width, strings.Join(rows, "\n"))
		}
	}
}
