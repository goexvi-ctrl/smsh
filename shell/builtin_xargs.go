package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	getopt "github.com/pborman/getopt/v2"
)

func init() {
	reg("xargs", "run a command with arguments from standard input", biXargs)
}

const (
	// xargsBatch is how many bytes of items one run gets, unless a single item
	// has more. It is what GNU xargs takes.
	xargsBatch = 128 << 10
	// xargsMax is how long an item, or what -I makes of the arguments, may
	// become. Without a limit an input that never ends one would fill the
	// memory. Programs on macOS cannot be given more either.
	xargsMax = 1 << 20
)

// givenText is the value of an option, which may be given as an empty one.
type givenText struct {
	given bool
	text  string
}

func (g *givenText) Set(value string, _ getopt.Option) error {
	g.given, g.text = true, value
	return nil
}

func (g *givenText) String() string { return g.text }

// biXargs is xargs. Where the systems differ:
//
//   - If there are no items the command is not run, as on macOS. GNU xargs
//     then runs it once, unless it is given -r.
//   - An empty item between two NULs is one, as for GNU xargs; macOS drops it.
//   - -I goes before -n, as on macOS. "-n 1 -I x" is common, and the same.
//
// A run that ends with status 255 stops xargs, as POSIX says. As its input is
// buffered, what is left of it then is lost to the next command; reading byte
// by byte would slow down every xargs that does come to the end.
func biXargs(s *Shell, sio *IO, args []string) int {
	type xargsOpts struct {
		Null    bool      `getopt:"-0 items end with a NUL, and quotes, blanks and newlines are part of them"`
		Max     givenText `getopt:"-n=NUM run the command with at most NUM items at a time"`
		Replace givenText `getopt:"-I=STR run the command for each line, putting it in place of STR"`
		NoRun   bool      `getopt:"-r do not run the command without items (always so)"`
		Trace   bool      `getopt:"-t print each command to standard error first"`
	}
	opts := &xargsOpts{}
	rest, ok := parseFlags("xargs", opts, args, sio)
	if !ok {
		return 1
	}
	x := &xargs{s: s, sio: sio, name: "echo", trace: opts.Trace}
	if len(rest) > 0 {
		x.name, x.args = rest[0], rest[1:]
	}
	in := newItemReader(sio.in, opts.Null, opts.Replace.given)
	if opts.Replace.given {
		if opts.Replace.text == "" {
			return errf(sio, "xargs", "-I: the text to replace is empty")
		}
		return x.finish(x.replace(in, opts.Replace.text))
	}
	max := 0
	if opts.Max.given {
		n, err := strconv.Atoi(opts.Max.text)
		if err != nil || n < 1 {
			return errf(sio, "xargs", "-n: %s: not a number of items", opts.Max.text)
		}
		max = n
	}
	return x.finish(x.batches(in, max))
}

// xargs is one xargs command.
type xargs struct {
	s      *Shell
	sio    *IO
	name   string // of the command to run
	args   []string
	trace  bool
	status int
}

// errStop ends xargs early, when the message is out and status is set.
var errStop = errors.New("stop")

func (x *xargs) finish(err error) int {
	switch {
	case x.s.ctx.Err() != nil:
		return statusInterrupted
	case err == nil, err == errStop:
		return x.status
	}
	var bad itemError
	if errors.As(err, &bad) {
		return errf(x.sio, "xargs", "%v", bad)
	}
	return readFailed(x.sio, "xargs", "", err)
}

// batches runs the command with up to max items at a time, or if max is 0 with
// as many as xargsBatch allows. After an error in the input the items waiting
// for a run do not get one.
func (x *xargs) batches(in *itemReader, max int) error {
	var items []string
	size := 0
	run := func() error {
		args := append(append([]string(nil), x.args...), items...)
		items, size = nil, 0
		return x.run(args)
	}
	for {
		item, err := in.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(items) > 0 && size+len(item)+1 > xargsBatch {
			if err := run(); err != nil {
				return err
			}
		}
		items = append(items, item)
		size += len(item) + 1
		if len(items) == max {
			if err := run(); err != nil {
				return err
			}
		}
	}
	if len(items) == 0 {
		return nil
	}
	return run()
}

// replace runs the command once for each item, which takes the place of str
// in the arguments. The name of the command stays as it is.
func (x *xargs) replace(in *itemReader, str string) error {
	places := 0
	for _, a := range x.args {
		places += strings.Count(a, str)
	}
	for {
		item, err := in.next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if places > 0 && len(item) > xargsMax/places {
			return itemError("the arguments would be too long")
		}
		args := make([]string, len(x.args))
		for i, a := range x.args {
			args[i] = strings.ReplaceAll(a, str, item)
		}
		if err := x.run(args); err != nil {
			return err
		}
	}
}

