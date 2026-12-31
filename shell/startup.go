package shell

import (
	"errors"
	"fmt"
	"io/fs"
)

// RunStartup runs $HOME/.smshrc, if there is one, in this shell: what it sets
// stays set. A host calls it before the first command of an interactive shell,
// or of any other that should know the user's PATH and functions. An exit in the
// file ends only the file. RunStartup reports false if it was interrupted.
func (s *Shell) RunStartup(sio *IO) (ok bool) {
	home, _ := s.getVar("HOME")
	if home == "" {
		return true
	}
	defer s.begin(s.ctx)()
	name := home + "/.smshrc"
	err := s.contained(sio, func() error {
		src, err := s.readFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		prog, err := parseScript(src)
		if err == ErrIncomplete {
			err = errors.New("syntax error: unexpected end of file")
		}
		if err != nil {
			return fmt.Errorf("%s: %v", name, err)
		}
		return s.runList(prog, sio)
	})
	if s.ctx.Err() != nil {
		s.status = statusInterrupted
		return false
	}
	switch err.(type) {
	case nil, exitErr, returnErr, interruptErr:
	default:
		fmt.Fprintf(sio.err, "%s: %v\n", s.name0, err)
	}
	s.status = 0
	return true
}
