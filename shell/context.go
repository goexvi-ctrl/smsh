package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// statusInterrupted is $? after an interrupt, as 128+SIGINT is elsewhere.
const statusInterrupted = 130

// maxDepth is how deep functions, eval, sourced files and nested shells may
// go. A Go program that overflows its stack cannot recover, and here that
// would take the host down with it.
const maxDepth = 1000

// interruptErr unwinds the interpreter once the shell's context is done.
type interruptErr struct{}

func (interruptErr) Error() string { return "interrupted" }

// SetContext ties the shell to ctx: when ctx is done, whatever the shell is
// running stops, its background jobs included, and nothing more is run.
// Values in ctx are found by builtins through Context. Set it before the
// shell is started.
func (s *Shell) SetContext(ctx context.Context) {
	s.base, s.ctx = ctx, ctx
}

// Context is done when the command being run should stop: at Interrupt, or
// when the context given to SetContext is done, or when the stage of a pipeline
// that the command is in has written to a pipe without a reader. A builtin that
// waits for anything but its own streams has to watch it.
func (s *Shell) Context() context.Context { return s.ctx }

// Interrupt stops what Run is running, as ^C does at a terminal: Run returns,
// with a status of 130. Background jobs carry on. It does nothing when
// nothing is running. Unlike the rest of Shell it may be called from any
// goroutine.
//
// A command stops where it next reads, writes or starts another. One blocked
// in a Read of the reader given to NewIO stops when that returns, so a host
// whose reader waits for the user should make it fail at an interrupt.
//
// EXIT traps run after an interrupt, and a second one stops them. Interrupt
// reports whether it found anything to stop, for a host that starts Run in a
// goroutine and may be ahead of it.
func (s *Shell) Interrupt() bool {
	s.running.Lock()
	defer s.running.Unlock()
	for _, cancel := range s.running.cancels {
		cancel()
	}
	return len(s.running.cancels) > 0
}

// running is what Interrupt reaches from another goroutine: the contexts of
// each Run and EXIT trap in progress, in this shell and those nested in it.
type running struct {
	sync.Mutex
	next    int
	cancels map[int]context.CancelFunc
}

func (r *running) add(cancel context.CancelFunc) (remove func()) {
	r.Lock()
	defer r.Unlock()
	if r.cancels == nil {
		r.cancels = map[int]context.CancelFunc{}
	}
	id := r.next
	r.next++
	r.cancels[id] = cancel
	return func() {
		r.Lock()
		defer r.Unlock()
		delete(r.cancels, id)
	}
}

// begin makes a context under parent that Interrupt ends the one for what the
// shell runs next, and returns the function that puts back the one before.
func (s *Shell) begin(parent context.Context) (end func()) {
	outer := s.ctx
	ctx, cancel := context.WithCancel(parent)
	remove := s.running.add(cancel)
	s.ctx = ctx
	return func() {
		remove()
		s.ctx = outer
		cancel()
	}
}

// SetDir gives the shell a working directory of its own, so that several
// shells in one process can each be somewhere else. From then on cd changes
// only this shell (and the subshells it starts), and relative paths are taken
// from there; the working directory of the process is neither used nor
// changed. A shell without one uses the process's, as a program does.
func (s *Shell) SetDir(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := s.enter(abs, abs); err != nil {
		return err
	}
	s.setVar("PWD", s.logical)
	return nil
}

// Dir returns the shell's working directory, as pwd prints it: symbolic links
// that SetDir or cd went through are part of the name.
func (s *Shell) Dir() string {
	dir, _ := s.getwd()
	return dir
}

// Path returns the file that name means to this shell: name itself if it is
// absolute, or the shell has no directory of its own (SetDir). Builtins that
// open files use it.
func (s *Shell) Path(name string) string { return s.path(name) }

func (s *Shell) path(name string) string {
	// An empty name stays one: it is no file, not the directory.
	if s.dir == "" || name == "" || filepath.IsAbs(name) {
		return name
	}
	// Not filepath.Join, which takes "link/.." for ".".
	if s.dir == "/" {
		return "/" + name
	}
	return s.dir + "/" + name
}

// open opens the file name for a builtin to read, which an interrupt stops.
func (s *Shell) open(name string) (io.ReadCloser, error) {
	f, err := os.Open(s.path(name))
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{ctxReader{s.ctx, f}, f}, nil
}

// readFile returns the contents of the file name.
func (s *Shell) readFile(name string) (string, error) {
	f, err := s.open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	return string(b), err
}

// asTyped makes an error about a file name it as the user did, not by its Path.
func asTyped(err error, name string) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return &os.PathError{Op: pe.Op, Path: name, Err: pe.Err}
	}
	return err
}

// getwd returns the working directory as cd and pwd name it: by the symbolic
// links the shell went through, so that "cd link" and "cd .." lead back.
func (s *Shell) getwd() (string, error) {
	if s.logical != "" && (s.dir != "" || s.logicalHolds()) {
		return s.logical, nil
	}
	return os.Getwd()
}

// physicalWd returns the working directory without symbolic links, which is
// where relative names start.
func (s *Shell) physicalWd() (string, error) {
	if s.dir != "" {
		return s.dir, nil
	}
	dir, err := os.Getwd() // which can be the $PWD of the process
	if err != nil {
		return "", err
	}
	if real, err := realPath(dir); err == nil {
		dir = real
	}
	return dir, nil
}

