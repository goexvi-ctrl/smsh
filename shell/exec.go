package shell

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Control-flow sentinels.
type exitErr struct{ code int }
type returnErr struct{ code int }
type breakErr struct{ n int }
type continueErr struct{ n int }

func (e exitErr) Error() string     { return fmt.Sprintf("exit %d", e.code) }
func (e returnErr) Error() string   { return fmt.Sprintf("return %d", e.code) }
func (e breakErr) Error() string    { return "break" }
func (e continueErr) Error() string { return "continue" }

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

func (s *Shell) runList(l *List, sio *IO) error {
	changes := s.aliasChanges
	for i := 0; i < len(l.AndOrs); i++ {
		if i > 0 && l.src != "" && s.aliasChanges != changes && l.AndOrs[i-1].rest >= 0 {
			rest, err := s.parseRest(l, l.AndOrs[i-1])
			if err != nil {
				fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
				s.status = 2
				return nil
			}
			if len(rest.AndOrs) == 0 {
				return nil
			}
			l, i, changes = rest, 0, s.aliasChanges
		}
		ao := l.AndOrs[i]
		if ao.Bg {
			cl := s.clone()
			cl.running = &running{}     // ^C is not for background jobs
			cl.term = nil               // nor are the other keys
			cl.bgWG = &sync.WaitGroup{} // a wait in the job is not for the job itself
			ctx, cancel := context.WithCancel(s.base)
			cl.ctx = ctx
			// A pipe without a reader ends the job, and not the stage that
			// started it, which may have other things to do.
			bio := (&IO{in: eofReader{}, out: sio.out, err: sio.err}).
				endingPipes(func(context.CancelFunc) { cancel() })
			release := holdFor(ao, bio)
			s.bgWG.Add(1)
			go func(ao *AndOr) {
				defer s.bgWG.Done()
				defer release()
				defer cancel()
				_ = cl.contained(bio, func() error { return cl.endCopy(cl.runAndOr(ao, bio), bio) })
			}(ao)
			s.status = 0
			continue
		}
		if err := s.runAndOr(ao, sio); err != nil {
			return err
		}
	}
	return nil
}

func (s *Shell) runAndOr(ao *AndOr, sio *IO) error {
	last := 0 // the pipeline that ran last
	run := func(i int, cond bool) error {
		last = i
		pl := ao.Pipes[i]
		if cond {
			s.condDepth++
			defer func() { s.condDepth-- }()
		}
		return s.runPipeline(pl, sio)
	}
	if err := run(0, len(ao.Ops) > 0); err != nil {
		return err
	}
	for i, op := range ao.Ops {
		if (op == "&&") != (s.status == 0) {
			continue
		}
		if err := run(i+1, i < len(ao.Ops)-1); err != nil {
			return err
		}
	}
	// In "a && b" a failure of a is no reason to exit, whether or not it is
	// the status of the whole.
	if s.opts.Errexit && s.status != 0 && s.condDepth == 0 &&
		last == len(ao.Pipes)-1 && ao.Pipes[last].checked() {
		return exitErr{s.status}
	}
	return nil
}

// checked reports whether set -e looks at the status of pl. It does not after
// a "!", nor for a command such as for or { }: it has looked at those inside,
// and the status can be that of an "a && b" that it has let pass.
func (pl *Pipeline) checked() bool {
	if pl.Negate {
		return false
	}
	if len(pl.Cmds) > 1 {
		return true
	}
	switch c := pl.Cmds[0].(type) {
	case *SimpleCmd:
		return true
	case *GroupCmd:
		return c.Sub
	}
	return false
}

