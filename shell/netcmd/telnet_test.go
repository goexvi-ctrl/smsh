package netcmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

func TestTelnetStream(t *testing.T) {
	x := func(s string) []byte { return []byte(s) }
	s := &telnetStream{terminal: "xterm-256color", cols: 255, rows: 24}
	steps := []struct{ in, data, reply string }{
		{"plain\r\n\x00", "plain\r\n\x00", ""},
		{"a\r\x00b", "a\rb", ""},
		{"\xff\xfd\x18", "", "\xff\xfb\x18"}, // DO TTYPE
		{"\xff\xfd\x18", "", ""},             // and again
		{"\xff\xfa\x18\x01\xff\xf0", "", "\xff\xfa\x18\x00XTERM-256COLOR\xff\xf0"},
		{"\xff\xfd\x1fx", "x", "\xff\xfb\x1f\xff\xfa\x1f\x00\xff\xff\x00\x18\xff\xf0"}, // DO NAWS, 255 doubled
		{"\xff\xfb\x01\xff\xfb\x03", "", "\xff\xfd\x01\xff\xfd\x03"},                   // WILL ECHO, SGA
		{"\xff\xfc\x01", "", "\xff\xfe\x01"},                                           // WONT ECHO
		{"\xff\xfc\x01", "", ""},
		{"\xff\xfd\x27\xff\xfb\x56", "", "\xff\xfc\x27\xff\xfe\x56"}, // DO NEW-ENVIRON, WILL MCCP2
		{"\xff\xfd\x01", "", "\xff\xfc\x01"},                         // DO ECHO
		{"\xff\xfe\x27\xff\xfc\x56", "", ""},
		{"\xff\xff\xff\xf1\xff\xf9.", "\xff.", ""}, // a 255, NOP, GA
		{"\xff\xfa\x2a" + strings.Repeat("z", 999) + "\xff\xff\xff\xf0.", ".", ""},
		{"\xff\xfb\x00\r\x00", "\r\x00", "\xff\xfd\x00"}, // WILL BINARY
	}
	for _, step := range steps {
		data, reply := s.receive(x(step.in))
		if string(data) != step.data || string(reply) != step.reply {
			t.Errorf("%q: %q, answer %q", step.in, data, reply)
		}
	}
	if !s.byCharacter() || s.echoes() {
		t.Error("the options are not in force")
	}
	if got := s.resize(80, 25); string(got) != "\xff\xfa\x1f\x00\x50\x00\x19\xff\xf0" {
		t.Errorf("resize: %q", got)
	}
	if got := s.resize(80, 25); got != nil {
		t.Errorf("the same size: %q", got)
	}

	// The same a byte at a time.
	a, b := &telnetStream{terminal: "vt100"}, &telnetStream{terminal: "vt100"}
	var in, data, reply []byte
	for _, step := range steps {
		in = append(in, step.in...)
	}
	for _, c := range in {
		d, r := a.receive([]byte{c})
		data, reply = append(data, d...), append(reply, r...)
	}
	if d, r := b.receive(in); !bytes.Equal(d, data) || !bytes.Equal(r, reply) {
		t.Errorf("%q, %q\n%q, %q", data, reply, d, r)
	}

	// Lines that end with CR LF already, also if the two come apart.
	s = &telnetStream{}
	got := append(s.lines(x("a\r\n\nb\r")), s.lines(x("\n\n"))...)
	if string(got) != "a\r\n\r\nb\r\n\r\n" {
		t.Errorf("%q", got)
	}

	// What is sent: as it is until it is telnet.
	s = &telnetStream{}
	if got := s.lines(x("a\xff\n")); string(got) != "a\xff\r\n" {
		t.Errorf("%q", got)
	}
	s.receive(x("\xff\xf1"))
	if s.spoken {
		t.Error("a NOP asks for nothing")
	}
	s.receive(x("\xff\xfd\x18"))
	if got := s.lines(x("a\xff\n")); string(got) != "a\xff\xff\r\n" {
		t.Errorf("%q", got)
	}
	if got := s.keys(x("a\r")); string(got) != "a\r\x00" {
		t.Errorf("%q", got)
	}

	// An answer to what begin asked for is not answered.
	s = &telnetStream{terminal: "vt100", cols: 80, rows: 24}
	if got := s.begin(); string(got) != "\xff\xfd\x03\xff\xfb\x18\xff\xfb\x1f" {
		t.Errorf("%q", got)
	}
	_, got = s.receive(x("\xff\xfb\x03\xff\xfe\x18\xff\xfd\x1f"))
	if string(got) != "\xff\xfa\x1f\x00\x50\x00\x18\xff\xf0" || !s.them[optSGA] || s.us[optTTYPE] {
		t.Errorf("%q", got)
	}
}

