package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// A DialFunc connects to an address, such as "router:23" or "[::1]:23", for a
// command. It gives up when ctx is done, which is, or comes from, the one that the
// host gave to SetContext. The command closes the connection when all that came
// from it has been written.
//
// If the connection has the method CloseWrite, as a net.TCPConn does, telnet calls
// it at the end of its input.
type DialFunc func(ctx context.Context, address string) (net.Conn, error)

// RegisterTelnet adds the command telnet, which makes its connections with dial, or
// by itself if that is nil. Without it there is no such command, and the shell uses
// no network. Like RegisterBuiltin it is for all shells, and to be called before
// starting any.
func RegisterTelnet(dial DialFunc) {
	if dial == nil {
		dial = dialTCP
	}
	reg("telnet", "connect to a port of another computer", func(s *Shell, sio *IO, args []string) int {
		return s.telnet(sio, args, dial)
	})
}

const (
	telnetPort = "23"
	// telnetPatience is how long each address of a host has to answer.
	telnetPatience = 15 * time.Second
	// telnetSilence is how long nothing has to come after the end of a file or a
	// pipe before the other end is told of it. Some web servers drop a request
	// whose sender has ended; an echo or a printer waits for that.
	telnetSilence = time.Second
	// maxOwed is how many bytes of answers about options may wait for a server
	// that asks and does not read.
	maxOwed = 1 << 20
	// telnetEscape is ^].
	telnetEscape = ']' & 0x1f
)

const telnetCommands = `quit        end the connection
send brk    send a break; also ayt (are you there), ip (interrupt), escape (^])
Return      back to the connection
`

func dialTCP(ctx context.Context, address string) (net.Conn, error) {
	return (&net.Dialer{Timeout: telnetPatience}).DialContext(ctx, "tcp", address)
}

// telnetAddress returns the host and the port of a command line.
func telnetAddress(args []string) (host, port string, err error) {
	if len(args) == 0 || len(args) > 2 || args[0] == "" {
		return "", "", errors.New("usage: telnet host [port]")
	}
	// An IPv6 address can be as it is in a link.
	host, port = strings.TrimSuffix(strings.TrimPrefix(args[0], "["), "]"), telnetPort
	if len(args) == 2 {
		n, err := net.LookupPort("tcp", args[1])
		if err != nil || n == 0 {
			return "", "", fmt.Errorf("%s is not a port", args[1])
		}
		port = fmt.Sprint(n)
	}
	return host, port, nil
}

func (s *Shell) telnet(sio *IO, args []string, dial DialFunc) int {
	args, ok := parseFlags("telnet", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	host, port, err := telnetAddress(args)
	if err != nil {
		errf(sio, "telnet", "%v", err)
		return 2
	}
	// Done when this command is, and with it everything that it started.
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	c := &telnetCall{ctx: ctx, in: sio.in, out: &textOut{sio: sio, cmd: "telnet"}, screen: io.Discard,
		typed: newMailbox[telnetInput](), toSend: newMailbox[telnetParcel](), last: '\n'}
	if term, ok := s.term.(ModeTerminal); ok && term.Is(sio.In()) {
		c.term = term
		for _, w := range []io.Writer{sio.out, sio.err} {
			if term.Is(rawWriter(w)) {
				c.screen = w
			}
		}
		c.shown = term.Is(sio.Out())
		c.stream.terminal, _ = s.getVar("TERM")
		rows, cols := term.Size()
		c.stream.resize(cols, rows)
	}
	// What is not from the other end is for a user, and not for a pipe.
	say := func(format string, args ...any) {
		if c.term != nil {
			fmt.Fprintf(sio.err, format+"\n", args...)
		}
	}
	say("Trying %s...", host)
	c.conn, err = dial(ctx, net.JoinHostPort(host, port))
	if err != nil {
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		return errf(sio, "telnet", "%s: %s", host, netErr(err))
	}
	// For a read and a write that wait.
	stop := context.AfterFunc(ctx, func() { c.conn.SetDeadline(time.Now()) })
	defer stop()
	say("Connected to %s.\nEscape character is '^]'.", host)
	if c.term != nil {
		defer c.term.Resized(func() { c.typed.put(telnetInput{resized: true}) })()
	}

	end, err := c.run(port == telnetPort)
	c.conn.Close()
	if c.mode == Raw && c.last != '\n' {
		io.WriteString(c.screen, "\r\n")
	}
	c.deafen()
	switch {
	case s.ctx.Err() != nil:
		return statusInterrupted
	case end == telnetClosed:
		say("Connection closed by foreign host.")
	case end == telnetQuit:
		say("Connection closed.")
	case end == telnetFailed:
		return errf(sio, "telnet", "%s: %s", host, netErr(err))
	}
	return c.out.finish(0)
}

// netErr is pathErr for the errors of package net.
func netErr(err error) string {
	var dns *net.DNSError
	var number syscall.Errno
	var timeout net.Error
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "no such host"
	case errors.As(err, &number):
		if number == syscall.EHOSTUNREACH && runtime.GOOS == "ios" {
			// Also what iOS says when the user does not let the app.
			return "no route to host. If it is on your own network, see that access is " +
				"allowed in Settings > Privacy & Security > Local Network."
		}
		return number.Error()
	case errors.As(err, &timeout) && timeout.Timeout():
		return "no answer"
	}
	return err.Error()
}

