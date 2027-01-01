package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

var (
	errNotFound  = errors.New("command not found (external commands are disabled)")
	errNotScript = errors.New("not a shell script (external commands are disabled)")
)

// scriptShells are the interpreters whose scripts smsh takes for its own.
var scriptShells = map[string]bool{
	"sh": true, "smsh": true, "ksh": true, "ksh93": true, "mksh": true,
	"bash": true, "dash": true, "ash": true, "zsh": true,
}

// runUnknown runs the command name, which is neither a function nor a builtin:
// a script, or an error from who.
func (s *Shell) runUnknown(who, name string, args []string, sio *IO) error {
	file, src, err := s.findScript(name)
	switch {
	case interrupted(err):
		return interruptErr{}
	case err == errNotFound:
		fmt.Fprintf(sio.err, "%s: %s: %v\n", who, name, err)
		s.status = 127
		return nil
	case err != nil:
		if file != name {
			name += ": " + file
		}
		fmt.Fprintf(sio.err, "%s: %s: %s\n", who, name, pathErr(err))
		s.status = 126
		return nil
	}
	return s.runScript(file, src, args, sio)
}

// which returns what the command name runs: the name of a function or a builtin,
// the file of a script, or "".
func (s *Shell) which(name string) string {
	if s.funcs[name] != nil || builtinTab[name] != nil {
		return name
	}
	file, _, err := s.findScript(name)
	if err != nil {
		return ""
	}
	return file
}

// findScript looks for the script that name runs: the first file called name
// or name.sh in a directory of PATH that starts with "#!" and names a shell.
// A name with a slash in it is a path already. If there is no script but there
// is a file, the error says what is wrong with that.
func (s *Shell) findScript(name string) (file, src string, err error) {
	err = errNotFound
	if name == "" {
		return "", "", err
	}
	dirs := []string{""}
	if !strings.Contains(name, "/") {
		dirs = s.scriptDirs()
	}
	for _, dir := range dirs {
		for _, suffix := range []string{"", ".sh"} {
			f := dir + name + suffix
			text, ferr := s.readScript(f)
			if ferr == nil || interrupted(ferr) {
				return f, text, ferr
			}
			if ferr != errNotFound && err == errNotFound {
				file, err = f, ferr
			}
		}
	}
	return file, "", err
}

// scriptDirs returns the directories of PATH, each with a slash at the end.
func (s *Shell) scriptDirs() []string {
	list, _ := s.getVar("PATH")
	if list == "" {
		return nil
	}
	dirs := strings.Split(list, ":")
	for i, dir := range dirs {
		if dir == "" {
			dir = "." // as in every shell
		}
		if dir == "~" || strings.HasPrefix(dir, "~/") {
			// An assignment expands only the first ~ of PATH=~/bin:~/lib.
			home, _ := s.getVar("HOME")
			dir = home + dir[1:]
		}
		dirs[i] = strings.TrimSuffix(dir, "/") + "/"
	}
	return dirs
}

// readScript returns the text of a script. It reads no more than the first two
// characters of a file that is not one.
func (s *Shell) readScript(name string) (string, error) {
	// Only a plain file: opening a FIFO would wait for its writer.
	if fi, err := os.Stat(s.path(name)); err != nil || !fi.Mode().IsRegular() {
		return "", errNotFound
	}
	f, err := s.open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); interrupted(err) {
		return "", err
	}
	if string(magic[:]) != "#!" {
		return "", errNotScript
	}
	rest, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	if !forShell(string(rest)) {
		return "", errNotScript
	}
	return "#!" + string(rest), nil
}

// forShell reports whether text, which follows a "#!", names a shell, by itself
// or as the argument of env. No name at all will do.
func forShell(text string) bool {
	line, _, _ := strings.Cut(text, "\n")
	words := strings.Fields(line)
	if len(words) > 0 && path.Base(words[0]) == "env" {
		words = words[1:]
		for len(words) > 0 && (words[0][0] == '-' || strings.Contains(words[0], "=")) {
			words = words[1:]
		}
	}
	return len(words) == 0 || scriptShells[path.Base(words[0])]
}

// runScript runs a script in this shell, as "." does: the variables and
// functions it sets, and the directory it goes to, stay. But it is a command
// too, so what a script expects to have to itself is its own: exit ends the
// script and not the shell, and the arguments, the options, the EXIT trap and
// the state of getopts are put back when it is done.
func (s *Shell) runScript(file, src string, args []string, sio *IO) error {
	prog, err := parseWith(src, nil, 0) // without the aliases of the user
	if err != nil {
		if err == ErrIncomplete {
			err = errors.New("syntax error: unexpected end of file")
		}
		fmt.Fprintf(sio.err, "%s: %v\n", file, err)
		s.status = 2
		return nil
	}
	was := *s
	optind, ok := s.vars["OPTIND"]
	wasOptind := savedVar{optind, ok, s.exported["OPTIND"]}
	defer func() {
		s.name0, s.params, s.opts, s.traps = was.name0, was.params, was.opts, was.traps
		s.aliases, s.aliasChanges = was.aliases, was.aliasChanges
		s.frames, s.loopDepth, s.condDepth = was.frames, was.loopDepth, was.condDepth
		s.interactive, s.trapStatus = was.interactive, was.trapStatus
		s.restoreVar("OPTIND", wasOptind)
		s.optIndex, s.optSub = was.optIndex, was.optSub
	}()
	s.name0, s.params, s.opts, s.traps = file, args, Options{}, map[string]string{}
	s.aliases = map[string]string{}
	s.frames, s.loopDepth, s.condDepth = nil, 0, 0
	s.interactive, s.trapStatus = false, nil
	s.unsetVar("OPTIND")
	s.setVar("OPTIND", "1")
	s.optIndex = 0

	s.status = 0
	own := *sio // an exec in the script redirects the script
	err = s.runList(prog, &own)
	switch e := err.(type) {
	case exitErr:
		s.status, err = e.code, nil
	case returnErr:
		s.status, err = e.code, nil
	}
	if s.ctx.Err() != nil {
		s.status, err = statusInterrupted, interruptErr{}
	}
	s.runExitTrap(&own)
	return err
}
