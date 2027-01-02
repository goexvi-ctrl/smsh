// Package shell implements a small ksh-like shell in which every command is
// a builtin. It can open, read, and write files, but it never executes an
// external program: there is no call to exec anywhere in the package. A command
// that is not a builtin can be a shell script in a directory of $PATH, which the
// shell runs itself.
//
// A shell is created with New, given a set of streams with NewIO or StdIO,
// and driven with Run, RunFile, or REPL:
//
//	sh := shell.New()
//	sh.SetOptions(shell.Options{Errexit: true})
//	status := sh.Run(`for f in *.go; do echo "$f"; done`, shell.StdIO())
//
// A Shell holds mutable state (variables, functions, options, the current
// working directory) and is not safe for concurrent use, Interrupt excepted.
// Its working directory is that of the process unless SetDir gives it one.
package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"sync/atomic"
)

// Options are the shell option flags, corresponding to the set builtin.
type Options struct {
	Errexit bool // -e: exit on the first command failure
	Xtrace  bool // -x: print commands as they execute
	Nounset bool // -u: error on expansion of an unset variable
	Noglob  bool // -f: disable pathname expansion

	// Pipefail: a pipeline has the status of the last command in it that
	// failed. It has no letter, only the name pipefail.
	Pipefail bool

	// Manview: man asks a QueryTerminal to show a page, instead of printing it. It
	// has no letter either. A host whose terminal can do that sets it, before
	// RunStartup, so that the user can turn it off in .smshrc.
	Manview bool
}

// optionNames are the names for set -o, in order, with their letters.
var optionNames = []struct {
	name   string
	letter rune // or 0
}{
	{"errexit", 'e'}, {"manview", 0}, {"noglob", 'f'}, {"nounset", 'u'}, {"pipefail", 0}, {"xtrace", 'x'},
}

// Set turns the option with a name, such as "errexit", on or off, as set -o
// and set +o do.
func (o *Options) Set(name string, on bool) error {
	flag := o.flag(name)
	if flag == nil {
		return fmt.Errorf("unknown option name %q", name)
	}
	*flag = on
	return nil
}

func (o *Options) flag(name string) *bool {
	switch name {
	case "errexit":
		return &o.Errexit
	case "manview":
		return &o.Manview
	case "noglob":
		return &o.Noglob
	case "nounset":
		return &o.Nounset
	case "pipefail":
		return &o.Pipefail
	case "xtrace":
		return &o.Xtrace
	}
	return nil
}

// setLetter is Set for an option letter. It reports whether there is one.
func (o *Options) setLetter(letter rune, on bool) bool {
	for _, n := range optionNames {
		if n.letter == letter {
			*o.flag(n.name) = on
			return true
		}
	}
	return false
}

// SetOptions replaces the shell option flags.
func (s *Shell) SetOptions(o Options) {
	s.opts = o
}

// Options reports the current shell option flags.
func (s *Shell) Options() Options {
	return s.opts
}

// NewIO returns the stream set a shell reads and writes through. Any of the
// arguments may be nil, in which case that stream is discarded (or, for in,
// reads as an immediate EOF).
func NewIO(in io.Reader, out, err io.Writer) *IO {
	if in == nil {
		in = eofReader{}
	}
	if out == nil {
		out = io.Discard
	}
	if err == nil {
		err = io.Discard
	}
	return &IO{in: in, out: out, err: err}
}

// StdIO returns the streams of the current process.
func StdIO() *IO { return NewIO(os.Stdin, os.Stdout, os.Stderr) }

// In, Out, and Err return the streams of an IO, as they were given to NewIO or
// made by a redirection or a pipe, so that a host can recognize its own. A builtin
// registered with RegisterBuiltin uses them to read its input and write its results, rather
// than touching the process streams directly, so that it works under
// redirection and in pipelines.
func (p *IO) In() io.Reader { return rawReader(p.in) }

// Out returns the standard output stream.
func (p *IO) Out() io.Writer { return rawWriter(p.out) }

// Err returns the standard error stream.
func (p *IO) Err() io.Writer { return rawWriter(p.err) }

// A Terminal is the screen and the keyboard of the user, for commands such as
// more that need more of them than an IO gives. The screen has to understand the
// escape sequences ESC [ H (to the top left corner), ESC [ J (clear from the
// cursor on), ESC [ K (clear the rest of the line), ESC [ 7 m (reverse video)
// and ESC [ m (normal).
//
// Commands in the stages of a pipeline run at the same time, so the methods can
// be called from several goroutines.
type Terminal interface {
	// Is reports whether stream is the terminal: as the Out of an IO, its
	// screen, or as the In, its keyboard. Commands page only what goes to the
	// screen.
	Is(stream any) bool

	// Size returns how many lines the screen has, and how many columns.
	Size() (lines, columns int)

	// Keys gives a command the keyboard, until it calls release. In between,
	// a Read of keys returns what a key sends as soon as it is pressed, and
	// the screen does not show it. The arrow keys and their like send the
	// sequences of a VT100 or an xterm, each in one Read. An interrupt has to
	// make Read fail. It is an error if another command has the keyboard.
	Keys() (keys io.Reader, release func(), err error)
}

