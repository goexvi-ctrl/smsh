package main

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

type screen struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// waitFor waits until the screen shows text, and clears it.
func (s *screen) waitFor(t *testing.T, text string) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		if s.b.String() == text {
			s.b.Reset()
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Fatalf("the screen shows %q, want %q", s.b.String(), text)
}

func TestTerminal(t *testing.T) {
	in, keys := io.Pipe()
	term := newTerminal(in)
	sh := shell.New()
	sh.SetVar("PS1", "$ ")
	sh.SetVar("PS2", "> ")
	var scr screen
	done := make(chan bool)
	go func() {
		sh.REPL(shell.NewIO(term, &scr, &scr))
		close(done)
	}()
	interrupt := func() {
		time.Sleep(30 * time.Millisecond)
		sh.Interrupt()
		term.interrupt()
	}
	scr.waitFor(t, "$ ")
	interrupt() // at the prompt
	scr.waitFor(t, "$ ")
	io.WriteString(keys, "if true\n")
	scr.waitFor(t, "> ")
	interrupt() // and it drops the unfinished command
	scr.waitFor(t, "$ ")
	io.WriteString(keys, "echo $?\n")
	scr.waitFor(t, "130\n$ ")
	io.WriteString(keys, "sleep 60; echo no\n")
	interrupt()
	scr.waitFor(t, "$ ")
	io.WriteString(keys, "read x; echo no\n") // a command waiting for input
	interrupt()
	scr.waitFor(t, "$ ")
	io.WriteString(keys, "read x; echo got $x\n")
	io.WriteString(keys, "this\n")
	scr.waitFor(t, "got this\n$ ")
	io.WriteString(keys, "cat\n")
	io.WriteString(keys, "a\nb\n")
	scr.waitFor(t, "a\nb\n")
	interrupt()
	scr.waitFor(t, "$ ")
	keys.Close()
	scr.waitFor(t, "\n")
	<-done
}

// A command that has ended can have left a Read behind. What is typed then is for the
// next one, such as that of the prompt.
func TestTerminalLaterRead(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	term := newTerminal(r)
	left := make(chan error, 1)
	go func() {
		_, err := term.Read(make([]byte, 10))
		left <- err
	}()
	for waits := false; !waits; time.Sleep(time.Millisecond) {
		term.mu.Lock()
		waits = term.latest != nil
		term.mu.Unlock()
	}
	got := make(chan string, 1)
	go func() {
		b := make([]byte, 10)
		n, _ := term.Read(b)
		got <- string(b[:n])
	}()
	if err := <-left; err != errReleased {
		t.Errorf("the Read left behind returns %v", err)
	}
	io.WriteString(w, "line\n")
	if s := <-got; s != "line\n" {
		t.Errorf("the next one gets %q", s)
	}
}