// telnetEnd is how it ended, if it was not interrupted.
type telnetEnd int

const (
	telnetClosed  telnetEnd = iota // by the other end
	telnetQuit                     // by the user, at the prompt
	telnetFailed                   // the connection was lost
	telnetStopped                  // nobody takes the output any more
)

// A telnetInput is one thing for the loop of telnetCall.run to do.
type telnetInput struct {
	p       []byte
	keys    bool          // p are single keys, and not lines
	sent    chan struct{} // closed when p has gone, if not nil
	eof     bool          // nothing more will come
	resized bool
}

// A telnetParcel is something to send. If last, it ends the input of the other end.
type telnetParcel struct {
	p    []byte
	sent chan struct{}
	last bool
	owed bool // an answer about options
}

// A telnetCall is one connection of the command. One goroutine, that of run, does
// everything but wait for the network and for input.
type telnetCall struct {
	ctx    context.Context
	conn   net.Conn
	stream telnetStream
	in     io.Reader    // if it is not the terminal
	term   ModeTerminal // if it is
	out    *textOut
	shown  bool // out is the screen
	last   byte // of what was written there
	screen io.Writer

	typed   *mailbox[telnetInput]
	todo    []telnetInput // taken from it
	toSend  *mailbox[telnetParcel]
	owed    atomic.Int64
	silence *time.Timer // since the input ended, or nil

	mode    Mode
	release func() // of the keyboard, or nil if it is not ours now
	unheard chan struct{}
}

func (c *telnetCall) run(begin bool) (telnetEnd, error) {
	received := make(chan []byte)
	var lost error
	go func() {
		defer close(received)
		for {
			b := make([]byte, 32<<10)
			n, err := c.conn.Read(b)
			if n > 0 {
				select {
				case received <- b[:n]:
				case <-c.ctx.Done():
					return
				}
			}
			if err != nil {
				if err != io.EOF {
					lost = err
				}
				return
			}
		}
	}()
	go c.send()
	if begin {
		c.answer(c.stream.begin())
	}
	if c.term == nil {
		go c.feed()
	} else if err := c.follow(); err != nil {
		return telnetFailed, err
	}
	for {
		var silent <-chan time.Time
		if c.silence != nil {
			silent = c.silence.C
		}
		select {
		case <-c.ctx.Done():
			return telnetStopped, nil
		case <-silent:
			c.silence = nil
			c.toSend.put(telnetParcel{last: true})
		case p, ok := <-received:
			if !ok {
				if lost != nil {
					return telnetFailed, lost
				}
				return telnetClosed, nil
			}
			if c.silence != nil {
				c.silence.Reset(telnetSilence)
			}
			data, reply := c.stream.receive(p)
			c.answer(reply)
			if c.owed.Load() > maxOwed {
				return telnetFailed, errors.New("the other end asks for options without end")
			}
			if len(data) > 0 {
				if _, err := c.out.Write(data); err != nil {
					return telnetStopped, nil
				}
				if c.shown {
					c.last = data[len(data)-1]
				}
			}
			if c.term != nil {
				if err := c.follow(); err != nil {
					return telnetFailed, err
				}
			}
		case <-c.typed.news:
			for c.todo = c.typed.take(); len(c.todo) > 0; {
				e := c.todo[0]
				c.todo = c.todo[1:]
				quit, err := c.input(e)
				switch {
				case err != nil:
					return telnetFailed, err
				case quit:
					return telnetQuit, nil
				}
			}
		}
	}
}

