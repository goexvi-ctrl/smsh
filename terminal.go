package main

import (
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/goexvi-ctrl/smsh/shell"
)

// A terminal is standard input for an interactive shell. A Read of the real
// one cannot be called off, so it is done in a goroutine, and Read here stops
// waiting for it at an interrupt. What the user types next then goes to the
// next Read.
type terminal struct {
	in   io.Reader
	want chan struct{} // asks for a read of in
	got  chan input

	mu      sync.Mutex
	stop    chan struct{} // closed at an interrupt
	reading sync.Mutex    // held by Read, for the fields below
	asked   bool
	rest    input
}

type input struct {
	data []byte
	err  error
}

func newTerminal(in io.Reader) *terminal {
	t := &terminal{
		in:   in,
		want: make(chan struct{}, 1),
		got:  make(chan input, 1),
		stop: make(chan struct{}),
	}
	go func() {
		// Only when asked: what the shell does not read is for whoever has the
		// terminal after it.
		for range t.want {
			buf := make([]byte, 4096)
			n, err := t.in.Read(buf)
			t.got <- input{buf[:n], err}
		}
	}()
	return t
}

func (t *terminal) Read(p []byte) (int, error) {
	t.mu.Lock()
	stop := t.stop
	t.mu.Unlock()
	t.reading.Lock()
	defer t.reading.Unlock()
	if len(t.rest.data) == 0 && t.rest.err == nil {
		if !t.asked {
			t.asked = true
			t.want <- struct{}{}
		}
		select {
		case t.rest = <-t.got:
			t.asked = false
		case <-stop:
			return 0, shell.ErrInterrupted
		}
	}
	if len(t.rest.data) > 0 {
		n := copy(p, t.rest.data)
		t.rest.data = t.rest.data[n:]
		return n, nil
	}
	err := t.rest.err
	t.rest.err = nil // ^D is not the end of a terminal
	return 0, err
}

// interrupt makes each Read that is waiting return shell.ErrInterrupted.
func (t *terminal) interrupt() {
	t.mu.Lock()
	defer t.mu.Unlock()
	close(t.stop)
	t.stop = make(chan struct{})
}

// repl runs sh at the terminal. ^C stops the command, or drops the line being
// typed, and not smsh.
func repl(sh *shell.Shell, sio *shell.IO) {
	t := newTerminal(sio.In())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT)
	go func() {
		for range sig {
			io.WriteString(sio.Err(), "\n") // the terminal has shown ^C
			sh.Interrupt()
			t.interrupt()
		}
	}()
	sio = shell.NewIO(t, sio.Out(), sio.Err())
	sh.SetInteractive(true)
	sh.RunStartup(sio)
	sh.REPL(sio)
}