// A Mode is how a ModeTerminal passes on what is typed.
type Mode int

const (
	// Lines is what a command finds: a line is shown as it is typed, can be
	// corrected, and comes when Return is pressed.
	Lines Mode = iota
	// Hidden is Lines with nothing shown, as for a password.
	Hidden
	// Raw passes on each key at once, as it is sent, and does not show it. ^C is
	// a key like the others. What is written goes to the screen as it is: a \n
	// does not return to the first column.
	Raw
)

// A ModeTerminal is a Terminal for commands such as telnet, in the package netcmd, for
// which another computer may do what the terminal does for others.
type ModeTerminal interface {
	Terminal

	// Input is Keys in the mode m. In Lines and Hidden ^] ends a line as Return
	// does, and is its last byte. An interrupt there makes a Read fail.
	//
	// release makes a Read that waits fail. What was typed and not read is for
	// whoever reads next, except for the rest of a Hidden line, which is dropped.
	Input(m Mode) (in io.Reader, release func(), err error)

	// Resized has f called after each change of the Size, until stop is called.
	// f does not wait.
	Resized(f func()) (stop func())
}

// A CloudSigner is a Terminal with a sign of its own for a file that is not
// downloaded from iCloud, which ls puts after its name. The one of the Files app
// is no character, so an app that wants it has CloudSign return one for private
// use, and draws the icon in its place. Other terminals get U+2601, a cloud.
type CloudSigner interface {
	Terminal
	CloudSign() string
}

// A QueryTerminal is a Terminal that man can ask to show a manual page in its own way,
// as iPadSSH does, if the option Manview is set. It is for a terminal emulator, and for a program that runs at one:
// the question, ESC ] 7717 ; man;NAME BEL ESC [ c, is written to the screen, and another
// screen could show it as text. man reads the answer from Keys, as if it had been typed:
// #MAN OK NAM# or #MAN NONE NAM#, and a return, if the terminal knows the question, and
// then in any case its device attributes, ESC [ ? ... c.
//
// release has to make a Read of the keys that waits fail, as man does not wait for
// long.
type QueryTerminal interface {
	Terminal

	// Unread puts back p, which was read from the keys of Keys but is not for the
	// command: what was typed while it waited for the answer. Whoever reads next
	// gets it, before anything else. It is called before release.
	Unread(p []byte)
}

// SetTerminal gives the shell a terminal, or with nil takes it away. Without
// one, as at first, more copies its input like cat.
func (s *Shell) SetTerminal(t Terminal) { s.term, s.mute = t, &atomic.Bool{} }

// Terminal returns what SetTerminal gave the shell, or nil. A builtin that is to
// read a password, or to draw on the screen, needs it.
func (s *Shell) Terminal() Terminal { return s.term }

// SetArgs sets $0 and the positional parameters.
func (s *Shell) SetArgs(name0 string, params ...string) {
	s.name0 = name0
	s.params = append([]string(nil), params...)
}

// Args returns $0 followed by the positional parameters.
func (s *Shell) Args() []string {
	return append([]string{s.name0}, s.params...)
}

// Status returns the exit status of the last command run.
func (s *Shell) Status() int { return s.status }

// Exited reports whether the shell was terminated by the exit builtin.
func (s *Shell) Exited() bool { return s.exited }

// SetInteractive marks the shell as interactive. Interactive shells report
// expansion errors without aborting the current input.
func (s *Shell) SetInteractive(v bool) { s.interactive = v }

// Var returns the value of a shell variable.
func (s *Shell) Var(name string) (string, bool) { return s.getVar(name) }

// SetVar sets a shell variable.
func (s *Shell) SetVar(name, val string) { s.setVar(name, val) }

// Unset removes a shell variable.
func (s *Shell) Unset(name string) { s.unsetVar(name) }

// Export sets a variable and marks it for export, as the export builtin does.
func (s *Shell) Export(name, val string) {
	s.setVar(name, val)
	s.exported[name] = true
}

// Func reports whether a shell function of the given name is defined.
func (s *Shell) Func(name string) bool { _, ok := s.funcs[name]; return ok }

// RunFile reads path and runs it, with $0 set to path and the positional
// parameters set to args. It returns the exit status; a status of 127 with a
// non-nil error means the file could not be read.
func (s *Shell) RunFile(path string, args []string, sio *IO) (int, error) {
	data, err := s.readFile(path)
	if err != nil {
		s.status = 127
		return s.status, err
	}
	s.SetArgs(path, args...)
	return s.Run(data, sio), nil
}

