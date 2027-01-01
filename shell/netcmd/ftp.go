package netcmd

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

type ftpOptions struct {
	Anonymous bool   `getopt:"-a log in as anonymous"`
	NoPrompt  bool   `getopt:"-i mget, mput and mdelete do not ask about each file"`
	NoLogin   bool   `getopt:"-n do not log in by itself"`
	Passive   bool   `getopt:"-p passive mode (always so)"`
	Quiet     bool   `getopt:"-V do not print what the server says"`
	Verbose   bool   `getopt:"-v print what the server says, as on a terminal"`
	Output    string `getopt:"-o=FILE with a URL, write to FILE, or with - to standard output"`
	Port      string `getopt:"-P=PORT the port of the server (21)"`
}

// An ftpSession is one run of the command.
type ftpSession struct {
	*command
	ftpOptions
	conn    *ftpConn // or nil
	typing  bool     // the commands come from the keyboard
	ask     bool
	verbose bool
	kind    string // of the files: "I" or "A"
	dir     string // for the files here, after an lcd, or ""
	left    bool   // the user has had enough
}

func runFTP(c *command, args []string) int {
	s := &ftpSession{command: c, kind: "I"}
	rest, ok := c.parse(&s.ftpOptions, "[[user@]host [port] | ftp://host/file]", args)
	if !ok {
		return statusUsage
	}
	if len(rest) > 2 {
		c.errorf("usage: ftp [-ainpvV] [-P port] [[user@]host [port]]")
		return statusUsage
	}
	if len(rest) > 0 && hasScheme.MatchString(rest[0]) {
		return s.fetch(rest)
	}
	if s.Output != "" {
		c.errorf("-o needs a URL")
		return statusUsage
	}
	s.typing = c.onTerminal(c.in)
	s.ask = s.typing && !s.NoPrompt
	s.verbose = (s.typing || s.Verbose) && !s.Quiet
	defer s.hangUp()

	status := 0
	if len(rest) > 0 {
		if err := s.open(rest); err != nil {
			c.errorf("%v", ftpReason(err))
			if !s.typing {
				// The commands are for another server than none.
				return 1
			}
		}
	}
	for !s.left && c.ctx.Err() == nil {
		if s.typing {
			io.WriteString(c.err, "ftp> ")
		}
		line, err := c.readLine()
		if err != nil {
			if err != io.EOF && !errors.Is(err, shell.ErrInterrupted) {
				c.errorf("%v", err)
				status = 1
			}
			if s.typing {
				io.WriteString(c.err, "\n")
			}
			break
		}
		if err := s.run(line); err != nil {
			c.errorf("%v", ftpReason(err))
			status = 1
		}
	}
	if s.typing {
		return 0 // the user has seen what failed
	}
	return status
}

// ftpReason makes an error of the network readable.
func ftpReason(err error) error {
	var le *loginError
	if refused(err) || errors.As(err, &le) {
		return err
	}
	if _, text := explain(err); text != "" {
		return errors.New(text)
	}
	return err
}

// fetch is "ftp URL", which gets one file as curl -O does.
func (s *ftpSession) fetch(args []string) int {
	u, err := parseURL(args[0])
	if err == nil && (u.Scheme != "ftp" || len(args) > 1) {
		err = errors.New("one ftp:// URL is all that ftp takes; for others there is curl")
	}
	var where ftpPath
	if err == nil {
		where, err = ftpURLPath(u)
	}
	if err == nil && where.name == "" {
		err = errors.New("the URL has no file at its end")
	}
	if err != nil {
		s.errorf("%v", err)
		return statusUsage
	}
	name := s.Output
	if name == "" {
		if name, err = localName(where.name); err != nil {
			s.errorf("%v", err)
			return 1
		}
	}
	s.verbose = s.Verbose
	err = func() error {
		user, password := s.ftpLogin(u, !s.Anonymous)
		if s.Port != "" && u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), s.Port)
		}
		if s.conn, err = openFTP(s.ctx, s.network(), u, user, password, s.trace); err != nil {
			return err
		}
		defer s.hangUp()
		if err := s.conn.chdir(where); err != nil {
			return err
		}
		return s.get(where.name, name, false)
	}()
	if err != nil {
		s.errorf("%s: %v", where.name, ftpReason(err))
		return 1
	}
	return 0
}