func (s *Shell) runPipeline(pl *Pipeline, sio *IO) error {
	if s.ctx.Err() != nil {
		return interruptErr{}
	}
	if pl.Negate {
		s.condDepth++
		defer func() { s.condDepth-- }()
	}
	var err error
	if len(pl.Cmds) == 1 {
		err = s.runCommand(pl.Cmds[0], sio)
	} else {
		var wg sync.WaitGroup
		// Ends with the pipeline, or at an interrupt.
		ctx, done := context.WithCancel(s.ctx)
		defer done()
		var prev io.Reader = sio.in
		// What the stage closes when it is done. That is not sio.in: in
		// "a | { b | c; d; }" the pipe from a is for d to read as well.
		var myIn *io.PipeReader
		var lastErr error
		pipefail := s.opts.Pipefail
		failed := make([]int, len(pl.Cmds)-1) // the statuses of all but the last
		for i, cmd := range pl.Cmds {
			isLast := i == len(pl.Cmds)-1
			var pr *io.PipeReader
			var pw *io.PipeWriter
			var stdout io.Writer = sio.out
			sh := s
			end := func() {}
			if !isLast {
				// A context of its own, so that a stage whose reader has gone
				// ends without the rest of the pipeline.
				sh = s.clone()
				sh.ctx, end = context.WithCancel(s.ctx)
				pr, pw = io.Pipe()
				users.open(pw)
				stdout = &pipeWriter{pw, end}
			}
			cio := &IO{in: prev, out: stdout, err: sio.err}
			wg.Add(1)
			go func(i int, sh *Shell, cmd Command, cio *IO, pw *io.PipeWriter, myIn *io.PipeReader, isLast bool) {
				defer wg.Done()
				defer end()
				e := sh.contained(cio, func() error {
					err := sh.runCommand(cmd, cio)
					if !isLast {
						err = sh.endCopy(err, cio)
					}
					return err
				})
				if pw != nil && !users.release(pw) {
					// A background job of the stage still writes to it, and the
					// reader waits for that, but not after an interrupt.
					context.AfterFunc(ctx, func() { pw.Close() })
				}
				if myIn != nil {
					myIn.Close()
				}
				if isLast {
					lastErr = e
				} else if sh.ctx.Err() == nil {
					// A stage whose reader has gone did not fail. Elsewhere
					// "cmd | head -n 1" mostly does not either, since a pipe
					// there has room for what is not read.
					failed[i] = sh.status
				}
			}(i, sh, cmd, cio, pw, myIn, isLast)
			prev, myIn = pr, pr
		}
		wg.Wait()
		err = lastErr
		for i := len(failed) - 1; pipefail && s.status == 0 && i >= 0; i-- {
			s.status = failed[i]
		}
	}
	if pl.Negate {
		if s.status == 0 {
			s.status = 1
		} else {
			s.status = 0
		}
	}
	return err
}

func (s *Shell) runCommand(cmd Command, sio *IO) error {
	switch c := cmd.(type) {
	case *SimpleCmd:
		return s.runSimple(c, sio)
	case *IfCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			for _, cl := range c.Clauses {
				s.condDepth++
				err := s.runList(cl.Cond, nio)
				s.condDepth--
				if err != nil {
					return err
				}
				if s.status == 0 {
					return s.runList(cl.Body, nio)
				}
			}
			if c.Else != nil {
				return s.runList(c.Else, nio)
			}
			s.status = 0
			return nil
		})
	case *WhileCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			last := 0
			s.loopDepth++
			defer func() { s.loopDepth-- }()
			for {
				s.condDepth++
				err := s.runList(c.Cond, nio)
				s.condDepth--
				if err != nil {
					// A break or continue there is for this loop too.
					more, err := afterTurn(err)
					if err != nil {
						return err
					}
					if !more {
						break
					}
					continue
				}
				if (s.status == 0) == c.Until {
					break
				}
				err = s.runList(c.Body, nio)
				last = s.status
				more, err := afterTurn(err)
				if err != nil {
					return err
				}
				if !more {
					break
				}
			}
			s.status = last
			return nil
		})
	case *ForCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			var items []string
			if c.HasIn {
				for _, w := range c.Words {
					fs, err := s.expandFields(w, nio)
					if err != nil {
						return s.expandFail(err, nio)
					}
					items = append(items, fs...)
				}
			} else {
				items = append(items, s.params...)
			}
			last := 0
			s.loopDepth++
			defer func() { s.loopDepth-- }()
			for _, it := range items {
				s.setVar(c.Name, it)
				err := s.runList(c.Body, nio)
				last = s.status
				more, err := afterTurn(err)
				if err != nil {
					return err
				}
				if !more {
					break
				}
			}
			s.status = last
			return nil
		})
	case *CaseCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			val, err := s.expandOne(c.Word, nio)
			if err != nil {
				return s.expandFail(err, nio)
			}
			for _, item := range c.Items {
				for _, pw := range item.Pats {
					_, pat, err := s.expandBoth(pw.Raw, nio)
					if err != nil {
						return s.expandFail(err, nio)
					}
					if matchPat(pat, val) {
						// The commands still see the $? from before the case.
						if len(item.Body.AndOrs) == 0 {
							s.status = 0
						}
						return s.runList(item.Body, nio)
					}
				}
			}
			s.status = 0
			return nil
		})
	case *GroupCmd:
		return s.withRedirs(c.Redirs, sio, func(nio *IO) error {
			if !c.Sub {
				return s.runList(c.Body, nio)
			}
			status, err := s.subshell(c.Body, nio)
			s.status = status
			return err
		})
	case *FuncDef:
		s.funcs[c.Name] = c
		s.status = 0
		return nil
	}
	return fmt.Errorf("internal: unknown command type %T", cmd)
}