// input does what e asks for.
func (c *telnetCall) input(e telnetInput) (quit bool, err error) {
	switch {
	case e.resized:
		rows, cols := c.term.Size()
		c.answer(c.stream.resize(cols, rows))
	case e.eof && c.term != nil: // ^D
		c.toSend.put(telnetParcel{last: true})
	case e.eof:
		c.silence = time.NewTimer(telnetSilence)
	case e.keys:
		p, rest, escaped := bytes.Cut(e.p, []byte{telnetEscape})
		if len(p) > 0 {
			if !c.stream.echoes() {
				c.screen.Write(echoed(p))
			}
			c.toSend.put(telnetParcel{p: c.stream.keys(p)})
		}
		if escaped {
			return c.ask(rest)
		}
	case c.term != nil && bytes.HasSuffix(e.p, []byte{telnetEscape}):
		// The line begun is dropped.
		return c.ask(nil)
	default:
		c.toSend.put(telnetParcel{p: c.stream.lines(e.p), sent: e.sent})
	}
	return false, nil
}

// answer sends p, which is not the user's.
func (c *telnetCall) answer(p []byte) {
	if len(p) > 0 {
		c.owed.Add(int64(len(p)))
		c.toSend.put(telnetParcel{p: p, owed: true})
	}
}

// send sends what is in c.toSend, until the command is done. That the connection is
// lost is for the one who reads from it to find out.
func (c *telnetCall) send() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.toSend.news:
		}
		for _, e := range c.toSend.take() {
			if len(e.p) > 0 {
				c.conn.Write(e.p)
			}
			if e.owed {
				c.owed.Add(-int64(len(e.p)))
			}
			if half, ok := c.conn.(interface{ CloseWrite() error }); ok && e.last {
				half.CloseWrite()
			}
			if e.sent != nil {
				close(e.sent)
			}
		}
	}
}

// feed takes the input from a file or a pipe. Each part goes before the next is read.
func (c *telnetCall) feed() {
	b := make([]byte, 32<<10)
	for {
		n, err := c.in.Read(b)
		if n > 0 {
			sent := make(chan struct{})
			c.typed.put(telnetInput{p: bytes.Clone(b[:n]), sent: sent})
			select {
			case <-sent:
			case <-c.ctx.Done():
				return
			}
		}
		if err != nil {
			c.typed.put(telnetInput{eof: true})
			return
		}
	}
}

// follow takes what is typed in the mode that the options now ask for.
func (c *telnetCall) follow() error {
	mode := Lines
	if c.stream.byCharacter() {
		mode = Raw
	} else if c.stream.echoes() {
		mode = Hidden
	}
	if c.release != nil && mode == c.mode {
		return nil
	}
	c.deafen()
	in, release, err := c.term.Input(mode)
	if err != nil {
		return err
	}
	unheard := make(chan struct{})
	c.mode, c.release, c.unheard = mode, release, unheard
	go func() {
		defer close(unheard)
		b := make([]byte, 4096)
		for {
			n, err := in.Read(b)
			if n > 0 {
				c.typed.put(telnetInput{p: bytes.Clone(b[:n]), keys: mode == Raw})
			}
			if err == io.EOF {
				c.typed.put(telnetInput{eof: true})
			}
			if err != nil {
				return
			}
		}
	}()
	return nil
}

