package netcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

// A DialFunc connects to an address, such as "router:23" or "[::1]:23", for a
// command. It gives up when ctx is done, which is, or comes from, the one that the
// host gave to SetContext. The command closes the connection when all that came
// from it has been written.
//
// At the end of its input telnet calls the method CloseWrite, which a *net.TCPConn has,
// so that the rest of the answer can still come. A type that has the *net.TCPConn in it
// has the method too, but not one that has it as a net.Conn. Without it telnet closes the
// connection once nothing has come for a second.
type DialFunc func(ctx context.Context, address string) (net.Conn, error)

// RegisterTelnet adds the command telnet, which makes its connections with dial, or
// by itself if that is nil. Register adds it too, with nil; a host that wants both calls
// this after it. Either also adds the manual pages of this package, all of them. Like
// shell.RegisterBuiltin it is for all shells, and to be called before starting any.
func RegisterTelnet(dial DialFunc) {
	registerPages()
	if dial == nil {
		dial = func(ctx context.Context, address string) (net.Conn, error) {
			return (&network{connect: telnetPatience}).dial(ctx, "tcp", address)
		}
	}
	shell.RegisterBuiltin("telnet", "connect to a port of another computer", builtin("telnet",
		func(c *command, args []string) int { return c.telnet(args, dial) }))
}

const (
	telnetPort = "23"
	// telnetPatience is how long a host has to answer, with all its addresses.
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

// telnet connects to a port and passes on what is typed and what comes back.
func (cmd *command) telnet(args []string, dial DialFunc) int {
	args, ok := cmd.parse(&struct{}{}, "host [port]", args)
	if !ok {
		return statusUsage
	}
	host, port, err := telnetAddress(args)
	if err != nil {
		cmd.errorf("%v", err)
		return statusUsage
	}
	// Done when this command is, and with it everything that it started.
	ctx, cancel := context.WithCancel(cmd.ctx)
	defer cancel()
	c := &telnetCall{ctx: ctx, in: cmd.in, out: &output{c: cmd, name: "-"}, screen: io.Discard,
		typed: newMailbox[telnetInput](), toSend: newMailbox[telnetParcel](), last: '\n'}
	if term, ok := cmd.sh.Terminal().(shell.ModeTerminal); ok && term.Is(cmd.in) {
		c.term = term
		for _, w := range []io.Writer{cmd.out, cmd.err} {
			if term.Is(w) {
				c.screen = whileRunning{cmd.ctx, w}
			}
		}
		c.shown = term.Is(cmd.out)
		c.stream.terminal, _ = cmd.sh.Var("TERM")
		rows, cols := term.Size()
		c.stream.resize(cols, rows)
	}
	// What is not from the other end is for a user, and not for a pipe.
	say := func(format string, args ...any) {
		if c.term != nil {
			fmt.Fprintf(cmd.err, format+"\n", args...)
		}
	}
	say("Trying %s...", printable(host))
	c.conn, err = dial(ctx, net.JoinHostPort(host, port))
	if err != nil {
		return cmd.lost(err)
	}
	// For a read and a write that wait.
	stop := context.AfterFunc(ctx, func() { c.conn.SetDeadline(time.Now()) })
	defer stop()
	say("Connected to %s.\nEscape character is '^]'.", printable(host))
	if c.term != nil {
		defer c.term.Resized(func() { c.typed.put(telnetInput{resized: true}) })()
	}

	end, err := c.run(port == telnetPort)
	c.conn.Close()
	if c.mode == shell.Raw && c.last != '\n' {
		io.WriteString(c.screen, "\r\n")
	}
	c.deafen()
	switch {
	case cmd.ctx.Err() != nil:
		return statusInterrupted
	case end == telnetClosed:
		say("Connection closed by foreign host.")
	case end == telnetQuit:
		say("Connection closed.")
	case end == telnetFailed:
		return cmd.lost(err)
	}
	if err := c.out.err; err != nil {
		if !errors.Is(err, io.ErrClosedPipe) { // as with "telnet host | head"
			cmd.errorf("write error: %s", reason(err))
		}
		return 1
	}
	return 0
}

// lost reports that there is no connection, or no longer.
func (cmd *command) lost(err error) int {
	_, text := explain(err)
	cmd.errorf("%s", text)
	return 1
}

// whileRunning writes until ctx is done. What a command still has to say after an
// interrupt would get into the next prompt.
type whileRunning struct {
	ctx context.Context
	w   io.Writer
}

func (w whileRunning) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.w.Write(p)
}

// telnetEnd is how it ended, if it was not interrupted.
type telnetEnd int

const (
	telnetClosed  telnetEnd = iota // by the other end
	telnetQuit                     // by the user, at the prompt
	telnetFailed                   // the connection was lost
	telnetStopped                  // nobody takes the output any more
)

// A halfCloser is a connection of which one end can stop sending.
type halfCloser interface{ CloseWrite() error }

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
	in     io.Reader          // if it is not the terminal
	term   shell.ModeTerminal // if it is
	out    *output
	shown  bool // out is the screen
	last   byte // of what was written there
	screen io.Writer

	typed   *mailbox[telnetInput]
	todo    []telnetInput // taken from it
	toSend  *mailbox[telnetParcel]
	owed    atomic.Int64
	silence *time.Timer // since the input ended, or nil

	mode    shell.Mode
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
			if _, ok := c.conn.(halfCloser); !ok {
				return telnetQuit, nil // there is no other way to tell the other end
			}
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
	case e.eof:
		if _, ok := c.conn.(halfCloser); ok && c.term != nil { // ^D
			c.toSend.put(telnetParcel{last: true})
			break
		}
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
			if half, ok := c.conn.(halfCloser); ok && e.last {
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
	mode := shell.Lines
	if c.stream.byCharacter() {
		mode = shell.Raw
	} else if c.stream.echoes() {
		mode = shell.Hidden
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
				c.typed.put(telnetInput{p: bytes.Clone(b[:n]), keys: mode == shell.Raw})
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
		c.release, c.mode = nil, shell.Lines
	}
}

// ask is the prompt that ^] gives. Nothing is read from the other end meanwhile.
// ahead are keys that were typed after the ^].
func (c *telnetCall) ask(ahead []byte) (quit bool, err error) {
	if c.mode == shell.Raw {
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
	in, release, err := c.term.Input(shell.Lines)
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