// afterTurn says how a loop goes on after its commands have returned err: with
// its next turn, or not. The error left is for what is around the loop.
func afterTurn(err error) (more bool, rest error) {
	switch e := err.(type) {
	case nil:
		return true, nil
	case breakErr:
		if e.n > 1 {
			return false, breakErr{e.n - 1}
		}
		return false, nil
	case continueErr:
		if e.n > 1 {
			return false, continueErr{e.n - 1}
		}
		return true, nil
	}
	return false, err
}

func (s *Shell) withRedirs(rs []*Redir, sio *IO, fn func(*IO) error) error {
	nio, cleanup, err := s.applyRedirs(rs, sio)
	if interrupted(err) {
		return interruptErr{}
	}
	if err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		s.status = 1
		return nil
	}
	defer cleanup()
	defer keepExec(rs, nio, sio)
	return fn(nio)
}

// keepExec hands on what an exec among the commands that had the streams nio
// has done to those, to sio, the streams around them. That is not for the ones
// that the commands were given by rs: they are as before afterwards.
func keepExec(rs []*Redir, nio, sio *IO) {
	if nio == sio {
		return
	}
	var in, out, err bool
	for _, r := range rs {
		switch {
		case r.Op[0] == '<':
			in = true
		case r.FD == 2:
			err = true
		default:
			out = true
		}
	}
	if !in {
		sio.in = nio.in
	}
	if !out {
		sio.out = nio.out
	}
	if !err {
		sio.err = nio.err
	}
}

// expandFail reports an expansion error; non-interactive shells exit.
func (s *Shell) expandFail(err error, sio *IO) error {
	if interrupted(err) {
		return interruptErr{}
	}
	fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
	s.status = 1
	if !s.interactive {
		return exitErr{1}
	}
	return nil
}

// assignWords are commands whose arguments are treated as assignments
// (no field splitting of NAME=value words).
var assignWords = map[string]bool{
	"alias": true, "export": true, "local": true, "typeset": true, "readonly": true,
}

type assignVal struct{ name, val string }

// savedVars are variables as they were before each of a row of assignments.
type savedVars []struct {
	name string
	sv   savedVar
}

func (vs *savedVars) save(s *Shell, name string) {
	old, ok := s.vars[name]
	*vs = append(*vs, struct {
		name string
		sv   savedVar
	}{name, savedVar{old, ok, s.exported[name]}})
}

func (vs savedVars) restore(s *Shell) {
	for i := len(vs) - 1; i >= 0; i-- {
		s.restoreVar(vs[i].name, vs[i].sv)
	}
}

