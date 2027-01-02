// Package netcmd has the commands that use the network: curl, ftp, telnet and wget,
// and cookies, for what curl and wget keep.
//
// They are not part of the shell package, which has no code for the network at
// all, so that a host gets them only if it asks for them, by calling Register
// before it starts any shell:
//
//	netcmd.Register()
//	sh := shell.New()
//
// Like all commands of the shell they are written in Go and start no program.
package netcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	getopt "github.com/pborman/getopt/v2"
	"github.com/pborman/options"

	"github.com/goexvi-ctrl/smsh/shell"
)

// Register adds cookies, curl, ftp, telnet and wget to the builtin commands, and
// their manual pages to those of man. Like shell.RegisterBuiltin it is for all
// shells, and to be called before starting any. A host that does not want one of them takes it away again with
// shell.UnregisterBuiltin.
func Register() {
	shell.RegisterBuiltin("cookies", "list and delete cookies", builtin("cookies", runCookies))
	shell.RegisterBuiltin("curl", "transfer data to or from a URL", builtin("curl", runCurl))
	shell.RegisterBuiltin("ftp", "transfer files to and from an FTP server", builtin("ftp", runFTP))
	RegisterTelnet(nil)
	shell.RegisterBuiltin("wget", "download files", builtin("wget", runWget))
}

const (
	statusUsage       = 2
	statusInterrupted = 130
)

// A command is one run of a builtin.
type command struct {
	name string
	sh   *shell.Shell
	ctx  context.Context // done when the command is to stop
	in   io.Reader
	out  io.Writer
	err  io.Writer
}

func builtin(name string, run func(c *command, args []string) int) shell.BuiltinFunc {
	return func(s *shell.Shell, sio *shell.IO, args []string) int {
		c := &command{name: name, sh: s, ctx: s.Context(), in: sio.In(), out: sio.Out(), err: sio.Err()}
		status := run(c, args)
		if c.ctx.Err() != nil {
			return statusInterrupted
		}
		return status
	}
}

// errorf reports an error, unless the command was interrupted.
func (c *command) errorf(format string, args ...any) {
	if c.ctx.Err() == nil {
		fmt.Fprintf(c.err, "%s: %s\n", c.name, printable(fmt.Sprintf(format, args...)))
	}
}

// printable returns text with a ? for each control character, as what a server
// says is not to move the cursor or change the colors.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return '?'
		}
		return r
	}, text)
}

// parse reads the options in args into opts, which is for the package options.
// Unlike with the other commands of the shell, options can come after the
// arguments too, as in "curl URL -o file".
func (c *command) parse(opts any, parameters string, args []string) (rest []string, ok bool) {
	ok = c.parseInto(opts, parameters, args, &rest)
	return rest, ok
}

// parseInto is parse, but appends the arguments to rest as it gets to them, so
// that an option can do so too, in its turn.
func (c *command) parseInto(opts any, parameters string, args []string, rest *[]string) bool {
	set := getopt.New()
	if err := options.RegisterSet(c.name, opts, set); err != nil {
		c.errorf("%v", err)
		return false
	}
	set.SetParameters(parameters)
	set.VisitAll(func(o getopt.Option) {
		if _, ok := o.Value().(interface{ isFlag() }); ok {
			o.SetFlag() // it takes no value, like a bool
		}
	})
	for {
		if err := set.Getopt(append([]string{c.name}, args...), nil); err != nil {
			c.errorf("%v", err)
			set.PrintUsage(c.err)
			return false
		}
		args = set.Args()
		if len(args) == 0 || set.State() == getopt.DashDash {
			*rest = append(*rest, args...)
			return true
		}
		*rest = append(*rest, args[0])
		args = args[1:]
	}
}

// A list is the value of an option that can be given several times. Unlike a
// []string it does not split the values at commas.
type list []string

func (l *list) Set(value string, _ getopt.Option) error {
	*l = append(*l, value)
	return nil
}

func (l *list) String() string { return "" }

// A text is the value of an option that can also be empty.
type text struct {
	given bool
	value string
}

