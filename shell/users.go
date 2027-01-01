package shell

import (
	"io"
	"os"
	"sync"
)

// users counts who writes to each file that a redirection has opened, and to
// each pipe of a pipeline or a command substitution: the command that it was
// opened for, and the background jobs started in that. The last one closes it,
// as the kernel does for processes.
var users userCounts

type userCounts struct {
	sync.Mutex
	n map[io.Closer]int
}

// open counts the first user of c.
func (u *userCounts) open(c io.Closer) {
	u.Lock()
	defer u.Unlock()
	if u.n == nil {
		u.n = map[io.Closer]int{}
	}
	u.n[c] = 1
}

// hold counts another user of c, and reports whether c is counted at all. The
// streams that the host gave the shell are not.
func (u *userCounts) hold(c io.Closer) bool {
	u.Lock()
	defer u.Unlock()
	if u.n[c] == 0 {
		return false
	}
	u.n[c]++
	return true
}

// release ends the use of c by one user, and reports whether it has closed c
// since that was the last.
func (u *userCounts) release(c io.Closer) bool {
	u.Lock()
	defer u.Unlock()
	if u.n[c] == 0 {
		return false // forgotten
	}
	u.n[c]--
	if u.n[c] > 0 {
		return false
	}
	delete(u.n, c)
	c.Close()
	return true
}

// forget leaves c open for as long as anything refers to it.
func (u *userCounts) forget(c io.Closer) {
	u.Lock()
	defer u.Unlock()
	delete(u.n, c)
}

// holdFor makes the background job ao a user of the streams sio, which it is
// started with, until release is called.
func holdFor(ao *AndOr, sio *IO) (release func()) {
	var held []io.Closer
	hold := func(w io.Writer, writes bool) {
		var c io.Closer
		switch w := w.(type) {
		case *os.File:
			c = w
		case *pipeWriter:
			if !writes {
				return // its reader is not to wait for the job
			}
			c = w.w
		default:
			return
		}
		if users.hold(c) {
			held = append(held, c)
		}
	}
	out, err := ao.writesTo()
	hold(sio.out, out)
	hold(sio.err, err)
	return func() {
		for _, c := range held {
			users.release(c)
		}
	}
}

// writesTo reports whether the job ao can write to the output and to the error
// output that it is started with. In x=$(sleep 60 >/dev/null &) it cannot write
// to the first, and so the substitution does not wait for it.
func (ao *AndOr) writesTo() (out, err bool) {
	if len(ao.Pipes) > 1 {
		return true, true
	}
	cmds := ao.Pipes[0].Cmds
	for i, cmd := range cmds {
		// Where 1 and 2 of the command lead: to those of the job, or to 0,
		// which is anything else.
		to := [3]int{0, 1, 2}
		if i < len(cmds)-1 {
			to[1] = 0
		}
		for _, r := range redirsOf(cmd) {
			fd := r.FD
			if fd == -1 {
				fd = 1
			}
			if r.Op[0] == '<' || fd < 1 || fd > 2 {
				continue
			}
			from := 0
			if r.Op == ">&" {
				switch r.Target.Raw {
				case "1":
					from = to[1]
				case "2":
					from = to[2]
				}
			}
			to[fd] = from
		}
		out = out || to[1] == 1 || to[2] == 1
		err = err || to[1] == 2 || to[2] == 2
	}
	return out, err
}

func redirsOf(cmd Command) []*Redir {
	switch c := cmd.(type) {
	case *SimpleCmd:
		return c.Redirs
	case *IfCmd:
		return c.Redirs
	case *WhileCmd:
		return c.Redirs
	case *ForCmd:
		return c.Redirs
	case *CaseCmd:
		return c.Redirs
	case *GroupCmd:
		return c.Redirs
	}
	return nil
}
