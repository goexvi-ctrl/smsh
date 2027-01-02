package shell

import (
	"context"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// IO carries the standard streams for a command.
type IO struct {
	in  io.Reader
	out io.Writer
	err io.Writer
}

type savedVar struct {
	val      string
	exists   bool
	exported bool
}

type frame map[string]savedVar // saved outer values of function locals

type Shell struct {
	vars     map[string]string
	exported map[string]bool
	funcs    map[string]*FuncDef
	aliases  map[string]string
	params   []string
	name0    string
	status   int
	opts     Options
	frames   []frame
	traps    map[string]string
	// aliasChanges counts the changes to aliases.
	aliasChanges int
	loopDepth    int
	condDepth    int // >0: inside a condition context (errexit suppressed)
	interactive  bool
	substStatus  int  // exit status of the last command substitution
	curBase      *IO  // IO of the currently executing simple command, pre-redirection
	trapStatus   *int // while the EXIT trap runs, the status that the shell ends with
	bgWG         *sync.WaitGroup
	optIndex     int // getopts state
	optSub       int
	exited       bool            // an exit builtin terminated the shell
	dir          string          // working directory of its own (SetDir), or ""; it has no links
	logical      string          // name of the working directory by the links cd went through, or ""
	depth        int             // nesting of functions, eval, scripts and shells
	base         context.Context // of the shell (SetContext), and so of its background jobs
	ctx          context.Context // of the command being run
	running      *running
	term         Terminal     // or nil
	mute         *atomic.Bool // term does not answer questions; shared with copies of the shell
}

func New() *Shell {
	s := &Shell{
		vars:     map[string]string{},
		exported: map[string]bool{},
		funcs:    map[string]*FuncDef{},
		aliases:  map[string]string{},
		traps:    map[string]string{},
		name0:    "smsh",
		bgWG:     &sync.WaitGroup{},
		base:     context.Background(),
		ctx:      context.Background(),
		running:  &running{},
		mute:     &atomic.Bool{},
	}
	for _, kv := range os.Environ() {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			name := kv[:eq]
			if validName(name) {
				s.vars[name] = kv[eq+1:]
				s.exported[name] = true
			}
		}
	}
	if _, ok := s.vars["PATH"]; !ok {
		// An app may have none.
		path := "."
		if home := s.vars["HOME"]; home != "" {
			path = home + "/bin:."
		}
		s.Export("PATH", path)
	}
	if folders != nil {
		s.Export("FOLDERS", folders.Dir())
	}
	if wd, err := os.Getwd(); err == nil {
		s.vars["PWD"] = wd
	}
	s.unsetVar("OPTIND") // not one from outside
	s.setVar("OPTIND", "1")
	return s
}

func (s *Shell) clone() *Shell {
	n := &Shell{
		vars:        make(map[string]string, len(s.vars)),
		exported:    make(map[string]bool, len(s.exported)),
		funcs:       make(map[string]*FuncDef, len(s.funcs)),
		aliases:     maps.Clone(s.aliases),
		params:      append([]string(nil), s.params...),
		name0:       s.name0,
		status:      s.status,
		opts:        s.opts,
		condDepth:   s.condDepth, // -e does not count in "( ... ) ||" either
		traps:       map[string]string{},
		interactive: s.interactive,
		bgWG:        s.bgWG,
		optIndex:    s.optIndex,
		optSub:      s.optSub,
		dir:         s.dir,
		logical:     s.logical,
		depth:       s.depth,
		base:        s.base,
		ctx:         s.ctx,
		running:     s.running,
		term:        s.term,
		mute:        s.mute,
	}
	if len(s.frames) > 0 {
		n.frames = []frame{{}} // local still works, and the end of the copy undoes it
	}
	for k, v := range s.vars {
		n.vars[k] = v
	}
	for k, v := range s.exported {
		n.exported[k] = v
	}
	for k, v := range s.funcs {
		n.funcs[k] = v
	}
	return n
}

func (s *Shell) getVar(name string) (string, bool) {
	if v, ok := s.vars[name]; ok {
		return v, true
	}
	if name == "RANDOM" {
		return strconv.Itoa(rand.Intn(32768)), true
	}
	return "", false
}