func (t *text) Set(value string, _ getopt.Option) error {
	t.given, t.value = true, value
	return nil
}

func (t *text) String() string { return t.value }

// seconds makes a duration of an option.
func seconds(n float64) time.Duration { return time.Duration(n * float64(time.Second)) }

// sleep waits, and reports whether it was not interrupted.
func (c *command) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-c.ctx.Done():
		return false
	}
}

// readLine reads a line without its end. It reads byte by byte, so that what
// comes after it is left for the next command.
func (c *command) readLine() (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		if err := c.ctx.Err(); err != nil {
			return "", err
		}
		n, err := c.in.Read(b)
		if n > 0 {
			if b[0] == '\n' {
				return strings.TrimSuffix(string(line), "\r"), nil
			}
			line = append(line, b[0])
		}
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				return string(line), nil
			}
			return "", err
		}
	}
}

// onTerminal reports whether stream is the terminal of the user.
func (c *command) onTerminal(stream any) bool {
	t := c.sh.Terminal()
	return t != nil && t.Is(stream)
}

var errNoTerminal = errors.New("there is no terminal on which to ask for the password")

// askPassword reads a password from the keyboard without showing it.
func (c *command) askPassword(prompt string) (string, error) {
	t := c.sh.Terminal()
	if t == nil {
		return "", errNoTerminal
	}
	keys, release, err := t.Keys()
	if err != nil {
		return "", errNoTerminal
	}
	defer release()
	io.WriteString(c.err, prompt)
	defer io.WriteString(c.err, "\n")
	var typed []byte
	buf := make([]byte, 256)
	for {
		n, err := keys.Read(buf)
		if n > 0 && buf[0] != '\x1b' { // not an arrow key
			for _, b := range buf[:n] {
				switch b {
				case '\r', '\n':
					return string(typed), nil
				case '\x03':
					return "", shell.ErrInterrupted
				case '\x04':
					if len(typed) == 0 {
						return "", io.EOF
					}
				case '\x7f', '\b':
					_, size := utf8.DecodeLastRune(typed)
					typed = typed[:len(typed)-size]
				case '\x15': // ^U
					typed = typed[:0]
				default:
					typed = append(typed, b)
				}
			}
		}
		if err != nil {
			return "", err
		}
	}
}

// netrc looks host up in ~/.netrc.
func (c *command) netrc(host string) (user, password string, ok bool) {
	home, _ := c.sh.Var("HOME")
	if home == "" {
		return "", "", false
	}
	data, err := os.ReadFile(c.sh.Path(home + "/.netrc"))
	if err != nil {
		return "", "", false
	}
	return parseNetrc(string(data), host)
}

func parseNetrc(data, host string) (user, password string, ok bool) {
	var words []string
	macro := false
	for line := range strings.Lines(data) {
		fields := netrcWords(line)
		switch {
		case len(fields) == 0:
			macro = false // a blank line ends the definition of a macro
		case macro || strings.HasPrefix(fields[0], "#"):
		default:
			for i, f := range fields {
				if f == "macdef" {
					macro = true
					fields = fields[:i]
					break
				}
			}
			words = append(words, fields...)
		}
	}
	for i := 0; i < len(words); i++ {
		value := ""
		if i+1 < len(words) {
			value = words[i+1]
		}
		switch words[i] {
		case "machine", "default":
			if ok {
				return user, password, true
			}
			if words[i] == "default" {
				ok = true
				continue
			}
			ok = strings.EqualFold(value, host)
		case "login":
			if ok {
				user = value
			}
		case "password":
			if ok {
				password = value
			}
		case "account":
		default:
			continue
		}
		i++
	}
	return user, password, ok
}

// netrcWords splits a line at blanks. A word in "" can have some, and there a
// backslash before a " makes that part of it.
func netrcWords(line string) []string {
	var words []string
	for {
		line = strings.TrimLeft(line, " \t\r\n")
		if line == "" {
			return words
		}
		if line[0] != '"' {
			end := strings.IndexAny(line, " \t\r\n")
			if end < 0 {
				end = len(line)
			}
			words, line = append(words, line[:end]), line[end:]
			continue
		}
		var word strings.Builder
		i := 1
		for ; i < len(line) && line[i] != '"'; i++ {
			if line[i] == '\\' && i+1 < len(line) {
				i++
			}
			word.WriteByte(line[i])
		}
		words, line = append(words, word.String()), line[min(i+1, len(line)):]
	}
}

