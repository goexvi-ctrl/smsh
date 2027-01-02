package shell

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// askedTerm is a QueryTerminal. To the question for a page it has the keys that answer
// gives typed, each string in a Read of its own.
type askedTerm struct {
	t         *testing.T
	answer    func(page string) []string
	interrupt func() bool
	inUse     bool

	mu     sync.Mutex
	keys   chan string
	gone   chan struct{} // closed by release
	asked  []string
	back   string
	screen strings.Builder
}

func (a *askedTerm) Is(stream any) bool { return stream == any(a) }
func (a *askedTerm) Size() (int, int)   { return 1000, 80 }

func (a *askedTerm) Keys() (io.Reader, func(), error) {
	if a.inUse {
		return nil, nil, errors.New("in use")
	}
	a.inUse = true
	a.keys, a.gone = make(chan string, 9), make(chan struct{})
	return a, func() { a.inUse = false; close(a.gone) }, nil
}

func (a *askedTerm) Read(p []byte) (int, error) {
	select {
	case s := <-a.keys:
		if s == "^C" {
			a.interrupt()
			return 0, ErrInterrupted
		}
		return copy(p, s), nil
	case <-a.gone:
		return 0, io.ErrClosedPipe
	}
}

func (a *askedTerm) Unread(p []byte) {
	if !a.inUse {
		a.t.Error("Unread is called after release")
	}
	a.back += string(p)
}

var question = regexp.MustCompile("^\x1b\\]7717;man;([^;\a]*)\a\x1b\\[c$")

func (a *askedTerm) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if m := question.FindSubmatch(p); m != nil {
		if !a.inUse {
			a.t.Error("the question comes before Keys, and the answer would be shown")
		}
		a.asked = append(a.asked, string(m[1]))
		for _, s := range a.answer(string(m[1])) {
			a.keys <- s
		}
		return len(p), nil
	}
	if strings.Contains(string(p), "\x1b") {
		a.t.Errorf("%q on the screen", p)
	}
	return a.screen.Write(p)
}

// run runs src and returns what is on the screen after it.
func (a *askedTerm) run(src string) string {
	sh := New()
	sh.SetTerminal(a)
	a.interrupt = sh.Interrupt
	a.asked, a.back = nil, ""
	a.screen.Reset()
	sh.SetOptions(Options{Manview: true})
	sh.Run(src, NewIO(eofReader{}, a, a))
	if a.inUse && a.gone != nil {
		a.t.Errorf("%s: the keyboard is not released", src)
	}
	return a.screen.String()
}

func TestManAsks(t *testing.T) {
	const ok, none, attrs = "#MAN OK NAM#\r", "#MAN NONE NAM#\r", "\x1b[?65;1;9c"
	always := func(s ...string) func(string) []string { return func(string) []string { return s } }
	title := func(page string) string { // the start of what man prints
		src, _ := ManualPage(page)
		return strings.TrimPrefix(strings.SplitN(src, "\n", 2)[0], "# ")
	}
	for _, tc := range []struct {
		src    string
		answer func(string) []string
		asked  string // the pages, with spaces
		shows  string // with the titles of pages for what man prints
		back   string
	}{
		{"man ls; echo $?", always(ok, attrs), "ls", "0\n", ""},
		{"man ls; echo hello world", always(ok + attrs), "ls", "hello world\n", ""},
		{"man [ if fi", always(ok, attrs), "test if if", "", ""},
		{"man ls", always(none, attrs), "ls", title("ls"), ""},
		{"man ls", always(attrs), "ls", title("ls"), ""},
		// An answer in pieces, with other ends of its line, among what the user types.
		{"man ls", always("#MAN O", "K NAM#\r", "\n\x1b[", "?1;2", "c"), "ls", "", ""},
		{"man ls", always("a", "#MAN OK NAM#\n"+attrs), "ls", "", "a"},
		{"man ls", always("echo a\r", ok+"b", attrs+"c"), "ls", "", "echo a\rbc"},
		{"man ls", always("x\x1b[A", attrs), "ls", title("ls"), "x\x1b[A"},
		// A page after another, and only one of them shown.
		{"man ls grep", func(page string) []string {
			if page == "ls" {
				return []string{none, attrs}
			}
			return []string{ok, attrs}
		}, "ls grep", title("ls"), ""},
		{"man nosuch ls; echo $?", always(ok, attrs), "ls", "man: no page for nosuch\n1\n", ""},
		{"(man ls); { man ls; }", always(ok, attrs), "ls ls", "", ""},
		{"set +o manview; man ls; set -o manview; man if", always(ok, attrs), "if", title("ls"), ""},
		// A script starts without the option.
		{"smsh -c 'man ls'", always(ok, attrs), "", title("ls"), ""},
		{"smsh -o manview -c 'man ls'", always(ok, attrs), "ls", "", ""},
		// The text is wanted.
		{"man -w 70 ls", always(ok, attrs), "", title("ls"), ""},
		{"man ls | head -n 1", always(ok, attrs), "", title("ls"), ""},
		{"man ./man/ls.md", always(ok, attrs), "", title("ls"), ""},
		{"man ls >/dev/null", always(ok, attrs), "", "", ""},
		{"man ls & wait", always(ok, attrs), "", title("ls"), ""},
		{"man ls; echo $?", always("^C"), "ls", "", ""},
	} {
		a := &askedTerm{t: t, answer: tc.answer}
		got := a.run(tc.src)
		if asked := strings.Join(a.asked, " "); asked != tc.asked {
			t.Errorf("%s asks for %q, want %q", tc.src, asked, tc.asked)
		}
		if got != tc.shows && (!strings.Contains(tc.shows, " - ") || !strings.HasPrefix(got, tc.shows)) {
			t.Errorf("%s shows %.100q, want %q", tc.src, got, tc.shows)
		}
		if a.back != tc.back {
			t.Errorf("%s puts %q back, want %q", tc.src, a.back, tc.back)
		}
	}

	a := &askedTerm{t: t, answer: always(ok, attrs), inUse: true}
	if got := a.run("man ls"); !strings.HasPrefix(got, title("ls")) || a.asked != nil {
		t.Errorf("with the keyboard in use man asks for %q and shows %.100q", a.asked, got)
	}
}

// man waits once for a terminal that answers nothing, and not in a copy of the shell
// either.
func TestManNoAnswer(t *testing.T) {
	defer func(was time.Duration) { answerTime = was }(answerTime)
	answerTime = 20 * time.Millisecond
	a := &askedTerm{t: t, answer: func(string) []string { return []string{"typed"} }}
	got := a.run("(man ls | cat >/dev/null; man ls); man ls; man grep")
	if strings.Join(a.asked, " ") != "ls" || a.back != "typed" {
		t.Errorf("man asks for %q and puts %q back", a.asked, a.back)
	}
	if strings.Count(got, "list directory contents") < 2 || !strings.Contains(got, "\ngrep - ") {
		t.Errorf("man shows %.200q", got)
	}
}
