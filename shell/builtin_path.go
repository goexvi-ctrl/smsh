package shell

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func init() {
	reg("mktemp", "create a temporary file or directory", biMktemp)
	reg("realpath", "print the absolute path without symbolic links", biRealpath)
	reg("readlink", "print the target of a symbolic link", biReadlink)
}

func biMktemp(s *Shell, sio *IO, args []string) int {
	type mktempOpts struct {
		Dir    bool   `getopt:"-d make a directory, not a file"`
		Prefix string `getopt:"-t=PREFIX make PREFIX.random, or a template that ends in XXX, in TMPDIR"`
	}
	opts := &mktempOpts{}
	rest, ok := parseFlags("mktemp", opts, args, sio)
	if !ok {
		return 2
	}
	// macOS makes two files of "-t prefix template". To GNU, where -t has no
	// value, "-td template" is one directory in TMPDIR. As either may be
	// meant, it is an error.
	if len(rest) > 1 || len(rest) == 1 && opts.Prefix != "" {
		return errf(sio, "mktemp", "usage: mktemp [-d] [-t prefix | template]")
	}
	var template string
	if len(rest) == 1 {
		template = rest[0]
		if !isTemplate(template) {
			return errf(sio, "mktemp", "%s: a template has to end in XXX", template)
		}
	} else {
		template = opts.Prefix
		if template == "" {
			template = "tmp"
		}
		if !isTemplate(template) { // the prefix of macOS
			template += ".XXXXXXXXXX"
		}
		dir, _ := s.getVar("TMPDIR")
		if dir == "" {
			dir = "/tmp"
		}
		template = joinName(dir, template)
	}
	name, err := s.makeTemp(template, opts.Dir)
	if interrupted(err) {
		return statusInterrupted
	}
	if err != nil {
		return errf(sio, "mktemp", "%s: %s", template, pathErr(err))
	}
	out := &textOut{sio: sio, cmd: "mktemp"}
	if fmt.Fprintln(out, name); out.err != nil {
		os.Remove(s.path(name)) // nobody knows of it
	}
	return out.finish(0)
}

func isTemplate(name string) bool { return strings.HasSuffix(name, "XXX") }

// makeTemp creates a file, or a directory, called template with random letters
// and digits for the X at its end, and returns its name. Creating it fails if
// the name is taken, so there is no moment in which another could take it.
func (s *Shell) makeTemp(template string, dir bool) (name string, err error) {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	const tries = len(chars) * len(chars) * len(chars) // as many names as XXX has
	base := strings.TrimRight(template, "X")
	random := make([]byte, len(template)-len(base))
	for range tries {
		if err := s.ctx.Err(); err != nil {
			return "", err
		}
		for i := range random {
			random[i] = chars[rand.IntN(len(chars))]
		}
		name = base + string(random)
		if dir {
			err = os.Mkdir(s.path(name), 0o700)
		} else {
			var f *os.File
			f, err = os.OpenFile(s.path(name), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
			if err == nil {
				f.Close()
			}
		}
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	return name, err
}

func biRealpath(s *Shell, sio *IO, args []string) int {
	rest, ok := parseFlags("realpath", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		rest = []string{"."}
	}
	out := &textOut{sio: sio, cmd: "realpath"}
	status := 0
	for _, name := range rest {
		if out.err != nil {
			break
		}
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		path, err := s.absPath(name)
		if err == nil {
			path, err = realPath(path)
		}
		if err != nil {
			status = errf(sio, "realpath", "%s: %s", name, pathErr(err))
			continue
		}
		fmt.Fprintln(out, path)
	}
	return out.finish(status)
}

func biReadlink(s *Shell, sio *IO, args []string) int {
	type readlinkOpts struct {
		Full      bool `getopt:"-f print the absolute name without symbolic links; its last part may be missing"`
		NoNewline bool `getopt:"-n leave out the last newline"`
	}
	opts := &readlinkOpts{}
	rest, ok := parseFlags("readlink", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "readlink", "missing operand")
	}
	out := &textOut{sio: sio, cmd: "readlink"}
	status := 0
	printed := false
	for _, name := range rest {
		if out.err != nil {
			break
		}
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		var to string
		var err error
		if opts.Full {
			if to, err = s.absPath(name); err == nil {
				to, err = realPathToBe(to)
			}
		} else {
			to, err = os.Readlink(s.path(name))
		}
		if err != nil {
			status = 1
			// Without -f this is how a script asks whether name is a link.
			if opts.Full {
				errf(sio, "readlink", "%s: %s", name, pathErr(err))
			}
			continue
		}
		if printed && opts.NoNewline {
			fmt.Fprintln(out)
		}
		fmt.Fprint(out, to)
		if !opts.NoNewline {
			fmt.Fprintln(out)
		}
		printed = true
	}
	return out.finish(status)
}

// absPath returns the file name as an absolute path, which can still have
// symbolic links, "." and ".." in it.
func (s *Shell) absPath(name string) (string, error) {
	if name == "" {
		return "", syscall.ENOENT
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	dir, err := s.physicalWd()
	if err != nil {
		return "", err
	}
	return joinName(dir, name), nil
}

// maxLinks bounds the links followed in one path. The system allows fewer, so
// this counts only if links change while they are being followed.
const maxLinks = 255

// realPath returns the absolute path without symbolic links, "." and "..". All
// of it has to exist.
//
// In a sandbox, as on iOS, the directories above may not be readable, though
// the path as a whole is good. Such a part cannot be told from a link and
// stays as it is. Links below it are still followed, which
// filepath.EvalSymlinks would not do.
func realPath(path string) (string, error) {
	want, err := os.Stat(path) // which finds what is missing, and loops
	if err != nil {
		return "", err
	}
	real, rest := "/", path
	links := 0
	var unread error
	for rest != "" {
		var part string
		part, rest, _ = strings.Cut(rest, "/")
		switch part {
		case "", ".":
			continue
		case "..":
			real = filepath.Dir(real) // it has no links any more
			continue
		}
		next := joinName(real, part)
		to, err := os.Readlink(next)
		if errors.Is(err, fs.ErrPermission) {
			unread = err
		}
		if err != nil {
			real = next // not a link
			continue
		}
		if links++; links > maxLinks {
			return "", syscall.ELOOP
		}
		rest = to + "/" + rest
		if filepath.IsAbs(to) {
			real = "/"
		}
	}
	// A ".." after a part that could not be read may have led elsewhere.
	if unread != nil {
		if got, err := os.Stat(real); err != nil || !os.SameFile(got, want) {
			return "", unread
		}
	}
	return real, nil
}

// realPathToBe is realPath for a file that may not exist yet, in a directory
// that does. A link to such a file leads to where the file would be created.
func realPathToBe(path string) (string, error) {
	for range maxLinks {
		real, err := realPath(path)
		if !errors.Is(err, fs.ErrNotExist) {
			return real, err
		}
		dir, name := splitName(path)
		if name == "." || name == ".." {
			return "", err
		}
		if dir, err = realPath(dir); err != nil {
			return "", err
		}
		path = joinName(dir, name)
		to, err := os.Readlink(path)
		if err != nil {
			return path, nil // the missing part
		}
		if !filepath.IsAbs(to) {
			to = joinName(dir, to)
		}
		path = to
	}
	return "", syscall.ELOOP
}
