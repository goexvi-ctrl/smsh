package main

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"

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

// A console is the terminal that smsh runs at, as a shell.Terminal.
type console struct {
	sh *shell.Shell

	mu   sync.Mutex
	repl *terminal // the standard input of an interactive shell, or nil
	tty  *terminal // /dev/tty, if there is no repl and it has been needed
	held bool      // a command has the keyboard
}

// newConsole returns the terminal for sh, or nil if it is one that cannot do
// what a shell.Terminal has to.
func newConsole(sh *shell.Shell) *console {
	if term := os.Getenv("TERM"); term == "" || term == "dumb" {
		return nil
	}
	return &console{sh: sh}
}

func (c *console) Is(stream any) bool {
	if t, ok := stream.(*terminal); ok {
		stream = t.in
	}
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), getTermios)
	return err == nil
}

func (c *console) Size() (lines, columns int) {
	for fd := range 3 {
		if ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ); err == nil {
			return int(ws.Row), int(ws.Col)
		}
	}
	return 0, 0
}

// Keys has the terminal pass on each key at once and not show it. Only the
// keys for an interrupt still do what they did.
func (c *console) Keys() (io.Reader, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held {
		return nil, nil, errors.New("the keyboard is in use")
	}
	keys := c.repl
	if keys == nil {
		// Standard input can be a file or a pipe.
		if c.tty == nil {
			tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
			if err != nil {
				return nil, nil, err
			}
			c.tty = newTerminal(tty)
		}
		keys = c.tty
	}
	f, ok := keys.in.(*os.File)
	if !ok {
		return nil, nil, errors.New("the keyboard is not a terminal")
	}
	fd := int(f.Fd())
	was, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil, nil, err
	}
	raw := *was
	raw.Lflag &^= unix.ICANON | unix.ECHO | unix.IEXTEN
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	raw.Cc[unix.VSUSP], raw.Cc[unix.VQUIT] = disabledKey, disabledKey
	if err := unix.IoctlSetTermios(fd, setTermios, &raw); err != nil {
		return nil, nil, err
	}
	c.held = true
	restore := func() { unix.IoctlSetTermios(fd, setTermios, was) }

	// What ends smsh must not leave the terminal like this.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGHUP)
	if c.repl == nil {
		signal.Notify(sig, syscall.SIGINT) // repl has it otherwise
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case s := <-sig:
				if s == syscall.SIGINT {
					c.sh.Interrupt()
					keys.interrupt()
					continue
				}
				restore()
				signal.Reset(s)
				syscall.Kill(os.Getpid(), s.(syscall.Signal))
			}
		}
	}()
	return keys, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		signal.Stop(sig)
		close(done)
		restore()
		c.held = false
	}, nil
}

// repl runs sh at the terminal, which is c unless that is nil. ^C stops the
// command, or drops the line being typed, and not smsh.
func repl(sh *shell.Shell, c *console, sio *shell.IO) {
	t := newTerminal(sio.In())
	if c != nil {
		c.repl = t
	}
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
