package netcmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// An ftpConn is a connection to an FTP server, as RFC 959 has it. Files go over
// connections of their own, which are always made from here ("passive"), as
// nothing could come in through the router at home.
type ftpConn struct {
	ctx  context.Context
	net  *network
	conn net.Conn
	r    *bufio.Reader
	stop func() bool // ends what closes conn when ctx is done

	// trace is called with each line sent and received, or is nil.
	trace func(sent bool, line string)

	code   int      // of the last answer
	answer []string // its lines, without the code
	kind   string   // the TYPE in use, "" at first
	noEPSV bool     // the server does not know EPSV
	lost   bool     // the connection has failed, or the server has ended it
}

// An ftpError is an answer of the server that says no.
type ftpError struct {
	code int
	text string
}

func (e *ftpError) Error() string { return fmt.Sprintf("%d %s", e.code, e.text) }

// refused reports whether err is an answer of the server, after which the
// connection can still be used.
func refused(err error) bool {
	var fe *ftpError
	return errors.As(err, &fe) && fe.code != 421 // which ends the connection
}

const (
	maxReplyLine  = 64 << 10
	maxReplyLines = 1000
)

// dialFTP connects to a server and waits for its greeting.
func dialFTP(ctx context.Context, n *network, host, port string, trace func(bool, string)) (*ftpConn, error) {
	if port == "" {
		port = "21"
	}
	start := time.Now()
	conn, err := n.dial(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	f := &ftpConn{ctx: ctx, net: n, conn: conn, r: bufio.NewReader(conn), trace: trace}
	f.stop = context.AfterFunc(ctx, func() { conn.Close() })
	inTime := func() bool { return true }
	if n.connect > 0 {
		// The greeting belongs to connecting. Not a deadline of conn, which an
		// idleConn sets too.
		inTime = time.AfterFunc(n.connect-time.Since(start), func() { conn.Close() }).Stop
	}
	_, _, err = f.reply()
	if !inTime() && ctx.Err() == nil {
		err = context.DeadlineExceeded
	}
	if err != nil {
		f.close()
		return nil, err
	}
	return f, nil
}

func (f *ftpConn) close() {
	f.stop()
	f.conn.Close()
}

// quit says goodbye.
func (f *ftpConn) quit() {
	f.conn.SetDeadline(time.Now().Add(2 * time.Second))
	f.cmd("QUIT")
	f.close()
}

// cause returns why a connection failed. If that was closed because ctx is done,
// its own error does not say so.
func (f *ftpConn) cause(err error) error {
	f.lost = true
	if f.ctx.Err() != nil {
		return f.ctx.Err()
	}
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (f *ftpConn) line() (string, error) {
	var line []byte
	for {
		part, err := f.r.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			break
		}
		if err != bufio.ErrBufferFull {
			return "", f.cause(err)
		}
		if len(line) > maxReplyLine {
			return "", errors.New("the server sent a line that is too long")
		}
	}
	text := printable(strings.TrimRight(string(line), "\r\n"))
	if f.trace != nil {
		f.trace(false, text)
	}
	return text, nil
}

// reply reads an answer, which can have several lines: then there is a "-" after
// the code in the first one, and a blank in the last. An answer from 400 on is an
// ftpError.
func (f *ftpConn) reply() (code int, text string, err error) {
	first, err := f.line()
	if err != nil {
		return 0, "", err
	}
	if len(first) >= 3 {
		code, err = strconv.Atoi(first[:3])
	}
	if err != nil || code < 100 || code > 599 || len(first) > 3 && first[3] != ' ' && first[3] != '-' {
		return 0, "", fmt.Errorf("the server does not speak FTP: %.60q", first)
	}
	text, f.answer = first, []string{strings.TrimSpace(first[3:])}
	if len(first) > 3 && first[3] == '-' {
		for n := 0; ; n++ {
			if n > maxReplyLines {
				return 0, "", errors.New("the server sent an answer that is too long")
			}
			if text, err = f.line(); err != nil {
				return 0, "", err
			}
			f.answer = append(f.answer, text)
			if text == first[:3] || strings.HasPrefix(text, first[:3]+" ") {
				break
			}
		}
	}
	f.code, text = code, strings.TrimSpace(text[3:])
	if last := len(f.answer) - 1; last > 0 {
		f.answer[0] = strings.TrimPrefix(f.answer[0], "-")
		f.answer[last] = text
	}
	if code >= 400 {
		f.lost = f.lost || code == 421
		return code, text, &ftpError{code, text}
	}
	return code, text, nil
}

// send sends a command. An end of line in an argument would start another
// command, which a URL or the name of a file must not be able to do.
func (f *ftpConn) send(words ...string) error {
	line := strings.Join(words, " ")
	if strings.ContainsAny(line, "\r\n\x00") {
		return &ftpError{501, "the name has a control character"}
	}
	if f.trace != nil {
		shown := line
		if words[0] == "PASS" {
			shown = "PASS ********"
		}
		f.trace(true, shown)
	}
	_, err := io.WriteString(f.conn, line+"\r\n")
	if err != nil {
		return f.cause(err)
	}
	return nil
}

// cmd sends a command and returns the answer.
func (f *ftpConn) cmd(words ...string) (code int, text string, err error) {
	if err := f.send(words...); err != nil {
		return 0, "", err
	}
	return f.reply()
}

// login logs in. password is called if the server wants one.
func (f *ftpConn) login(user string, password func() (string, error)) error {
	code, text, err := f.cmd("USER", user)
	if err == nil && code == 331 {
		var p string
		if p, err = password(); err != nil {
			return err
		}
		code, text, err = f.cmd("PASS", p)
	}
	if err == nil && code/100 != 2 {
		err = &ftpError{530, "cannot log in: " + text} // such as 332, for an account
	}
	return err
}

// setType chooses between binary files, "I", and text, "A".
func (f *ftpConn) setType(kind string) error {
	if f.kind == kind {
		return nil
	}
	_, _, err := f.cmd("TYPE", kind)
	if err == nil {
		f.kind = kind
	}
	return err
}

// data makes the connection for a file.
func (f *ftpConn) data() (net.Conn, error) {
	host, _, err := net.SplitHostPort(f.conn.RemoteAddr().String())
	if err != nil {
		return nil, err
	}
	if !f.noEPSV {
		_, text, err := f.cmd("EPSV")
		if err != nil && !refused(err) {
			return nil, err
		}
		if port, ok := epsvPort(text); err == nil && ok {
			conn, err := f.net.dial(f.ctx, "tcp", net.JoinHostPort(host, port))
			if err == nil || f.ctx.Err() != nil {
				return conn, err
			}
		}
		f.noEPSV = true
	}
	_, text, err := f.cmd("PASV")
	if err != nil {
		return nil, err
	}
	port, ok := pasvPort(text)
	if !ok {
		return nil, fmt.Errorf("the server says no port: %s", text)
	}
	// The answer has an address too. It is often wrong, that of the server
	// behind its router, and it must not send us to some other computer.
	return f.net.dial(f.ctx, "tcp", net.JoinHostPort(host, port))
}

// epsvPort finds the port in "Entering Extended Passive Mode (|||6446|)".
func epsvPort(text string) (string, bool) {
	_, rest, ok := strings.Cut(text, "(")
	if !ok || len(rest) < 5 || rest[1] != rest[0] || rest[2] != rest[0] {
		return "", false
	}
	port, _, ok := strings.Cut(rest[3:], rest[:1])
	n, err := strconv.ParseUint(port, 10, 16)
	return port, ok && err == nil && n > 0
}

// pasvPort finds the port in "Entering Passive Mode (192,0,2,1,25,46)". Not all
// servers write the parentheses.
func pasvPort(text string) (string, bool) {
	fields := strings.FieldsFunc(text, func(r rune) bool { return r < '0' || r > '9' })
	if len(fields) < 6 {
		return "", false
	}
	fields = fields[len(fields)-6:]
	high, err1 := strconv.ParseUint(fields[4], 10, 8)
	low, err2 := strconv.ParseUint(fields[5], 10, 8)
	port := high<<8 | low
	return strconv.FormatUint(port, 10), err1 == nil && err2 == nil && port > 0
}

// transfer carries out a command that sends or gets data. move does that with the
// connection for it. An error of move comes before one of the server.
func (f *ftpConn) transfer(offset int64, move func(net.Conn) error, words ...string) error {
	conn, err := f.data()
	if err != nil {
		if f.ctx.Err() != nil {
			return f.ctx.Err()
		}
		return err
	}
	defer conn.Close()
	defer context.AfterFunc(f.ctx, func() { conn.Close() })()
	if offset > 0 {
		if _, _, err := f.cmd("REST", strconv.FormatInt(offset, 10)); err != nil {
			return err
		}
	}
	code, _, err := f.cmd(words...)
	if err != nil {
		return err
	}
	moved := move(conn)
	if err := conn.Close(); moved == nil {
		moved = err // for a file sent, the end of it
	}
	if f.ctx.Err() != nil {
		return f.ctx.Err()
	}
	if code/100 == 1 {
		_, _, err = f.reply()
	}
	if moved != nil {
		if err != nil && !refused(err) {
			return errors.Join(moved, err)
		}
		return moved
	}
	return err
}

// retrieve gets what a command such as RETR sends, from offset on. w is not
// written to if the server refuses, but otherwise at least once, with nothing if
// the file is empty.
func (f *ftpConn) retrieve(w io.Writer, offset int64, words ...string) error {
	return f.transfer(offset, func(conn net.Conn) error {
		if _, err := w.Write(nil); err != nil {
			return err
		}
		_, err := io.Copy(w, conn)
		return err
	}, words...)
}

// store sends r with a command such as STOR.
func (f *ftpConn) store(r io.Reader, words ...string) error {
	return f.transfer(0, func(conn net.Conn) error {
		_, err := io.Copy(struct{ io.Writer }{conn}, r)
		return err
	}, words...)
}

// size returns the size of a file, or -1 if the server does not tell.
func (f *ftpConn) size(name string) (int64, error) {
	_, text, err := f.cmd("SIZE", name)
	if err != nil {
		if refused(err) {
			err = nil
		}
		return -1, err
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 {
		return -1, nil
	}
	return n, nil
}

// modified returns the time of a file, or none if the server does not tell.
func (f *ftpConn) modified(name string) (time.Time, error) {
	_, text, err := f.cmd("MDTM", name)
	if err != nil {
		if refused(err) {
			err = nil
		}
		return time.Time{}, err
	}
	text, _, _ = strings.Cut(text, ".")
	t, err := time.Parse("20060102150405", text)
	if err != nil {
		return time.Time{}, nil
	}
	return t, nil
}

// An ftpPath is the path of a URL: the directories to go to one by one, and a name
// in the last one, or "" for the directory itself.
type ftpPath struct {
	dirs []string
	name string
}

// ftpURLPath reads the path of u. It starts in the directory in which the user is
// after the login: ftp://host/a is not /a. That is ftp://host//a.
func ftpURLPath(u *url.URL) (ftpPath, error) {
	rest := strings.TrimPrefix(u.EscapedPath(), "/")
	rest, _, _ = strings.Cut(rest, ";type=")
	var p ftpPath
	parts := strings.Split(rest, "/")
	for i, part := range parts {
		name, err := url.PathUnescape(part)
		if err != nil {
			return p, err
		}
		switch {
		case strings.ContainsAny(name, "\r\n\x00"):
			return p, errors.New("the URL has a control character")
		case i == len(parts)-1:
			p.name = name
		case name != "":
			p.dirs = append(p.dirs, name)
		case i == 0:
			p.dirs = append(p.dirs, "/")
		}
	}
	return p, nil
}

// chdir goes to the directories of p.
func (f *ftpConn) chdir(p ftpPath) error {
	for _, dir := range p.dirs {
		if _, _, err := f.cmd("CWD", dir); err != nil {
			return err
		}
	}
	return nil
}

// ftpLogin is who a URL means: the user in it, or the one in ~/.netrc if that is
// to be used, or anonymous.
func (c *command) ftpLogin(u *url.URL, netrc bool) (user, password string) {
	if u.User != nil {
		password, _ = u.User.Password()
		return u.User.Username(), password
	}
	if netrc {
		if user, password, ok := c.netrc(u.Hostname()); ok && user != "" {
			return user, password
		}
	}
	return "anonymous", "ftp@example.com"
}

// openFTP connects to the server of u and logs in.
func openFTP(ctx context.Context, n *network, u *url.URL, user, password string, trace func(bool, string)) (*ftpConn, error) {
	f, err := dialFTP(ctx, n, u.Hostname(), u.Port(), trace)
	if err != nil {
		return nil, err
	}
	if err := f.login(user, func() (string, error) { return password, nil }); err != nil {
		f.close()
		return nil, &loginError{err}
	}
	return f, nil
}

// A loginError is one in logging in.
type loginError struct{ err error }

func (e *loginError) Error() string { return "Login failed: " + e.err.Error() }
func (e *loginError) Unwrap() error { return e.err }

// localName returns the name for a file here of the name the server has for it,
// which must not choose the directory.
func localName(remote string) (string, error) {
	name := path.Base(strings.TrimRight(remote, "/"))
	if remote == "" || name == "." || name == ".." || name == "/" || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("%q is not the name of a file", remote)
	}
	return name, nil
}