func (s *Shell) setVar(name, val string) {
	if name == "OPTIND" {
		s.optSub = 0 // getopts starts at the beginning of an argument, also if it is the same
	}
	s.vars[name] = val
}

func (s *Shell) unsetVar(name string) {
	delete(s.vars, name)
	delete(s.exported, name)
}

// restoreVar puts a variable back as it was when sv was saved.
func (s *Shell) restoreVar(name string, sv savedVar) {
	if sv.exists {
		s.vars[name] = sv.val
		s.exported[name] = sv.exported
	} else {
		s.unsetVar(name)
	}
}

// ifs returns the field-splitting characters.
func (s *Shell) ifs() string {
	if v, ok := s.vars["IFS"]; ok {
		return v
	}
	return " \t\n"
}

// positional returns $n (1-based).
func (s *Shell) positional(n int) string {
	if n == 0 {
		return s.name0
	}
	if n <= len(s.params) {
		return s.params[n-1]
	}
	return ""
}

// specialVar handles $? $$ $# $! $- and digits; ok=false if not special.
func (s *Shell) specialVar(name string) (string, bool) {
	switch name {
	case "?":
		return strconv.Itoa(s.status), true
	case "$":
		return strconv.Itoa(os.Getpid()), true
	case "#":
		return strconv.Itoa(len(s.params)), true
	case "!":
		return "0", true
	case "-":
		f := ""
		if s.opts.Errexit {
			f += "e"
		}
		if s.opts.Xtrace {
			f += "x"
		}
		if s.opts.Nounset {
			f += "u"
		}
		if s.opts.Noglob {
			f += "f"
		}
		return f, true
	case "0":
		return s.name0, true
	}
	if n, err := strconv.Atoi(name); err == nil && n >= 0 {
		return s.positional(n), true
	}
	return "", false
}

// Run parses and executes src. Syntax errors are reported on io.err. Interrupt
// stops it.
func (s *Shell) Run(src string, sio *IO) (status int) {
	defer s.begin(s.ctx)()
	prog, err := s.parse(src)
	if err != nil {
		if err == ErrIncomplete {
			fmt.Fprintf(sio.err, "%s: syntax error: unexpected end of file\n", s.name0)
		} else {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		}
		s.status = 2
		return s.status
	}
	// The command interrupted last may have ended without an error.
	defer func() {
		if s.ctx.Err() != nil {
			s.status = statusInterrupted
			status = s.status
		}
	}()
	if err := s.runList(prog, sio); err != nil {
		if ee, ok := err.(exitErr); ok {
			s.status = ee.code
			s.exited = true
		} else if interrupted(err) {
			s.status = statusInterrupted
		} else {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		}
	}
	return s.status
}

// runExitTrap executes the EXIT trap, if any.
func (s *Shell) runExitTrap(sio *IO) {
	cmd, ok := s.traps["EXIT"]
	if !ok || cmd == "" {
		return
	}
	delete(s.traps, "EXIT")
	if prog, err := s.parse(cmd); err == nil {
		// Not under s.ctx: the trap cleans up after an interrupt too.
		defer s.begin(s.base)()
		ctx, cancel := context.WithCancel(s.ctx)
		defer cancel()
		s.ctx = ctx
		// A pipe without a reader ends the trap, and the stage that the trap
		// is part of if it has not ended yet.
		sio = sio.endingPipes(func(stage context.CancelFunc) { cancel(); stage() })
		saved, outer := s.status, s.trapStatus
		s.trapStatus = &saved
		err := s.runList(prog, sio)
		s.status, s.trapStatus = saved, outer
		if ee, ok := err.(exitErr); ok {
			s.status = ee.code // an exit in the trap has the last word
		}
	}
}

// readLine reads one line (without the newline) byte-at-a-time so that
// consecutive reads from the same stream do not over-consume.
func readLine(r io.Reader) (string, error) {
	var b []byte
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				return string(b), nil
			}
			b = append(b, buf[0])
		}
		if err != nil {
			if len(b) > 0 && err == io.EOF {
				return string(b), nil
			}
			return string(b), err
		}
	}
}