func (s *ftpSession) network() *network {
	return &network{connect: time.Minute}
}

// trace prints the answers of the server, if the user wants to see them.
func (s *ftpSession) trace(sent bool, line string) {
	if s.verbose && !sent {
		fmt.Fprintln(s.err, line)
	}
}

// say prints something for a user who wants to see it.
func (s *ftpSession) say(format string, args ...any) {
	if s.verbose {
		fmt.Fprint(s.err, printable(fmt.Sprintf(format, args...)))
	}
}

// hangUp ends the connection.
func (s *ftpSession) hangUp() {
	if s.conn != nil {
		if s.ctx.Err() != nil {
			s.conn.close()
		} else {
			s.conn.quit()
		}
		s.conn = nil
	}
}

// open is the command: host [port]. Unless -n is given it logs in too.
func (s *ftpSession) open(args []string) error {
	if s.conn != nil {
		return errors.New("already connected; close comes first")
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: open host [port]")
	}
	host, user, port := args[0], "", s.Port
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		user, host = host[:at], host[at+1:]
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		host, port = h, p
	}
	if len(args) == 2 {
		port = args[1]
	}
	conn, err := dialFTP(s.ctx, s.network(), host, port, s.trace)
	if err != nil {
		return err
	}
	s.conn = conn
	if s.NoLogin {
		return nil
	}
	password, known := "", false
	if s.Anonymous {
		user, password, known = "anonymous", "ftp@example.com", true
	} else if u, p, ok := s.netrc(host); ok && u != "" && (user == "" || user == u) {
		user, password, known = u, p, true
	}
	if user == "" {
		me, _ := s.sh.Var("USER")
		if s.typing {
			fmt.Fprintf(s.err, "Name (%s:%s): ", printable(host), me)
		}
		if user, err = s.readLine(); err != nil {
			s.hangUp()
			return fmt.Errorf("no user to log in with: %w", err)
		}
		if user == "" {
			user = me
		}
	}
	if err := s.login(user, password, known); err != nil {
		// As with other clients the connection stays, for another "user".
		if !refused(err) || !s.typing {
			s.hangUp()
		}
		return err
	}
	return nil
}

func (s *ftpSession) login(user, password string, known bool) error {
	err := s.conn.login(user, func() (string, error) {
		if known {
			return password, nil
		}
		if s.typing {
			return s.askPassword("Password: ")
		}
		return s.readLine() // the next line of the script
	})
	if err != nil {
		return &loginError{err}
	}
	return nil
}

// An ftpCommand is one that the user can type.
type ftpCommand struct {
	usage   string
	help    string
	min     int // arguments
	max     int // or -1
	offline bool
	run     func(s *ftpSession, args []string) error
}

// ftpAliases are other names of commands.
var ftpAliases = map[string]string{
	"?": "help", "bi": "binary", "bye": "quit", "disconnect": "close", "dir": "ls", "exit": "quit",
	"image": "binary", "recv": "get", "send": "put",
}

var ftpCommands map[string]*ftpCommand