// RunExitTrap runs the EXIT trap, if one is set. Call it once, after the
// shell's final input has been run.
func (s *Shell) RunExitTrap(sio *IO) { s.runExitTrap(sio) }

// ErrInterrupted is what a Read of the terminal returns to REPL when the user
// interrupts it.
var ErrInterrupted = errors.New("interrupted")

// REPL reads commands from sio.in and runs them until end of input or an exit
// builtin, prompting on sio.err with $PS1 and $PS2. Input that is not yet a
// complete command (an unterminated quote, an open if, and so on) is carried
// over to the next line.
//
// Interrupt stops the command and not the REPL. For an interrupt at the prompt
// to drop the line, the Read of sio.in has to return ErrInterrupted.
func (s *Shell) REPL(sio *IO) {
	s.interactive = true
	acc := ""
	for {
		prompt := s.prompt("PS1", "smsh$ ")
		if acc != "" {
			prompt = s.prompt("PS2", "> ")
		}
		fmt.Fprint(sio.err, prompt)
		line, err := readLine(sio.in)
		if errors.Is(err, ErrInterrupted) {
			acc = ""
			s.status = statusInterrupted
			continue
		}
		if err != nil && line == "" && acc == "" {
			fmt.Fprintln(sio.err)
			return
		}
		acc += line + "\n"
		if _, perr := s.parse(acc); perr == ErrIncomplete && err == nil {
			continue
		}
		src := acc
		acc = ""
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(sio.err, "%s: panic: %v\n", s.name0, r)
					s.status = 2
				}
			}()
			s.Run(src, sio)
		}()
		if err != nil || s.exited {
			return
		}
	}
}

func (s *Shell) prompt(name, def string) string {
	if v, ok := s.getVar(name); ok {
		return v
	}
	return def
}

// A LineREPL drives the shell one input line at a time. It is the interactive
// loop of REPL turned inside out, for a host that supplies input from a UI
// (a text field, say) rather than an io.Reader and wants to render the prompt
// and output itself: think a shell pane in a GUI editor. Like REPL it carries
// an incomplete command (an unterminated quote, an open if/for) over to the
// next line and shows PS2 until it completes.
type LineREPL struct {
	sh  *Shell
	acc string // accumulated continuation lines, "" between commands
}

// LineREPL returns a line-at-a-time interactive driver for the shell, marking
// it interactive (expansion errors are reported without aborting).
func (s *Shell) LineREPL() *LineREPL {
	s.interactive = true
	return &LineREPL{sh: s}
}

// Continued reports whether the driver is mid-command, awaiting continuation
// lines. Hosts show the PS2 prompt while it is true, PS1 otherwise.
func (r *LineREPL) Continued() bool { return r.acc != "" }

// Reset drops the lines of an unfinished command, as ^C at a prompt does.
func (r *LineREPL) Reset() { r.acc = "" }

// Prompt is the prompt to show for the next input line: $PS2 (default "> ")
// mid-command, else $PS1 (default "smsh$ ").
func (r *LineREPL) Prompt() string {
	if r.acc != "" {
		return r.sh.prompt("PS2", "> ")
	}
	return r.sh.prompt("PS1", "smsh$ ")
}

// Feed supplies one input line (without its trailing newline) and runs it once
// it completes a command, writing output and errors to sio. When the line only
// continues an unfinished command it is buffered and Feed returns with ran
// false. Feed reports whether the shell has exited (an exit builtin ran), after
// which the host should stop feeding and close the session.
func (r *LineREPL) Feed(line string, sio *IO) (ran, exited bool) {
	r.acc += line + "\n"
	if _, perr := r.sh.parse(r.acc); perr == ErrIncomplete {
		return false, false
	}
	src := r.acc
	r.acc = ""
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				fmt.Fprintf(sio.err, "%s: panic: %v\n", r.sh.name0, rec)
				r.sh.status = 2
			}
		}()
		r.sh.Run(src, sio)
	}()
	return true, r.sh.exited
}

// BuiltinFunc is the implementation of a builtin command. It returns the
// exit status of the command.
type BuiltinFunc func(s *Shell, sio *IO, args []string) int

// RegisterBuiltin adds a builtin command, replacing any existing one of the
// same name. args excludes the command name itself. The table of builtins is
// global to the package, so register before starting any shell.
func RegisterBuiltin(name, desc string, fn BuiltinFunc) {
	reg(name, desc, builtinFn(fn))
}

// UnregisterBuiltin takes away a builtin command that makes no sense in the
// host, such as more where nothing can stop the text. Its name is then that of
// no command, and free for a script. Do this too before starting any shell.
func UnregisterBuiltin(name string) { delete(builtinTab, name) }

// Builtins returns the names of all builtin commands, sorted.
func Builtins() []string {
	names := make([]string, 0, len(builtinTab))
	for name := range builtinTab {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