// logicalHolds reports whether s.logical still names the working directory. A
// link may have been changed, or the host may have moved the process.
func (s *Shell) logicalHolds() bool {
	at := s.dir
	if at == "" {
		at = "."
	}
	is, err := os.Stat(at)
	if err != nil {
		return false
	}
	named, err := os.Stat(s.logical)
	return err == nil && os.SameFile(is, named)
}

// chdir goes to dir, in which ".." takes back the name before it even if that
// is a symbolic link. With physical it is the directory above, as it is for
// all other commands, and the new name of the directory has no links.
func (s *Shell) chdir(dir string, physical bool) error {
	if dir == "" {
		return syscall.ENOENT
	}
	if !physical {
		name, err := s.logicalPath(dir)
		if err == nil {
			err = s.move(name, name)
		}
		if err == nil || filepath.IsAbs(dir) || s.logicalHolds() {
			return err
		}
		// The link that led here is gone. What dir means here still works.
	}
	return s.move(s.path(dir), "")
}

// logicalPath returns the absolute name of dir without "." and "..".
func (s *Shell) logicalPath(dir string) (string, error) {
	path := "/"
	if !filepath.IsAbs(dir) {
		wd, err := s.getwd()
		if err != nil {
			return "", err
		}
		path = wd
	}
	added := 0
	for _, part := range strings.Split(dir, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			if added > 0 {
				// "none/.." is an error, but not one above the sandbox.
				fi, err := os.Stat(path)
				switch {
				case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
					return "", err
				case err == nil && !fi.IsDir():
					return "", syscall.ENOTDIR
				}
				added--
			}
			path = filepath.Dir(path)
		default:
			path = joinName(path, part)
			added++
		}
	}
	return path, nil
}

// move makes path the working directory. logical is its name, or "" for the
// one without links.
func (s *Shell) move(path, logical string) error {
	if s.dir != "" {
		return s.enter(path, logical)
	}
	if err := os.Chdir(path); err != nil {
		return err
	}
	s.logical = logical
	if logical == "" {
		s.logical, _ = s.physicalWd()
	}
	return nil
}

// enter makes the absolute path dir the shell's own directory, and logical its
// name, as in move.
func (s *Shell) enter(dir, logical string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return syscall.ENOTDIR
	}
	if err := syscall.Access(dir, 1); err != nil {
		return err
	}
	// Without symbolic links, as the directory of a process is. In a
	// sandbox the directories above may not be readable: then as it stands.
	if real, err := realPath(dir); err == nil {
		dir = real
	} else {
		dir = filepath.Clean(dir)
	}
	if logical == "" {
		logical = dir
	}
	s.dir, s.logical = dir, logical
	return nil
}

// ctxReader and ctxWriter fail once ctx is done, which is what stops a
// builtin that only reads and writes.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (c ctxWriter) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}

// pipeWriter is the end of a pipe that a stage of a pipeline writes to. A write
// that finds the reader gone ends the stage, as SIGPIPE ends a process: few
// commands look at the errors of their writes, and a loop around one that does
// not would never end.
type pipeWriter struct {
	w   *io.PipeWriter
	end context.CancelFunc
}

func (p *pipeWriter) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil // "echo -n" writes nothing, and so does not find out
	}
	n, err := p.w.Write(b)
	if err != nil {
		p.end()
	}
	return n, err
}

// endingPipes returns the streams for something that a stage starts but that
// does not run in the context of the stage. A pipe among them calls end
// instead of what it called before, which is passed to end.
func (p *IO) endingPipes(end func(stage context.CancelFunc)) *IO {
	own := func(w io.Writer) io.Writer {
		if pw, ok := w.(*pipeWriter); ok {
			return &pipeWriter{pw.w, func() { end(pw.end) }}
		}
		return w
	}
	p = p.unwrapped()
	return &IO{in: p.in, out: own(p.out), err: own(p.err)}
}

func rawReader(r io.Reader) io.Reader {
	if c, ok := r.(ctxReader); ok {
		return c.r
	}
	return r
}

func rawWriter(w io.Writer) io.Writer {
	if c, ok := w.(ctxWriter); ok {
		return c.w
	}
	return w
}

// unwrapped returns the streams without the wrapping of stoppable.
func (p *IO) unwrapped() *IO {
	return &IO{in: rawReader(p.in), out: rawWriter(p.out), err: rawWriter(p.err)}
}

// stoppable returns the streams for a builtin run by s.
func (s *Shell) stoppable(p *IO) *IO {
	return &IO{
		in:  ctxReader{s.ctx, rawReader(p.in)},
		out: ctxWriter{s.ctx, rawWriter(p.out)},
		err: ctxWriter{s.ctx, rawWriter(p.err)},
	}
}

// contained runs fn, which is a goroutine's work, turning a panic in it into
// a failed command: nothing else would catch it, and it would end the host.
func (s *Shell) contained(sio *IO, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(sio.err, "%s: panic: %v\n", s.name0, r)
			s.status = 2
			err = nil
		}
	}()
	return fn()
}

// interrupted reports whether err came from an interrupt.
func interrupted(err error) bool {
	return errors.As(err, &interruptErr{}) || errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded)
}