// An output is where a document goes: a file, which is created with the first
// of it, so that a failure before that leaves an old file as it was.
type output struct {
	c     *command
	name  string // or "-", for standard output
	path  string // of the file, or "" if that is what the shell takes name for
	flags int    // for opening the file, besides O_WRONLY and O_CREATE
	dirs  bool   // create the directories above it too

	file *os.File
	w    io.Writer
	size int64 // what has been written
	err  error // from opening or writing
}

func (o *output) stdout() bool { return o.name == "-" }

// open creates the file, if that has not been done.
func (o *output) open() error {
	if o.w != nil || o.err != nil {
		return o.err
	}
	if o.stdout() {
		o.w = o.c.out
		return nil
	}
	path := o.path
	if path == "" {
		path = o.c.sh.Path(o.name)
	}
	if o.dirs {
		if o.err = os.MkdirAll(filepath.Dir(path), 0o777); o.err != nil {
			return o.err
		}
	}
	o.file, o.err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|o.flags, 0o666)
	if o.err == nil {
		o.w = o.file
	}
	return o.err
}

func (o *output) Write(p []byte) (int, error) {
	if err := o.open(); err != nil {
		return 0, err
	}
	n, err := o.w.Write(p)
	o.size += int64(n)
	if err != nil {
		o.err = err
	}
	return n, err
}

// close returns the first error of the output. A file can get modified as its
// time.
func (o *output) close(modified time.Time) error {
	if o.file == nil {
		return o.err
	}
	if err := o.file.Close(); o.err == nil {
		o.err = err
	}
	if o.err == nil && !modified.IsZero() {
		os.Chtimes(o.file.Name(), modified, modified) // which is not worth failing for
	}
	o.file = nil
	return o.err
}

// reason returns what went wrong with a file, without its name.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// A meter shows how far a transfer has come, in one line on the terminal.
type meter struct {
	w     io.Writer
	total int64 // or -1
	had   int64 // from an earlier transfer
	done  int64 // had and what has come since
	start time.Time
	shown time.Time
}

// newMeter returns a meter, or nil, which shows nothing, if standard error is not
// the terminal.
func (c *command) newMeter(had, total int64) *meter {
	if !c.onTerminal(c.err) {
		return nil
	}
	now := time.Now()
	return &meter{w: c.err, total: total, had: had, done: had, start: now, shown: now}
}

func (m *meter) Write(p []byte) (int, error) {
	if m != nil {
		m.done += int64(len(p))
		if now := time.Now(); now.Sub(m.shown) >= 200*time.Millisecond {
			m.shown = now
			m.show()
		}
	}
	return len(p), nil
}

func (m *meter) show() {
	line := "\r" + sizeText(m.done)
	if m.total > 0 {
		line = fmt.Sprintf("\r%3d%%  %s of %s", m.done*100/m.total, sizeText(m.done), sizeText(m.total))
	}
	if t := time.Since(m.start).Seconds(); t > 0 {
		rate := float64(m.done-m.had) / t
		line += "  " + sizeText(int64(rate)) + "/s"
		if left := float64(m.total-m.done) / rate; m.done < m.total && rate > 0 && left < 360000 {
			line += fmt.Sprintf("  %v left", (time.Duration(left) * time.Second).String())
		}
	}
	io.WriteString(m.w, line+"\x1b[K")
}

// finish leaves the last state on the screen.
func (m *meter) finish() {
	if m != nil {
		m.show()
		io.WriteString(m.w, "\n")
	}
}

// sizeText writes a number of bytes as ls -h does.
func sizeText(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	f := float64(n)
	for _, unit := range "KMGT" {
		if f /= 1024; f < 1000 || unit == 'T' {
			return fmt.Sprintf("%.1f%c", f, unit)
		}
	}
	return ""
}