func TestTelnetAddress(t *testing.T) {
	for args, want := range map[string]string{
		"h": "h 23", "h 2323": "h 2323", "[::1] 80": "::1 80", "::1": "::1 23", "h http": "h 80",
		"": "usage: telnet host [port]", "h 1 2": "usage: telnet host [port]",
		"h 0": "0 is not a port", "h 70000": "70000 is not a port", "h nosuch": "nosuch is not a port",
	} {
		host, port, err := telnetAddress(strings.Fields(args))
		got := host + " " + port
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%q: %s, want %s", args, got, want)
		}
	}
}

// A peer is the other end of a telnet.
type peer struct {
	t    *testing.T
	conn net.Conn
}

// listen returns a port, and the connections made to it.
func listen(t *testing.T) (port string, next func() *peer) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	_, port, _ = net.SplitHostPort(l.Addr().String())
	return port, func() *peer {
		l.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(5 * time.Second))
		return &peer{t, c}
	}
}

func (p *peer) says(s string) { io.WriteString(p.conn, s) }

func (p *peer) gets(want string) {
	p.t.Helper()
	b := make([]byte, len(want))
	if n, err := io.ReadFull(p.conn, b); err != nil || string(b) != want {
		p.t.Fatalf("got %q (%v), want %q", b[:n], err, want)
	}
}

func (p *peer) ends() {
	p.t.Helper()
	if b, err := io.ReadAll(p.conn); err != nil || len(b) > 0 {
		p.t.Fatalf("got %q (%v), want the end", b, err)
	}
}

// A modeTerm is a ModeTerminal, and the streams of its shell.
type modeTerm struct {
	t       *testing.T
	sh      *shell.Shell
	mu      sync.Mutex
	changed *sync.Cond
	screen  strings.Builder
	in      []byte
	mode    shell.Mode
	stops   int
	cols    int
	resized func()
	status  chan int
}

func newModeTerm(t *testing.T) *modeTerm {
	m := &modeTerm{t: t, sh: shell.New(), cols: 80, status: make(chan int, 1)}
	m.changed = sync.NewCond(&m.mu)
	m.sh.SetTerminal(m)
	m.sh.SetVar("TERM", "xterm")
	return m
}

func (m *modeTerm) Is(stream any) bool               { return stream == any(m) }
func (m *modeTerm) Size() (int, int)                 { m.mu.Lock(); defer m.mu.Unlock(); return 24, m.cols }
func (m *modeTerm) Keys() (io.Reader, func(), error) { return nil, nil, errors.New("not for telnet") }
func (m *modeTerm) Read([]byte) (int, error)         { m.t.Error("read without Input"); return 0, io.EOF }

func (m *modeTerm) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode != shell.Raw {
		p = bytes.ReplaceAll(p, []byte("\n"), []byte("\r\n"))
	}
	return m.screen.Write(p)
}

type modeInput struct {
	m     *modeTerm
	mode  shell.Mode
	stops int
	gone  bool
}

func (m *modeTerm) Input(mode shell.Mode) (io.Reader, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = mode
	in := &modeInput{m: m, mode: mode, stops: m.stops}
	return in, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		in.gone, m.mode = true, shell.Lines
		m.changed.Broadcast()
	}, nil
}

func (in *modeInput) Read(p []byte) (int, error) {
	in.m.mu.Lock()
	defer in.m.mu.Unlock()
	for {
		n := len(in.m.in)
		if in.mode != shell.Raw {
			n = bytes.IndexAny(in.m.in, "\n\x1d\x04") + 1
		}
		switch {
		case in.gone:
			return 0, errors.New("released")
		case in.m.stops != in.stops:
			return 0, shell.ErrInterrupted
		case n > 0:
			n = copy(p, in.m.in[:n])
			in.m.in = in.m.in[n:]
			if in.mode != shell.Raw && p[n-1] == 4 {
				return 0, io.EOF
			}
			return n, nil
		}
		in.m.changed.Wait()
	}
}

func (m *modeTerm) Resized(f func()) func() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resized = f
	return func() { m.mu.Lock(); defer m.mu.Unlock(); m.resized = nil }
}

// types types keys, in the mode that there is now.
func (m *modeTerm) types(keys string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode != shell.Raw {
		keys = strings.ReplaceAll(keys, "\r", "\n")
	}
	if m.mode == shell.Lines {
		m.screen.WriteString(strings.NewReplacer("\n", "\r\n", "\x1d", "^]").Replace(keys))
	}
	m.in = append(m.in, keys...)
	m.changed.Broadcast()
}

func (m *modeTerm) until(what string, ok func() bool) {
	m.t.Helper()
	for range 3000 {
		m.mu.Lock()
		done := ok()
		m.mu.Unlock()
		if done {
			return
		}
		time.Sleep(time.Millisecond)
	}
	m.t.Fatalf("no %s; the screen: %q", what, m.screen.String())
}