// expandAssigns returns the values that the assignments at the start of a
// command give, and how -x shows them. Each sees those before it, as in
// "D=/tmp F=$D/f"; if they are for a command, so do the commands substituted
// in it. The variables are as before when it returns: what follows, such as a
// redirection, is not to see the values yet, and may fail.
func (s *Shell) expandAssigns(as []Assign, export bool, sio *IO) (vals []assignVal, trace []string, err error) {
	var saved savedVars
	defer func() { saved.restore(s) }()
	for _, a := range as {
		v, err := s.expandOne(a.Value, sio)
		if err != nil {
			return nil, nil, err
		}
		trace = append(trace, a.Name+"="+v)
		saved.save(s, a.Name)
		s.setVar(a.Name, v)
		if export {
			s.exported[a.Name] = true
		}
	}
	for _, a := range as {
		// Not v: a later one can have changed it, as in "a=1 b=$((a+=1))".
		vals = append(vals, assignVal{a.Name, s.vars[a.Name]})
	}
	return vals, trace, nil
}

func (s *Shell) runSimple(c *SimpleCmd, sio *IO) error {
	s.substStatus = 0

	// expand command words
	var argv []string
	for wi, w := range c.Words {
		if wi > 0 && len(argv) > 0 && assignWords[argv[0]] {
			if name, val, ok := splitAssign(w.Raw); ok {
				v, err := s.expandOne(&Word{val}, sio)
				if err != nil {
					return s.expandFail(err, sio)
				}
				argv = append(argv, name+"="+v)
				continue
			}
		}
		fs, err := s.expandFields(w, sio)
		if err != nil {
			return s.expandFail(err, sio)
		}
		argv = append(argv, fs...)
	}

	assigns, trace, err := s.expandAssigns(c.Assigns, len(argv) > 0, sio)
	if err != nil {
		return s.expandFail(err, sio)
	}

	if s.opts.Xtrace {
		parts := append(trace, argv...)
		fmt.Fprintf(sio.err, "+ %s\n", strings.Join(parts, " "))
	}

	// An expansion may have been cut short: rm must not get half its arguments.
	if s.ctx.Err() != nil {
		return interruptErr{}
	}

	if len(argv) == 0 {
		// assignments only (plus possible redirection side effects)
		nio, cleanup, err := s.applyRedirs(c.Redirs, sio)
		if interrupted(err) {
			return interruptErr{}
		}
		if err != nil {
			fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
			s.status = 1
			return nil
		}
		_ = nio
		cleanup()
		for _, a := range assigns {
			s.setVar(a.name, a.val)
		}
		s.status = s.substStatus
		return nil
	}

	nio, cleanup, err := s.applyRedirs(c.Redirs, sio)
	if interrupted(err) {
		return interruptErr{}
	}
	if err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
		s.status = 1
		return nil
	}

	// temporary assignments for the duration of the command
	var saved savedVars
	for _, a := range assigns {
		saved.save(s, a.name)
		s.Export(a.name, a.val) // for sh and env
	}

	name := argv[0]
	args := argv[1:]
	prevBase := s.curBase
	s.curBase = sio

	var cmdErr error
	s.depth++
	func() {
		defer func() { s.depth-- }()
		defer func() {
			if r := recover(); r != nil {
				switch v := r.(type) {
				case exitErr:
					cmdErr = v
				case returnErr:
					cmdErr = v
				case breakErr:
					cmdErr = v
				case continueErr:
					cmdErr = v
				case interruptErr:
					cmdErr = v
				default:
					panic(r)
				}
			}
		}()
		switch {
		case s.depth > maxDepth:
			// Unwound like an interrupt: everything up to the prompt goes.
			fmt.Fprintf(nio.err, "%s: %s: nested too deeply\n", s.name0, name)
			cmdErr = interruptErr{}
		case s.funcs[name] != nil:
			cmdErr = s.callFunc(s.funcs[name], args, nio)
		case builtinTab[name] != nil:
			s.status = s.callBuiltin(name, args, nio)
		default:
			cmdErr = s.runUnknown(s.name0, name, args, nio)
		}
	}()

	s.curBase = prevBase
	saved.restore(s)
	if name != "exec" {
		keepExec(c.Redirs, nio, sio)
	}
	cleanup()
	return cmdErr
}

