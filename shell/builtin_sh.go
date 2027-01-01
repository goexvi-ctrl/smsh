package shell

import (
	"fmt"
	"io"
)

func init() {
	reg("sh", "run a shell script from stdin, -c, or a file", biSh)
	reg("smsh", "run a shell script from stdin, -c, or a file", biSh)
}

// biSh is the "sh"/"smsh" builtin. Like a real sh it runs a script:
//
//	sh [-efux] [-o name] -c command [name [argument ...]]
//	sh [-efux] [-o name] file [argument ...]
//	sh [-efux] [-o name] [-s [argument ...]]
//
// The last form reads the script from standard input, and is what makes vi's
// "!Gsh" work: the filter feeds the buffer lines to sh's stdin, sh runs them,
// and the output replaces the lines. All of the input is the script then, so
// the commands in it have none to read.
//
// The script runs in a shell of its own, which has the caller's exported
// variables and nothing else of it, and cannot change the caller.
func biSh(s *Shell, sio *IO, args []string) int {
	var o Options
	command, stdin := false, false
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			break
		}
		for _, c := range arg[1:] {
			switch c {
			case 'c':
				command = true
			case 's':
				stdin = true
			case 'o':
				if len(args) == 0 {
					fmt.Fprintln(sio.err, "sh: -o: option requires an argument")
					return 2
				}
				if err := o.Set(args[0], true); err != nil {
					fmt.Fprintf(sio.err, "sh: %v\n", err)
					return 2
				}
				args = args[1:]
			default:
				if !o.setLetter(c, true) {
					fmt.Fprintf(sio.err, "sh: unknown option -%c\n", c)
					return 2
				}
			}
		}
	}

	name, script, in := "sh", "", sio.in
	switch {
	case command:
		if len(args) == 0 {
			fmt.Fprintln(sio.err, "sh: -c: option requires an argument")
			return 2
		}
		script, args = args[0], args[1:]
		if len(args) > 0 {
			name, args = args[0], args[1:]
		}
	case len(args) > 0 && !stdin:
		data, err := s.readFile(args[0])
		if err != nil {
			fmt.Fprintf(sio.err, "sh: %s: %s\n", args[0], pathErr(err))
			return 127
		}
		name, script, args = args[0], data, args[1:]
	default:
		data, err := io.ReadAll(sio.in)
		if err != nil {
			fmt.Fprintf(sio.err, "sh: %v\n", err)
			return 1
		}
		script, in = string(data), nil
	}

	sub := New()
	sub.vars, sub.exported = map[string]string{}, map[string]bool{}
	for n, on := range s.exported {
		if v, ok := s.vars[n]; ok && on {
			sub.Export(n, v)
		}
	}
	delete(sub.exported, "OPTIND")
	sub.setVar("OPTIND", "1")
	sub.dir, sub.logical, sub.depth = s.dir, s.logical, s.depth
	sub.base, sub.ctx, sub.running = s.base, s.ctx, s.running
	sub.term = s.term
	if wd, err := s.getwd(); err == nil {
		sub.setVar("PWD", wd)
	}
	if wd, err := s.physicalWd(); err == nil {
		defer s.returnTo(wd)
	}
	sub.SetOptions(o)
	sub.SetArgs(name, args...)
	nio := NewIO(in, sio.out, sio.err)
	sub.Run(script, nio)
	sub.runExitTrap(nio)
	return sub.status
}