// shows waits for the screen to end with text.
func (m *modeTerm) shows(text string) {
	m.t.Helper()
	m.until(text, func() bool {
		return strings.HasSuffix(strings.ReplaceAll(m.screen.String(), "\r\n", "\n"), text)
	})
}

func (m *modeTerm) isIn(mode shell.Mode) {
	m.t.Helper()
	m.until("mode", func() bool { return m.mode == mode })
}

func (m *modeTerm) run(src string) {
	go func() { m.status <- m.sh.Run(src, shell.NewIO(m, m, m)) }()
}

func (m *modeTerm) ends(status int) {
	m.t.Helper()
	select {
	case got := <-m.status:
		if got != status {
			m.t.Errorf("status %d, want %d", got, status)
		}
	case <-time.After(3 * time.Second):
		m.t.Fatalf("it does not end; the screen: %q", m.screen.String())
	}
	if m.mode != shell.Lines || m.resized != nil {
		m.t.Error("it still has the terminal")
	}
}

// Anything that takes lines: no options, and CR LF.
func TestTelnetPlain(t *testing.T) {
	m := newModeTerm(t)
	port, next := listen(t)
	m.run("telnet 127.0.0.1 " + port)
	p := next()
	p.says("220 hello\r\n")
	m.shows("Trying 127.0.0.1...\nConnected to 127.0.0.1.\nEscape character is '^]'.\n220 hello\r\n")
	m.types("HELO\r")
	p.gets("HELO\r\n")
	m.types("half\x1d")
	m.shows("half^]\ntelnet> ")
	m.types("what\r")
	m.shows("back to the connection\ntelnet> ")
	m.types("\r")
	m.types("DATA\r")
	p.gets("DATA\r\n")
	m.types("\x1d")
	m.shows("telnet> ")
	m.types("q\r")
	m.shows("q\nConnection closed.\n")
	m.ends(0)
	p.ends()

	// ^D ends what is sent, and the rest still comes.
	m.run("telnet 127.0.0.1 " + port)
	p = next()
	m.types("x\r\x04")
	p.gets("x\r\n")
	p.ends()
	p.says("bye\n")
	p.conn.Close()
	m.shows("bye\nConnection closed by foreign host.\n")
	m.ends(0)

	m.run("telnet 127.0.0.1 " + port)
	p = next()
	m.types("y\r")
	p.gets("y\r\n")
	m.sh.Interrupt()
	m.ends(130)
	p.ends()
}

// A telnet server on a port of its own, which asks first.
func TestTelnetServer(t *testing.T) {
	m := newModeTerm(t)
	port, next := listen(t)
	m.run("telnet 127.0.0.1 " + port)
	p := next()
	p.says("\xff\xfd\x18\xff\xfd\x1f\xff\xfb\x01\xff\xfb\x03login: ")
	p.gets("\xff\xfb\x18\xff\xfb\x1f\xff\xfa\x1f\x00\x50\x00\x18\xff\xf0\xff\xfd\x01\xff\xfd\x03")
	p.says("\xff\xfa\x18\x01\xff\xf0")
	p.gets("\xff\xfa\x18\x00XTERM\xff\xf0")
	m.isIn(shell.Raw)
	m.types("j\x03\x1b[A\r")
	p.gets("j\x03\x1b[A\r\x00")
	p.says("jo\r\n  raw")
	m.shows("login: jo\n  raw")
	m.mu.Lock()
	m.cols = 100
	resized := m.resized
	m.mu.Unlock()
	resized()
	p.gets("\xff\xfa\x1f\x00\x64\x00\x18\xff\xf0")

	// What comes after ^] is for the prompt, and after that for the server, once.
	m.types("k\x1dsend brk\rz")
	p.gets("k\xff\xf3z")
	m.shows("raw\ntelnet> send brk\n")
	m.isIn(shell.Raw)
	m.types("\x1dqu")
	m.shows("telnet> qu")
	m.types("it\r")
	m.shows("telnet> quit\nConnection closed.\n")
	m.ends(0)
	p.ends()

	// The echo is left to this end.
	m.run("telnet 127.0.0.1 " + port)
	p = next()
	p.says("\xff\xfb\x03")
	p.gets("\xff\xfd\x03")
	m.isIn(shell.Raw)
	m.types("ab\x7f\x01\r")
	p.gets("ab\x7f\x01\r\x00")
	m.shows("ab\b \b^A\n")
	p.conn.(*net.TCPConn).SetLinger(0)
	p.conn.Close()
	m.shows("\ntelnet: The connection was lost: connection reset by peer\n")
	m.ends(1)
}