// run runs the command in a copy of the shell, so that like a process of its
// own it leaves nothing behind but its status. An error means that there must
// be no other run.
func (x *xargs) run(args []string) error {
	if err := x.s.ctx.Err(); err != nil {
		return err
	}
	if x.trace {
		fmt.Fprintln(x.sio.err, strings.Join(append([]string{x.name}, args...), " "))
	}
	cl := x.s.clone()
	cl.status = 0
	sio := x.sio.unwrapped() // a copy, which an exec in the command can redirect
	sio.in = eofReader{}
	if wd, err := x.s.physicalWd(); err == nil {
		defer x.s.returnTo(wd)
	}
	found := true
	err := cl.endCopy(caught(cl, func() (err error) {
		found, err = cl.runNamed("xargs", x.name, args, sio)
		return err
	}), sio)
	switch {
	case err != nil:
		panic(err) // an interrupt, or commands nested too deeply
	case !found:
		x.status = cl.status
		return errStop
	case cl.status == 255:
		errf(x.sio, "xargs", "%s: exited with status 255, which stops xargs", x.name)
		x.status = 123
		return errStop
	case cl.status != 0:
		x.status = 123
	}
	return nil
}

// runNamed runs a builtin or a script. found is false if there is none called
// name, and then s.status is 127, or 126 for a file that is not a script.
func (s *Shell) runNamed(who, name string, args []string, sio *IO) (found bool, err error) {
	if builtinTab[name] != nil {
		s.status = s.callBuiltin(name, args, sio)
		return true, nil
	}
	file, src, err := s.findScript(name)
	if err != nil {
		return false, s.runUnknown(who, name, args, sio) // for the message
	}
	return true, s.runScript(file, src, args, sio)
}

// caught runs fn and returns what a builtin such as exit unwinds the shell s
// with as an error.
func caught(s *Shell, fn func() error) (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case returnErr:
			s.status = r.code
		case exitErr:
			err = r
		case breakErr:
			err = r
		case continueErr:
			err = r
		case interruptErr:
			err = r
		default:
			panic(r)
		}
	}()
	return fn()
}

// itemError is what is wrong with the text of the input.
type itemError string

func (e itemError) Error() string { return string(e) }

// itemReader splits the input into items.
type itemReader struct {
	r     *bufio.Reader
	null  bool // each ends with a NUL, and nothing else is special
	lines bool // each is a line without its leading blanks, for -I
}

func newItemReader(r io.Reader, null, lines bool) *itemReader {
	return &itemReader{bufio.NewReaderSize(&stickyReader{r: r}, 32*1024), null, lines}
}

// next returns the next item, or io.EOF after the last.
func (in *itemReader) next() (string, error) {
	if in.null {
		return in.untilNull()
	}
	var item []byte
	started := false // it may be empty, as '' is
	quote := byte(0) // the one that is open
	for {
		c, err := in.r.ReadByte()
		if err == io.EOF && quote == 0 && started {
			return string(item), nil
		}
		if err == io.EOF && quote == 0 || err != nil && err != io.EOF {
			return "", err
		}
		switch {
		case quote != 0 && (err == io.EOF || c == '\n'):
			return "", itemError("unmatched " + string(quote) + " in the input (-0 takes it as it is)")
		case quote != 0 && c == quote:
			quote = 0
			continue
		case quote != 0:
		case c == '\'' || c == '"':
			quote, started = c, true
			continue
		case c == '\\':
			if c, err = in.r.ReadByte(); err == io.EOF {
				return "", itemError("nothing follows the \\ at the end of the input")
			} else if err != nil {
				return "", err
			}
		case c == '\n' || !in.lines && (c == ' ' || c == '\t'):
			if started {
				return string(item), nil
			}
			continue
		case !started && (c == ' ' || c == '\t'):
			continue
		}
		started = true
		if item = append(item, c); len(item) > xargsMax {
			return "", errLongItem
		}
	}
}

const errLongItem = itemError("an item in the input is too long")

func (in *itemReader) untilNull() (string, error) {
	var item []byte
	for {
		part, err := in.r.ReadSlice(0)
		item = append(item, part...)
		switch {
		case len(item) > xargsMax:
			return "", errLongItem
		case err == nil:
			return string(item[:len(item)-1]), nil
		case err == io.EOF && len(item) > 0:
			return string(item), nil
		case err != bufio.ErrBufferFull:
			return "", err
		}
	}
}