// callBuiltin runs the builtin called name and returns its status.
func (s *Shell) callBuiltin(name string, args []string, sio *IO) int {
	switch name {
	case "eval", ".", "source", "command":
		// They run commands in this shell, each stoppable by itself. An exec
		// among those has to redirect the shell, and so needs its streams and
		// not a copy.
	default:
		sio = s.stoppable(sio)
	}
	return builtinTab[name].fn(s, sio, args)
}

func (s *Shell) callFunc(fn *FuncDef, args []string, sio *IO) error {
	oldParams := s.params
	s.params = args
	s.frames = append(s.frames, frame{})
	err := s.runCommand(fn.Body, sio)
	fr := s.frames[len(s.frames)-1]
	s.frames = s.frames[:len(s.frames)-1]
	for name, sv := range fr {
		s.restoreVar(name, sv)
	}
	s.params = oldParams
	if re, ok := err.(returnErr); ok {
		s.status = re.code
		return nil
	}
	return err
}

func (s *Shell) applyRedirs(rs []*Redir, sio *IO) (*IO, func(), error) {
	if len(rs) == 0 {
		return sio, func() {}, nil
	}
	nio := &IO{sio.in, sio.out, sio.err}
	var files []*os.File
	cleanup := func() {
		for _, f := range files {
			if sio.in == io.Reader(f) || sio.out == io.Writer(f) || sio.err == io.Writer(f) {
				// An exec has made it one of the streams around the command.
				users.forget(f)
			} else {
				users.release(f)
			}
		}
	}
	opened := func(f *os.File) {
		users.open(f)
		files = append(files, f)
	}
	for _, r := range rs {
		fd := r.FD
		if strings.HasPrefix(r.Op, "<<") && fd > 0 {
			cleanup()
			return nil, nil, fmt.Errorf("input redirection for fd %d not supported", fd)
		}
		if r.Op == "<<" || r.Op == "<<-" {
			body := r.Here.body
			if !r.Here.quoted {
				var err error
				body, err = s.expandHere(body, sio)
				if err != nil {
					cleanup()
					return nil, nil, err
				}
			}
			nio.in = strings.NewReader(body)
			continue
		}
		target, err := s.expandOne(r.Target, sio)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		fail := func(err error) (*IO, func(), error) {
			cleanup()
			return nil, nil, asTyped(err, target)
		}
		switch r.Op {
		case "<<<":
			nio.in = strings.NewReader(target + "\n")
		case "<":
			if fd > 0 {
				return fail(fmt.Errorf("input redirection for fd %d not supported", fd))
			}
			f, err := os.Open(s.path(target))
			if err != nil {
				return fail(err)
			}
			opened(f)
			nio.in = f
		case ">", ">|", ">>":
			flags := os.O_WRONLY | os.O_CREATE
			if r.Op == ">>" {
				flags |= os.O_APPEND
			} else {
				flags |= os.O_TRUNC
			}
			f, err := os.OpenFile(s.path(target), flags, 0666)
			if err != nil {
				return fail(err)
			}
			opened(f)
			if fd == -1 {
				fd = 1
			}
			if err := setWriter(nio, fd, f); err != nil {
				return fail(err)
			}
		case "<>":
			if fd > 0 {
				return fail(fmt.Errorf("fd %d not supported", fd))
			}
			f, err := os.OpenFile(s.path(target), os.O_RDWR|os.O_CREATE, 0666)
			if err != nil {
				return fail(err)
			}
			opened(f)
			nio.in = f
		case ">&":
			if fd == -1 {
				fd = 1
			}
			if target == "-" {
				if err := setWriter(nio, fd, io.Discard); err != nil {
					return fail(err)
				}
			} else if n, aerr := strconv.Atoi(target); aerr == nil {
				w, err := getWriter(nio, n)
				if err != nil {
					return fail(err)
				}
				if err := setWriter(nio, fd, w); err != nil {
					return fail(err)
				}
			} else {
				f, err := os.Create(s.path(target))
				if err != nil {
					return fail(err)
				}
				opened(f)
				if err := setWriter(nio, fd, f); err != nil {
					return fail(err)
				}
			}
		case "<&":
			switch target {
			case "-":
				nio.in = eofReader{}
			case "0":
				// no-op
			default:
				return fail(fmt.Errorf("dup of input fd %q not supported", target))
			}
		default:
			return fail(fmt.Errorf("redirection %q not supported", r.Op))
		}
	}
	return nio, cleanup, nil
}