func init() {
	// simple is a command that the server carries out alone.
	simple := func(words ...string) func(*ftpSession, []string) error {
		return func(s *ftpSession, args []string) error {
			_, _, err := s.conn.cmd(append(slices.Clone(words), args...)...)
			return err
		}
	}
	// told is one whose answer the user wants to see.
	told := func(words ...string) func(*ftpSession, []string) error {
		return func(s *ftpSession, args []string) error {
			_, text, err := s.conn.cmd(append(slices.Clone(words), args...)...)
			if err == nil && !s.verbose {
				fmt.Fprintln(s.out, text)
			}
			return err
		}
	}
	kind := func(k string) func(*ftpSession, []string) error {
		return func(s *ftpSession, _ []string) error { s.kind = k; return nil }
	}
	ftpCommands = map[string]*ftpCommand{
		"append": {"file [name]", "add a file to one there", 1, 2, false,
			func(s *ftpSession, args []string) error { return s.put("APPE", args) }},
		"ascii":  {"", "transfer text, with the ends of lines of each system", 0, 0, true, kind("A")},
		"binary": {"", "transfer files as they are (at first)", 0, 0, true, kind("I")},
		"cd":     {"directory", "change the directory there", 1, 1, false, simple("CWD")},
		"cdup":   {"", "go to the directory above it", 0, 0, false, simple("CDUP")},
		"close": {"", "end the connection", 0, 0, false,
			func(s *ftpSession, _ []string) error { s.hangUp(); return nil }},
		"delete": {"name", "delete a file there", 1, 1, false, simple("DELE")},
		"get": {"name [file]", "get a file; - as the file is the screen", 1, 2, false,
			func(s *ftpSession, args []string) error { return s.getAs(args, false) }},
		"help": {"[command]", "list the commands", 0, 1, true, (*ftpSession).help},
		"lcd":  {"[directory]", "change the directory here, for ftp only", 0, 1, true, (*ftpSession).lcd},
		"lpwd": {"", "print the directory here", 0, 0, true,
			func(s *ftpSession, _ []string) error { fmt.Fprintln(s.out, s.here(".")); return nil }},
		"ls": {"[name [file]]", "list a directory there", 0, 2, false,
			func(s *ftpSession, args []string) error { return s.list("LIST", args) }},
		"mdelete": {"name ...", "delete files there", 1, -1, false, (*ftpSession).mdelete},
		"mget":    {"name ...", "get files; the names can be patterns", 1, -1, false, (*ftpSession).mget},
		"mkdir":   {"directory", "create a directory there", 1, 1, false, simple("MKD")},
		"modtime": {"name", "print the time of a file there, in UTC", 1, 1, false, told("MDTM")},
		"mput":    {"file ...", "send files; the names can be patterns", 1, -1, false, (*ftpSession).mput},
		"nlist": {"[name [file]]", "list only the names", 0, 2, false,
			func(s *ftpSession, args []string) error { return s.list("NLST", args) }},
		"open": {"[user@]host [port]", "connect to a server", 1, 2, true, (*ftpSession).open},
		"passive": {"", "say that connections for files are made from here, as always", 0, 0, true,
			func(s *ftpSession, _ []string) error { s.say("Passive mode is always on.\n"); return nil }},
		"prompt": {"", "ask, or not, about each file of mget, mput and mdelete", 0, 0, true,
			func(s *ftpSession, _ []string) error {
				s.ask = !s.ask && s.typing
				s.say("Asking is %s.\n", onOff(s.ask))
				return nil
			}},
		"put": {"file [name]", "send a file", 1, 2, false,
			func(s *ftpSession, args []string) error { return s.put("STOR", args) }},
		"pwd":  {"", "print the directory there", 0, 0, false, told("PWD")},
		"quit": {"", "end ftp", 0, 0, true, func(s *ftpSession, _ []string) error { s.left = true; return nil }},
		"quote": {"command ...", "send a command of the protocol", 1, -1, false, func(s *ftpSession, args []string) error {
			s.conn.kind = "" // it may have been a TYPE
			_, _, err := s.conn.cmd(args...)
			if err == nil && !s.verbose {
				// All of it, as what it is for is often an answer of several lines.
				fmt.Fprintln(s.out, strings.Join(s.conn.answer, "\n"))
			}
			return err
		}},
		"reget": {"name [file]", "get the rest of a file", 1, 2, false,
			func(s *ftpSession, args []string) error { return s.getAs(args, true) }},
		"rename": {"name name", "rename a file there", 2, 2, false, func(s *ftpSession, args []string) error {
			code, text, err := s.conn.cmd("RNFR", args[0])
			if err == nil && code != 350 {
				err = &ftpError{code, text}
			}
			if err == nil {
				_, _, err = s.conn.cmd("RNTO", args[1])
			}
			return err
		}},
		"rmdir": {"directory", "delete a directory there", 1, 1, false, simple("RMD")},
		"size": {"name", "print the size of a file there", 1, 1, false, func(s *ftpSession, args []string) error {
			if err := s.conn.setType("I"); err != nil { // of text, many do not tell it
				return err
			}
			return told("SIZE")(s, args)
		}},
		"status": {"", "print the settings", 0, 0, true, (*ftpSession).status},
		"user": {"name [password]", "log in", 1, 2, false, func(s *ftpSession, args []string) error {
			if len(args) == 2 {
				return s.login(args[0], args[1], true)
			}
			return s.login(args[0], "", false)
		}},
		"verbose": {"", "print, or not, what the server says", 0, 0, true, func(s *ftpSession, _ []string) error {
			s.verbose = !s.verbose
			return nil
		}},
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// findFTP finds a command by one of its names or the start of it, if no other has
// that.
func findFTP(typed string) (string, *ftpCommand, error) {
	name := strings.ToLower(typed)
	real := func(name string) string { return cmp.Or(ftpAliases[name], name) }
	name = real(name)
	if cmd := ftpCommands[name]; cmd != nil {
		return name, cmd, nil
	}
	var found []string
	several := false
	names := slices.AppendSeq(slices.Collect(maps.Keys(ftpCommands)), maps.Keys(ftpAliases))
	slices.Sort(names)
	for _, full := range names {
		if strings.HasPrefix(full, name) {
			found = append(found, full)
			several = several || real(full) != real(found[0])
		}
	}
	if len(found) == 0 {
		return "", nil, fmt.Errorf("%s: no such command; help lists them", typed)
	}
	if !several {
		name = real(found[0])
		return name, ftpCommands[name], nil
	}
	return "", nil, fmt.Errorf("%s: this can be %s", typed, strings.Join(found, ", "))
}

// run carries out a line of the user.
func (s *ftpSession) run(line string) error {
	words, err := ftpWords(line)
	if err != nil || len(words) == 0 || strings.HasPrefix(words[0], "#") {
		return err
	}
	name, cmd, err := findFTP(words[0])
	if err != nil {
		return err
	}
	args := words[1:]
	if len(args) < cmd.min || cmd.max >= 0 && len(args) > cmd.max {
		return fmt.Errorf("usage: %s", strings.TrimSpace(name+" "+cmd.usage))
	}
	if s.conn == nil && !cmd.offline {
		return fmt.Errorf("%s: not connected; open comes first", name)
	}
	err = cmd.run(s, args)
	if err != nil && s.conn != nil && s.conn.lost {
		s.conn.close()
		s.conn = nil
		return fmt.Errorf("%w (the connection is closed)", err)
	}
	return err
}

// ftpWords splits a line at blanks that are not in "" or after a backslash.
func ftpWords(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	started, quoted := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"':
			quoted, started = !quoted, true
		case c == '\\' && i+1 < len(line):
			i++
			word.WriteByte(line[i])
			started = true
		case (c == ' ' || c == '\t') && !quoted:
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if quoted {
		return nil, errors.New(`a " has no end`)
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

func (s *ftpSession) help(args []string) error {
	if len(args) == 1 {
		name, cmd, err := findFTP(args[0])
		if err == nil {
			fmt.Fprintf(s.out, "%s: %s\n", strings.TrimSpace(name+" "+cmd.usage), cmd.help)
		}
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(ftpCommands)) {
		cmd := ftpCommands[name]
		fmt.Fprintf(s.out, "%-26s %s\n", strings.TrimSpace(name+" "+cmd.usage), cmd.help)
	}
	return nil
}

func (s *ftpSession) status(_ []string) error {
	to, kind := "Not connected", "binary"
	if s.conn != nil {
		to = "Connected to " + s.conn.conn.RemoteAddr().String()
	}
	if s.kind == "A" {
		kind = "ascii"
	}
	fmt.Fprintf(s.out, "%s. Files: %s. Asking: %s. Verbose: %s.\n", to, kind, onOff(s.ask), onOff(s.verbose))
	return nil
}

// here returns the absolute name, or that of the shell, for a file here.
func (s *ftpSession) here(name string) string {
	if !filepath.IsAbs(name) && s.dir != "" {
		return filepath.Join(s.dir, name)
	}
	if name == "." {
		return s.sh.Dir()
	}
	return s.sh.Path(name)
}

func (s *ftpSession) lcd(args []string) error {
	dir, _ := s.sh.Var("HOME")
	if len(args) == 1 {
		dir = args[0]
	}
	dir, err := filepath.Abs(s.here(dir))
	if err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("%s: %s", dir, reason(err))
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s: not a directory", dir)
	}
	s.dir = dir
	s.say("The directory here is %s\n", dir)
	return nil
}

func (s *ftpSession) getAs(args []string, rest bool) error {
	name, err := "", error(nil)
	if len(args) == 2 {
		name = args[1]
	} else if name, err = localName(args[0]); err != nil {
		return err
	}
	return s.get(args[0], name, rest)
}

// get gets a file, or the rest of it.
func (s *ftpSession) get(remote, name string, rest bool) error {
	o := &output{c: s.command, name: name, path: s.here(name), flags: os.O_TRUNC}
	var offset int64
	if rest {
		if s.kind == "A" {
			return errors.New("reget is for binary files")
		}
		fi, err := os.Stat(o.path)
		if err != nil {
			return fmt.Errorf("%s: %s", name, reason(err))
		}
		offset, o.flags = fi.Size(), os.O_APPEND
	}
	size := int64(-1)
	if s.kind == "I" {
		err := s.conn.setType("I")
		if err == nil {
			size, err = s.conn.size(remote)
		}
		if err != nil {
			return err
		}
	}
	if offset > 0 && offset == size {
		s.say("%s is complete.\n", name)
		return nil
	}
	if offset > size && size >= 0 {
		return fmt.Errorf("%s is longer than the file there", name)
	}
	m := (*meter)(nil)
	if s.verbose && !o.stdout() {
		m = s.newMeter(offset, size)
	}
	err := s.receive(o, m, offset, "RETR", remote)
	if err == nil && size >= 0 && offset+o.size < size {
		err = fmt.Errorf("%s: only %d of %d bytes have come", remote, offset+o.size, size)
	}
	return err
}

// receive writes to o what the server sends for a command.
func (s *ftpSession) receive(o *output, m *meter, offset int64, words ...string) error {
	kind := s.kind
	if words[0] != "RETR" {
		kind = "A"
	}
	if err := s.conn.setType(kind); err != nil {
		return err
	}
	var to io.Writer = o
	if m != nil {
		to = io.MultiWriter(o, m)
		defer m.finish()
	}
	var text *fromCRLF
	if kind == "A" {
		text = &fromCRLF{w: to}
		to = text
	}
	start := time.Now()
	err := s.conn.retrieve(to, offset, words...)
	if text != nil && err == nil {
		err = text.flush()
	}
	if cerr := o.close(time.Time{}); cerr != nil {
		return fmt.Errorf("%s: %s", o.name, reason(cerr))
	}
	if err == nil && m == nil && words[0] == "RETR" {
		s.say("%d bytes in %.2f seconds\n", o.size, time.Since(start).Seconds())
	}
	return err
}

func (s *ftpSession) list(cmd string, args []string) error {
	o := &output{c: s.command, name: "-", flags: os.O_TRUNC}
	if len(args) == 2 {
		o.name, o.path = args[1], s.here(args[1])
	}
	words := []string{cmd}
	if len(args) > 0 && args[0] != "" {
		words = append(words, args[0])
	}
	return s.receive(o, nil, 0, words...)
}

// put is STOR or APPE: file [name].
func (s *ftpSession) put(cmd string, args []string) error {
	name := path.Base(filepath.ToSlash(args[0]))
	if len(args) == 2 {
		name = args[1]
	}
	f, err := os.Open(s.here(args[0]))
	if err != nil {
		return fmt.Errorf("%s: %s", args[0], reason(err))
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.IsDir() {
		return fmt.Errorf("%s: is a directory", args[0])
	}
	if err := s.conn.setType(s.kind); err != nil {
		return err
	}
	var r io.Reader = f
	if s.kind == "A" {
		r = &toCRLF{r: f}
	}
	start := time.Now()
	if err := s.conn.store(r, cmd, name); err != nil {
		return err
	}
	if n, err := f.Seek(0, io.SeekCurrent); err == nil {
		s.say("%d bytes in %.2f seconds\n", n, time.Since(start).Seconds())
	}
	return nil
}

// names returns the files there that patterns match. The server only lists the
// directory, as not all of them know patterns, or the same ones.
func (s *ftpSession) names(patterns []string) ([]string, error) {
	var names []string
	for _, p := range patterns {
		dir, pattern := path.Split(p)
		if !strings.ContainsAny(pattern, `*?[`) {
			names = append(names, p)
			continue
		}
		if _, err := path.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("%s: %v", p, err)
		}
		if err := s.conn.setType("A"); err != nil {
			return nil, err
		}
		words := []string{"NLST"}
		if dir != "" {
			words = append(words, dir)
		}
		var b strings.Builder
		if err := s.conn.retrieve(&limited{w: &b, left: 16 << 20}, 0, words...); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		n := len(names)
		for line := range strings.Lines(b.String()) {
			// Some servers put the directory before each name.
			name := path.Base(strings.TrimRight(line, "\r\n"))
			if match, _ := path.Match(pattern, name); match && (name[0] != '.' || pattern[0] == '.') {
				names = append(names, dir+name)
			}
		}
		if len(names) == n {
			return nil, fmt.Errorf("%s: no such file", p)
		}
	}
	return names, nil
}

// limited fails when it has written too much.
type limited struct {
	w    io.Writer
	left int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.left -= len(p); l.left < 0 {
		return 0, errors.New("the list of files is too long")
	}
	return l.w.Write(p)
}

// each does something with each of the files, if the user does not say no. A file
// with which that fails does not stop the others.
func (s *ftpSession) each(what string, names []string, do func(name string) error) error {
	ask, failed := s.ask, 0
	for _, name := range names {
		if ask {
			fmt.Fprintf(s.err, "%s %s [y]es, [n]o, [a]ll, [q]uit? ", what, printable(name))
			line, err := s.readLine()
			if err != nil {
				return err
			}
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "", "y", "yes":
			case "a", "all":
				ask = false
			case "q", "quit":
				return nil
			default:
				continue
			}
		}
		if err := do(name); err != nil {
			if s.conn.lost || s.ctx.Err() != nil {
				return err
			}
			s.errorf("%s: %v", name, ftpReason(err))
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%s: %d of %d files failed", what, failed, len(names))
	}
	return nil
}

func (s *ftpSession) mget(args []string) error {
	names, err := s.names(args)
	if err != nil {
		return err
	}
	return s.each("mget", names, func(name string) error {
		file, err := localName(name)
		if err != nil {
			return err
		}
		if file == "-" {
			file = "./-" // a file, and not the screen
		}
		return s.get(name, file, false)
	})
}

func (s *ftpSession) mdelete(args []string) error {
	names, err := s.names(args)
	if err != nil {
		return err
	}
	return s.each("mdelete", names, func(name string) error {
		_, _, err := s.conn.cmd("DELE", name)
		return err
	})
}

func (s *ftpSession) mput(args []string) error {
	var names []string
	for _, arg := range args {
		dir, pattern := path.Split(arg)
		if !strings.ContainsAny(pattern, `*?[`) {
			names = append(names, arg)
			continue
		}
		in := dir
		if in == "" {
			in = "."
		}
		entries, err := os.ReadDir(s.here(in))
		if err != nil {
			return fmt.Errorf("%s: %s", in, reason(err))
		}
		n := len(names)
		for _, e := range entries {
			match, err := path.Match(pattern, e.Name())
			if err != nil {
				return fmt.Errorf("%s: %v", arg, err)
			}
			if match && (e.Name()[0] != '.' || pattern[0] == '.') && !e.IsDir() {
				names = append(names, dir+e.Name())
			}
		}
		if len(names) == n {
			return fmt.Errorf("%s: no such file", arg)
		}
	}
	return s.each("mput", names, func(name string) error { return s.put("STOR", []string{name}) })
}

// fromCRLF makes the lines of a text end as they do here.
type fromCRLF struct {
	w  io.Writer
	cr bool // a \r that has not been written
}

func (t *fromCRLF) Write(p []byte) (int, error) {
	out := make([]byte, 0, len(p)+1)
	for _, c := range p {
		if t.cr && c != '\n' {
			out = append(out, '\r')
		}
		if t.cr = c == '\r'; !t.cr {
			out = append(out, c)
		}
	}
	if _, err := t.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// flush writes a \r at the very end.
func (t *fromCRLF) flush() error {
	if !t.cr {
		return nil
	}
	t.cr = false
	_, err := t.w.Write([]byte{'\r'})
	return err
}

// toCRLF makes the lines of a text end as they do in the protocol.
type toCRLF struct {
	r    io.Reader
	rest []byte
	last byte
}

func (t *toCRLF) Read(p []byte) (int, error) {
	if len(t.rest) == 0 {
		buf := make([]byte, 32<<10)
		n, err := t.r.Read(buf)
		for _, c := range buf[:n] {
			if c == '\n' && t.last != '\r' {
				t.rest = append(t.rest, '\r')
			}
			t.rest = append(t.rest, c)
			t.last = c
		}
		if n == 0 {
			return 0, err
		}
	}
	n := copy(p, t.rest)
	t.rest = t.rest[n:]
	return n, nil
}
