package main

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"slices"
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
	latest  chan struct{} // closed when there is a later Read, or nil
	back    []byte        // put back by unread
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

func (t *terminal) Read(p []byte) (int, error) { return t.read(p, nil) }

var errReleased = errors.New("the keyboard has been released")

// A held is a terminal until gone is closed.
type held struct {
	t    *terminal
	gone chan struct{}
}

func (h held) Read(p []byte) (int, error) { return h.t.read(p, h.gone) }

// read is Read, given up when gone is closed, or when there is a later one: a command can
// end while a goroutine of it still reads, as telnet does when the other end hangs up, and
// that must not get the line that is typed next.
func (t *terminal) read(p []byte, gone chan struct{}) (int, error) {
	later := make(chan struct{})
	t.mu.Lock()
	stop := t.stop
	if t.latest != nil {
		close(t.latest)
	}
	t.latest = later
	t.mu.Unlock()
	t.reading.Lock()
	defer t.reading.Unlock()
	select {
	case <-gone:
		return 0, errReleased
	case <-later:
		return 0, errReleased
	default:
	}
	t.mu.Lock()
	if len(t.back) > 0 {
		t.rest.data, t.back = append(t.back, t.rest.data...), nil
	}
	t.mu.Unlock()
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
		case <-gone:
			return 0, errReleased
		case <-later:
			return 0, errReleased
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

// unread has the next Read return p first.
func (t *terminal) unread(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.back = append(slices.Clone(p), t.back...)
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
	return ok && isTerminal(f)
}

// isTerminal tells a terminal from other devices, such as /dev/null.
func isTerminal(f *os.File) bool {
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
	return c.input(false, func(t *unix.Termios) {
		t.Lflag &^= unix.ICANON | unix.ECHO | unix.IEXTEN
		t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 1, 0
		t.Cc[unix.VSUSP], t.Cc[unix.VQUIT] = disabledKey, disabledKey
	})
}

// Unread puts back what was read from Keys. The terminal has not shown it, and what it
// has of a line that is not complete can no longer be corrected. Without a repl only a
// later command that takes the keyboard gets it, and not one that reads standard input.
func (c *console) Unread(p []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.repl != nil {
		c.repl.unread(p)
	} else if c.tty != nil {
		c.tty.unread(p)
	}
}

var _ shell.QueryTerminal = (*console)(nil)

// Input is Keys for telnet.
func (c *console) Input(m shell.Mode) (io.Reader, func(), error) {
	return c.input(m == shell.Hidden, func(t *unix.Termios) {
		if m == shell.Raw {
			t.Iflag &^= unix.BRKINT | unix.ICRNL | unix.IGNCR | unix.INLCR | unix.INPCK |
				unix.ISTRIP | unix.IXON | unix.PARMRK
			t.Oflag &^= unix.OPOST
			t.Lflag &^= unix.ICANON | unix.ECHO | unix.IEXTEN | unix.ISIG
			t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 1, 0
			return
		}
		t.Cc[unix.VEOL] = ']' & 0x1f
		if m == shell.Hidden {
			t.Lflag &^= unix.ECHO
		}
	})
}

// Resized calls f at each SIGWINCH.
func (c *console) Resized(f func()) (stop func()) {
	sig, done := make(chan os.Signal, 1), make(chan struct{})
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for {
			select {
			case <-sig:
				f()
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(sig)
		close(done)
	}
}

// input gives a command the keyboard, with the terminal set as change says until it
// calls the function returned. With drop, what it has not read by then is gone.
func (c *console) input(drop bool, change func(*unix.Termios)) (io.Reader, func(), error) {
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
	set := *was
	change(&set)
	if err := unix.IoctlSetTermios(fd, setTermios, &set); err != nil {
		return nil, nil, err
	}
	c.held = true
	request := uint(setTermios)
	if drop {
		request = setTermiosFlush
	}
	restore := func() { unix.IoctlSetTermios(fd, request, was) }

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
	gone := make(chan struct{})
	return held{keys, gone}, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		close(gone)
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