func setWriter(nio *IO, fd int, w io.Writer) error {
	switch fd {
	case 1:
		nio.out = w
	case 2:
		nio.err = w
	default:
		return fmt.Errorf("fd %d not supported", fd)
	}
	return nil
}

func getWriter(nio *IO, fd int) (io.Writer, error) {
	switch fd {
	case 1:
		return nio.out, nil
	case 2:
		return nio.err, nil
	}
	return nil, fmt.Errorf("fd %d not supported", fd)
}

// subshell runs body in a copy of the shell, with the EXIT trap body sets if
// it sets one, and returns its status. Nothing body does changes s, and the
// working directory, if it belongs to the process, is put back.
func (s *Shell) subshell(body *List, sio *IO) (int, error) {
	cl := s.clone()
	own := *sio // an exec in the subshell redirects the subshell
	if wd, err := s.physicalWd(); err == nil {
		defer s.returnTo(wd)
	}
	if len(body.AndOrs) == 0 {
		cl.status = 0 // as in $(# nothing)
	}
	err := cl.endCopy(cl.runList(body, &own), &own)
	return cl.status, err
}

// endCopy ends s, a copy of a shell for a subshell, a stage of a pipeline or a
// background job, after its commands have returned err. It sets the status,
// runs the EXIT trap if the commands set one, and returns what is left of err
// for the shell that s is a copy of.
func (s *Shell) endCopy(err error, sio *IO) error {
	switch e := err.(type) {
	case nil, breakErr, continueErr:
		err = nil
	case returnErr:
		s.status, err = e.code, nil
	case exitErr:
		s.status, err = e.code, nil
	}
	if s.ctx.Err() != nil {
		// Even if there was no error: the output may be cut short, and must
		// not become the arguments of a command.
		s.status, err = statusInterrupted, interruptErr{}
	}
	s.runExitTrap(sio)
	return err
}

// returnTo puts the process back in the directory wd if a subshell has left
// it. A shell with a directory of its own does not move the process.
func (s *Shell) returnTo(wd string) {
	if s.dir != "" {
		return
	}
	if now, err := os.Getwd(); err != nil || now != wd {
		_ = os.Chdir(wd)
	}
}

// commandSubst runs src in a subshell and returns its captured output.
func (s *Shell) commandSubst(src string, sio *IO) (string, error) {
	prog, err := s.parse(src)
	if err != nil {
		if err == ErrIncomplete {
			err = fmt.Errorf("unexpected end of input")
		}
		return "", fmt.Errorf("command substitution: %v", err)
	}
	// A pipe, because background jobs can write to it after the subshell.
	pr, pw := io.Pipe()
	defer pr.Close()
	users.open(pw)
	var buf bytes.Buffer
	read := make(chan struct{})
	go func() {
		defer close(read)
		buf.ReadFrom(pr)
	}()
	cio := &IO{in: sio.in, out: &pipeWriter{pw, func() {}}, err: sio.err}
	status, err := s.subshell(prog, cio)
	users.release(pw)
	if err != nil {
		return "", err
	}
	select {
	case <-read:
	case <-s.ctx.Done():
		return "", interruptErr{}
	}
	s.substStatus = status
	return strings.TrimRight(buf.String(), "\n"), nil
}