// A server that only has the password hidden, as games do.
func TestTelnetPassword(t *testing.T) {
	m := newModeTerm(t)
	port, next := listen(t)
	m.run("telnet 127.0.0.1 " + port)
	p := next()
	p.says("Password: \xff\xfb\x01")
	p.gets("\xff\xfd\x01")
	m.isIn(shell.Hidden)
	m.types("sesame\r")
	p.gets("sesame\r\n")
	p.says("\xff\xfc\x01\r\nWelcome\r\n")
	p.gets("\xff\xfe\x01")
	m.isIn(shell.Lines)
	m.types("look\r")
	p.gets("look\r\n")
	m.shows("Password: \r\nWelcome\r\nlook\n")
	p.conn.Close()
	m.ends(0)
}

func TestTelnetPipe(t *testing.T) {
	port, next := listen(t)
	run := func(src string) (out, errs string) {
		t.Helper()
		var o, e strings.Builder
		shell.New().Run(strings.ReplaceAll(src, "HOST", "127.0.0.1 "+port), shell.NewIO(nil, &o, &e))
		return o.String(), e.String()
	}
	done := make(chan bool)
	go func() {
		defer close(done)
		p := next()
		p.gets("GET /\r\n\r\n")
		p.ends() // the input has ended, and the answer still comes
		p.says("page\n")
		p.conn.Close()
	}()
	out, errs := run(`printf 'GET /\n\n' | telnet HOST | tr a-z A-Z; echo done`)
	if <-done; out != "PAGE\ndone\n" || errs != "" {
		t.Errorf("%q %q", out, errs)
	}

	// Nobody takes the output any more.
	go func() {
		p := next()
		for {
			if _, err := io.WriteString(p.conn, strings.Repeat("yes\n", 1000)); err != nil {
				return
			}
		}
	}()
	if out, errs := run("telnet HOST | head -n 1"); out != "yes\n" || errs != "" {
		t.Errorf("%q %q", out, errs)
	}

	// Much in both directions at once, and nothing lost.
	go func() {
		p := next()
		p.conn.SetDeadline(time.Time{})
		io.Copy(p.conn, p.conn) // an echo server
		p.conn.Close()
	}()
	if out, errs := run("seq 1 200000 | telnet HOST | tr -d '\\r' | sha256sum; seq 1 200000 | sha256sum"); errs != "" ||
		len(strings.Fields(out)) != 4 || strings.Fields(out)[0] != strings.Fields(out)[2] {
		t.Errorf("%q %q", out, errs)
	}
}

func TestTelnetProblems(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	_, closed, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	for src, want := range map[string]string{
		"telnet 127.0.0.1 " + closed: "telnet: Failed to connect to 127.0.0.1:" + closed + ": connection refused\n1",
		"telnet nosuch.invalid":      "telnet: Could not resolve host: nosuch.invalid\n1",
		"telnet":                     "telnet: usage: telnet host [port]\n2",
	} {
		var errs strings.Builder
		shell.New().Run(src+"; echo $? >&2", shell.NewIO(nil, nil, &errs))
		if got := strings.TrimSpace(errs.String()); got != want {
			t.Errorf("%s: %q", src, got)
		}
	}
}

// The host makes the connection, and is told of its end by Close.
func TestTelnetDial(t *testing.T) {
	type key struct{}
	here, there := net.Pipe()
	RegisterTelnet(func(ctx context.Context, address string) (net.Conn, error) {
		if address != "router:23" || ctx.Value(key{}) != "window" {
			t.Errorf("%s, %v", address, ctx)
		}
		return here, nil
	})
	defer RegisterTelnet(nil)
	sh := shell.New()
	sh.SetContext(context.WithValue(context.Background(), key{}, "window"))
	go func() {
		io.WriteString(there, "hello\n")
		there.Close()
	}()
	var out strings.Builder
	if status := sh.Run("telnet router", shell.NewIO(nil, &out, &out)); status != 0 || out.String() != "hello\n" {
		t.Errorf("%d %q", status, out.String())
	}
	if _, err := here.Write(nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("not closed: %v", err)
	}
}

// A connection that hides CloseWrite cannot tell the other end that the input is over.
// Then the command ends, and does not wait for what will never happen.
func TestTelnetNoCloseWrite(t *testing.T) {
	port, next := listen(t)
	RegisterTelnet(func(context.Context, string) (net.Conn, error) {
		conn, err := net.Dial("tcp", "127.0.0.1:"+port)
		return struct{ net.Conn }{conn}, err
	})
	defer RegisterTelnet(nil)
	go func() {
		p := next()
		p.gets("hi\r\n")
		p.says("hello\n")
		p.ends()
	}()
	sh, _ := newShell(t)
	done := make(chan string, 1)
	go func() { done <- printed(sh, "echo hi | telnet x; echo $?") }()
	select {
	case got := <-done:
		if got != "hello\n0\n" {
			t.Errorf("prints %q", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("it does not end")
	}
}