// deafen gives the keyboard back.
func (c *telnetCall) deafen() {
	if c.release != nil {
		c.release()
		<-c.unheard
		c.release, c.mode = nil, Lines
	}
}

// ask is the prompt that ^] gives. Nothing is read from the other end meanwhile.
// ahead are keys that were typed after the ^].
func (c *telnetCall) ask(ahead []byte) (quit bool, err error) {
	if c.mode == Raw {
		io.WriteString(c.screen, "\r")
	}
	io.WriteString(c.screen, "\n")
	c.deafen()
	var others []telnetInput
	for _, e := range append(c.todo, c.typed.take()...) {
		if e.keys {
			ahead = append(ahead, e.p...)
		} else {
			others = append(others, e)
		}
	}
	ahead = bytes.ReplaceAll(ahead, []byte("\r"), []byte("\n"))
	for {
		io.WriteString(c.screen, "telnet> ")
		line, err := c.line(&ahead)
		if err != nil {
			if err == io.EOF { // ^D
				io.WriteString(c.screen, "\n")
			}
			return true, nil
		}
		c.last = '\n'
		words := strings.Fields(strings.ToLower(line))
		back := len(words) == 0
		switch {
		case back:
		case strings.HasPrefix("quit", words[0]), strings.HasPrefix("close", words[0]), words[0] == "exit":
			return true, nil
		case words[0] == "send" && len(words) == 2:
			p := map[string][]byte{
				"brk": {telIAC, telBRK}, "break": {telIAC, telBRK}, "ayt": {telIAC, telAYT},
				"ip": {telIAC, telIP}, "escape": {telnetEscape},
			}[words[1]]
			if back = p != nil; back {
				c.toSend.put(telnetParcel{p: p})
			}
		}
		if back {
			if len(ahead) > 0 {
				others = append(others, telnetInput{p: bytes.ReplaceAll(ahead, []byte("\n"), []byte("\r")), keys: true})
			}
			c.todo = others
			return false, c.follow()
		}
		io.WriteString(c.screen, telnetCommands)
	}
}

// line reads a line, of which ahead may be the start, or more.
func (c *telnetCall) line(ahead *[]byte) (string, error) {
	line, rest, whole := bytes.Cut(*ahead, []byte("\n"))
	*ahead = rest
	c.screen.Write(line)
	if whole {
		io.WriteString(c.screen, "\n")
		return string(line), nil
	}
	in, release, err := c.term.Input(Lines)
	if err != nil {
		return "", err
	}
	defer release()
	b := make([]byte, 256)
	for {
		n, err := in.Read(b)
		if err != nil {
			return "", err
		}
		line = append(line, b[:n]...)
		if text, ok := bytes.CutSuffix(line, []byte("\n")); ok {
			return string(text), nil
		}
		if bytes.HasSuffix(line, []byte{telnetEscape}) {
			io.WriteString(c.screen, "\n")
			return "", nil
		}
	}
}

// echoed is how keys are shown that the other end does not show.
func echoed(p []byte) []byte {
	var out []byte
	for _, b := range p {
		switch {
		case b == '\r':
			out = append(out, "\r\n"...)
		case b == 0x7f || b == '\b':
			out = append(out, "\b \b"...)
		case b < 0x20 && b != '\t':
			out = append(out, '^', b+'@')
		default:
			out = append(out, b)
		}
	}
	return out
}

// A mailbox takes things without ever waiting, for one goroutine to see to.
type mailbox[T any] struct {
	news chan struct{} // there are some
	mu   sync.Mutex
	all  []T
}

func newMailbox[T any]() *mailbox[T] { return &mailbox[T]{news: make(chan struct{}, 1)} }

func (m *mailbox[T]) put(e T) {
	m.mu.Lock()
	m.all = append(m.all, e)
	m.mu.Unlock()
	select {
	case m.news <- struct{}{}:
	default:
	}
}

func (m *mailbox[T]) take() []T {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := m.all
	m.all = nil
	return all
}
