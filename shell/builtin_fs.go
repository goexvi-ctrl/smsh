package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func init() {
	reg("cd", "change the working directory", biCd)
	reg("pwd", "print the working directory", biPwd)
	reg("ls", "list directory contents", biLs)
	reg("cat", "concatenate files", biCat)
	reg("cp", "copy files", biCp)
	reg("mv", "move (rename) files", biMv)
	reg("rm", "remove files", biRm)
	reg("mkdir", "create directories", biMkdir)
	reg("rmdir", "remove empty directories", biRmdir)
	reg("touch", "create files / update timestamps", biTouch)
	reg("ln", "create links", biLn)
	reg("chmod", "change file modes (octal)", biChmod)
}

func biCd(s *Shell, sio *IO, args []string) int {
	type cdOpts struct {
		Physical bool `getopt:"-P take .. for the directory above, and name the new one without links"`
		Logical  bool `getopt:"-L take .. for the way back through a link (default)"`
	}
	opts := &cdOpts{}
	rest, ok := parseFlags("cd", opts, args, sio)
	if !ok {
		return 2
	}
	var dir string
	printIt := false
	switch {
	case len(rest) == 0:
		dir, _ = s.getVar("HOME")
		if dir == "" {
			return errf(sio, "cd", "HOME not set")
		}
	case rest[0] == "-":
		dir, _ = s.getVar("OLDPWD")
		if dir == "" {
			return errf(sio, "cd", "OLDPWD not set")
		}
		printIt = true
	default:
		dir = rest[0]
	}
	old, _ := s.getwd()
	if err := s.chdir(dir, opts.Physical); err != nil {
		return errf(sio, "cd", "%s: %v", dir, pathErr(err))
	}
	now, _ := s.getwd()
	s.setVar("OLDPWD", old)
	s.setVar("PWD", now)
	if printIt {
		fmt.Fprintln(sio.out, now)
	}
	return 0
}

func pathErr(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err.Error()
	}
	if le, ok := err.(*os.LinkError); ok {
		return le.Err.Error()
	}
	return err.Error()
}

func biPwd(s *Shell, sio *IO, args []string) int {
	type pwdOpts struct {
		Physical bool `getopt:"-P print the name without symbolic links"`
		Logical  bool `getopt:"-L print the name with the links cd went through (default)"`
	}
	opts := &pwdOpts{}
	if _, ok := parseFlags("pwd", opts, args, sio); !ok {
		return 2
	}
	getwd := s.getwd
	if opts.Physical {
		getwd = s.physicalWd
	}
	wd, err := getwd()
	if err != nil {
		return errf(sio, "pwd", "%v", err)
	}
	fmt.Fprintln(sio.out, wd)
	return 0
}

func biCat(s *Shell, sio *IO, args []string) int {
	type catOpts struct {
		Number bool `getopt:"-n number output lines"`
	}
	opts := &catOpts{}
	rest, ok := parseFlags("cat", opts, args, sio)
	if !ok {
		return 2
	}
	out := &textOut{sio: sio, cmd: "cat"}
	lineNo := 1
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		if !opts.Number {
			_, err := io.Copy(out, r)
			return err
		}
		in := allLines(r)
		for out.err == nil && in.next() {
			fmt.Fprintf(out, "%6d\t%s\n", lineNo, in.line)
			lineNo++
		}
		return in.readErr()
	}))
}

func biCp(s *Shell, sio *IO, args []string) int {
	type cpOpts struct {
		Recursive bool `getopt:"-r copy directories recursively"`
		RecAlias  bool `getopt:"-R copy directories recursively"`
		Force     bool `getopt:"-f overwrite without complaint"`
	}
	opts := &cpOpts{}
	rest, ok := parseFlags("cp", opts, args, sio)
	if !ok {
		return 2
	}
	recursive := opts.Recursive || opts.RecAlias
	if len(rest) < 2 {
		return errf(sio, "cp", "usage: cp [-rf] source... dest")
	}
	dest := rest[len(rest)-1]
	srcs := rest[:len(rest)-1]
	destInfo, derr := os.Stat(s.path(dest))
	destIsDir := derr == nil && destInfo.IsDir()
	if len(srcs) > 1 && !destIsDir {
		return errf(sio, "cp", "%s: not a directory", dest)
	}
	status := 0
	failed := func(err error) error {
		status = errf(sio, "cp", "%v", err)
		return nil
	}
	for _, src := range srcs {
		target := dest
		if destIsDir {
			target = targetIn(dest, src)
		}
		c := &copier{s: s, recursive: recursive, failed: failed}
		if err := c.copy(src, target, false); interrupted(err) {
			return statusInterrupted
		} else if err != nil {
			failed(err)
		}
	}
	return status
}

// targetIn returns the name that src gets when it is copied or moved into the
// directory dir. One without a name of its own, as "..", becomes dir itself.
func targetIn(dir, src string) string {
	switch base := filepath.Base(src); base {
	case ".", "..", "/":
		return dir
	default:
		return joinName(dir, base)
	}
}

// joinName returns the name of an entry of dir. Not filepath.Join, which takes
// "link/.." for ".".
func joinName(dir, name string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// splitName is the opposite of joinName. The directory of a bare name is ".".
func splitName(path string) (dir, name string) {
	path = strings.TrimRight(path, "/")
	i := strings.LastIndexByte(path, '/')
	if i < 0 {
		return ".", path
	}
	return path[:i+1], path[i+1:]
}

// named puts the name the user knows a file by before what went wrong with it.
// An interrupt stays as it is: it is not about the file.
func named(name string, err error) error {
	if interrupted(err) {
		return err
	}
	return fmt.Errorf("%s: %s", name, pathErr(err))
}

// A copier copies one operand of cp, or of mv to another volume.
type copier struct {
	s         *Shell
	recursive bool        // directories with all that is in them, and links as links
	keep      bool        // modes and modification times too
	top       os.FileInfo // the directory being copied, if it is one

	// failed gets the errors after which the copy can go on, and ends it by
	// returning one.
	failed func(error) error
	// warn gets the errors that leave the copy complete but for its mode or
	// time. Only keep needs it.
	warn func(error)
	// What is copied to tmp gets the name dst in the end, and in messages.
	tmp, dst string
}

// shown returns the name for messages of a file being written.
func (c *copier) shown(name string) string {
	if rest, ok := strings.CutPrefix(name, c.tmp); ok && c.tmp != "" {
		return c.dst + rest
	}
	return name
}

// copy copies src to dst. With fresh, dst is in a directory that this copier
// made, so nothing can have that name yet. If something does, two names in the
// source are one to the file system of dst, which takes "a" and "A" for the
// same; the second must not replace the first, or be written through it if it
// is a link.
func (c *copier) copy(src, dst string, fresh bool) error {
	if err := c.s.ctx.Err(); err != nil {
		return err
	}
	stat := os.Stat
	if c.recursive {
		stat = os.Lstat // which still follows a name that ends in a slash
	}
	fi, err := stat(c.s.path(src))
	switch {
	case err != nil:
		return named(src, err)
	case fi.IsDir() && !c.recursive:
		return fmt.Errorf("%s: is a directory (use -r)", src)
	case fi.IsDir():
		return c.copyDir(src, dst, fi, fresh)
	case fi.Mode()&fs.ModeSymlink != 0:
		return c.copyLink(src, dst, fi, fresh)
	case c.recursive && !fi.Mode().IsRegular():
		// Opening a FIFO waits for a writer, and a device may have no end.
		return fmt.Errorf("%s: not copied: not a file, directory or symbolic link", src)
	}
	return c.copyFile(src, dst, fi, fresh)
}

func (c *copier) copyDir(src, dst string, fi os.FileInfo, fresh bool) error {
	path := c.s.path(dst)
	made := true
	if !fresh {
		var err error
		if made, err = c.enterDir(path, fi); err != nil {
			return named(c.shown(dst), err)
		}
	}
	if !made {
		return c.copyEntries(src, dst, false)
	}
	if err := os.Mkdir(path, fi.Mode().Perm()); err != nil {
		return named(c.shown(dst), err)
	}
	// A directory that may not be written to gets its mode once it is full.
	// What Mkdir made of the mode is known only now, because of the umask.
	di, err := os.Lstat(path)
	if err != nil {
		return named(c.shown(dst), err)
	}
	mode := di.Mode()
	locked := mode&0o700 != 0o700
	if locked {
		if err := os.Chmod(path, mode|0o700); err != nil {
			return named(c.shown(dst), err)
		}
	}
	err = c.copyEntries(src, dst, true)
	if c.keep {
		if err == nil {
			c.keepAttrs(dst, fi)
		}
	} else if locked {
		if cerr := os.Chmod(path, mode); err == nil && cerr != nil {
			err = named(c.shown(dst), cerr)
		}
	}
	return err
}

// enterDir looks at the place, path, for a copy of the directory fi, and
// reports whether it has to be made. If not, the copy adds to what is there.
func (c *copier) enterDir(path string, fi os.FileInfo) (missing bool, err error) {
	first := c.top == nil
	if first {
		c.top = fi
	}
	// Below the first directory only a link can lead back into the source.
	li, err := os.Lstat(path)
	if first || err == nil && li.Mode()&fs.ModeSymlink != 0 {
		if err := checkOutside(c.top, path); err != nil {
			return false, err
		}
	}
	if first {
		dir, _ := splitName(path)
		if err := os.MkdirAll(dir, 0o777); err != nil {
			return false, err
		}
	}
	di, err := os.Stat(path)
	if err == nil && !di.IsDir() {
		return false, syscall.ENOTDIR
	}
	return err != nil, nil
}

func (c *copier) copyEntries(src, dst string, fresh bool) error {
	ents, err := os.ReadDir(c.s.path(src))
	if err != nil {
		if err := c.failed(named(src, err)); err != nil {
			return err
		}
	}
	for _, e := range ents {
		err := c.copy(joinName(src, e.Name()), joinName(dst, e.Name()), fresh)
		if err != nil && !interrupted(err) {
			err = c.failed(err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

var errIntoItself = errors.New("cannot copy a directory into itself")

// checkOutside fails if path is, or would be, the directory top or anywhere
// below it. It goes up from path by "..", comparing the directories and not
// their names, which can differ in case or lead through symbolic links.
func checkOutside(top os.FileInfo, path string) error {
	fi, err := os.Stat(path)
	for errors.Is(err, fs.ErrNotExist) {
		// Not there yet: what counts is where it would be made.
		dir, name := splitName(path)
		if dir == path || name == ".." {
			return err
		}
		path = dir
		fi, err = os.Stat(path)
	}
	if err != nil {
		return err
	}
	for !os.SameFile(fi, top) {
		path = joinName(path, "..")
		up, err := os.Stat(path)
		// Where there is no way up for lack of permission, as in a sandbox,
		// the copy could not have come down either.
		if errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if err != nil {
			return err
		}
		if os.SameFile(fi, up) {
			return nil // the root
		}
		fi = up
	}
	return errIntoItself
}

func (c *copier) copyLink(src, dst string, fi os.FileInfo, fresh bool) error {
	to, err := os.Readlink(c.s.path(src))
	if err != nil {
		return named(src, err)
	}
	path := c.s.path(dst)
	err = os.Symlink(to, path)
	if fresh || !errors.Is(err, fs.ErrExist) {
		if err != nil {
			return named(c.shown(dst), err)
		}
		return nil
	}
	// The link takes the place of what is there, unless that is the link
	// itself or the file it leads to, which would be lost.
	old, err := os.Lstat(path)
	if err != nil {
		return named(dst, err)
	}
	if old.IsDir() {
		return named(dst, syscall.EISDIR)
	}
	file, err := os.Stat(c.s.path(src))
	if os.SameFile(fi, old) || err == nil && os.SameFile(file, old) {
		return errSameFile(src, dst)
	}
	tmp := tempName(path)
	if err := os.Symlink(to, tmp); err != nil {
		return named(dst, err)
	}
	if err := rename(tmp, path); err != nil {
		os.Remove(tmp)
		return named(dst, err)
	}
	return nil
}

func errSameFile(a, b string) error {
	return fmt.Errorf("%s and %s are the same file", a, b)
}

func (c *copier) copyFile(src, dst string, fi os.FileInfo, fresh bool) error {
	in, err := os.Open(c.s.path(src))
	if err != nil {
		return named(src, err)
	}
	defer in.Close()
	path := c.s.path(dst)
	flags := os.O_WRONLY | os.O_CREATE
	if fresh {
		flags |= os.O_EXCL
	} else if di, err := os.Stat(path); c.recursive && err == nil && di.Mode()&fs.ModeNamedPipe != 0 {
		return fmt.Errorf("%s: not written to: is a named pipe", dst)
	}
	// Not O_TRUNC: out may turn out to be the same file as in.
	out, err := os.OpenFile(path, flags, fi.Mode().Perm())
	if err != nil {
		return named(c.shown(dst), err)
	}
	err = c.copyData(in, out, src, dst)
	// A full disk or a lost network volume may show up only here.
	if cerr := out.Close(); err == nil && cerr != nil {
		err = named(c.shown(dst), cerr)
	}
	if err == nil && c.keep {
		c.keepAttrs(dst, fi)
	}
	return err
}

func (c *copier) copyData(in, out *os.File, src, dst string) error {
	ii, err := in.Stat()
	if err != nil {
		return named(src, err)
	}
	oi, err := out.Stat()
	if err != nil {
		return named(c.shown(dst), err)
	}
	if os.SameFile(ii, oi) {
		return errSameFile(src, dst)
	}
	if oi.Mode().IsRegular() {
		if err := out.Truncate(0); err != nil {
			return named(c.shown(dst), err)
		}
	}
	_, err = io.Copy(out, ctxReader{c.s.ctx, in})
	if err == nil {
		return nil
	}
	var pe *os.PathError
	if errors.As(err, &pe) && pe.Op == "read" {
		return named(src, err)
	}
	return named(c.shown(dst), err)
}

// keepAttrs gives dst, a finished copy of fi, its modification time and mode.
func (c *copier) keepAttrs(dst string, fi os.FileInfo) {
	path := c.s.path(dst)
	err := os.Chtimes(path, time.Time{}, fi.ModTime())
	now, serr := os.Lstat(path)
	if serr == nil {
		if mode := keptMode(fi, now); mode != now.Mode() {
			serr = os.Chmod(path, mode)
		}
	}
	if err == nil {
		err = serr
	}
	if err != nil {
		c.warn(named(c.shown(dst), err))
	}
}

// keptMode returns the mode for now, the copy of was. A copy that belongs to
// someone else must not run with their rights, so it loses the set-user-ID and
// set-group-ID bits.
func keptMode(was, now os.FileInfo) os.FileMode {
	a, aok := was.Sys().(*syscall.Stat_t)
	b, bok := now.Sys().(*syscall.Stat_t)
	if aok && bok && a.Uid == b.Uid && a.Gid == b.Gid {
		return was.Mode()
	}
	return was.Mode() &^ (fs.ModeSetuid | fs.ModeSetgid)
}

// tempName returns a name next to path that nothing else will have.
func tempName(path string) string {
	dir, _ := splitName(path)
	return joinName(dir, fmt.Sprintf(".smsh-%016x", rand.Uint64()))
}

// rename is rename(2). os.Rename refuses to replace an empty directory, and
// does so before it finds out that the other name is on another volume.
func rename(from, to string) error {
	for {
		if err := syscall.Rename(from, to); err != syscall.EINTR {
			return err
		}
	}
}

func biMv(s *Shell, sio *IO, args []string) int {
	type mvOpts struct {
		Force bool `getopt:"-f overwrite without complaint"`
	}
	opts := &mvOpts{}
	rest, ok := parseFlags("mv", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) < 2 {
		return errf(sio, "mv", "usage: mv [-f] source... dest")
	}
	dest := rest[len(rest)-1]
	srcs := rest[:len(rest)-1]
	destInfo, derr := os.Stat(s.path(dest))
	destIsDir := derr == nil && destInfo.IsDir()
	if len(srcs) > 1 && !destIsDir {
		return errf(sio, "mv", "%s: not a directory", dest)
	}
	status := 0
	for _, src := range srcs {
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		target := dest
		if destIsDir && !s.otherSpelling(src, dest) {
			target = targetIn(dest, src)
		}
		// The system would move the directory that "link/" leads to, out of
		// where it belongs. Here it is the link, as it is for rm.
		if name, ok := s.linkToDir(src); ok {
			src = name
		}
		err := rename(s.path(src), s.path(target))
		if err == syscall.EXDEV {
			err = s.moveAcross(src, target, func(err error) {
				errf(sio, "mv", "mode or time not kept: %v", err)
			})
		} else if err != nil {
			err = named(src, err)
		}
		if interrupted(err) {
			return statusInterrupted
		}
		if err != nil {
			status = errf(sio, "mv", "%v", err)
		}
	}
	return status
}

// sameEntry reports whether two paths are of the same name in the same directory,
// and not just of the same file, which can have several names.
func (s *Shell) sameEntry(a, b string) bool {
	same := func(a, b string, stat func(string) (os.FileInfo, error)) bool {
		fa, ea := stat(s.path(a))
		fb, eb := stat(s.path(b))
		return ea == nil && eb == nil && os.SameFile(fa, fb)
	}
	dirA, nameA := splitName(a)
	dirB, nameB := splitName(b)
	return strings.EqualFold(nameA, nameB) && same(joinName(dirA, nameA), joinName(dirB, nameB), os.Lstat) &&
		same(dirA, dirB, os.Stat)
}

// otherSpelling reports whether dst is the directory src, with capital letters in
// other places. On most volumes of Apple's systems those are the same name.
func (s *Shell) otherSpelling(src, dst string) bool {
	_, from := splitName(src)
	_, to := splitName(dst)
	return from != to && s.sameEntry(src, dst)
}

// linkToDir takes the slashes off a name like "link/", in which link is a
// symbolic link to a directory, and reports whether it is one.
func (s *Shell) linkToDir(path string) (string, bool) {
	name := strings.TrimRight(path, "/")
	if name == path || name == "" {
		return path, false
	}
	li, err := os.Lstat(s.path(name))
	if err != nil || li.Mode()&fs.ModeSymlink == 0 {
		return path, false
	}
	fi, err := os.Stat(s.path(name))
	return name, err == nil && fi.IsDir()
}

// moveAcross does what rename does, for a dst on another volume: it copies src
// to a temporary name next to dst, puts that in place when it is complete, and
// only then removes src. Until then an error or an interrupt leaves both as
// they were. warn is told, once, if the copy could not get the mode or time.
func (s *Shell) moveAcross(src, dst string, warn func(error)) error {
	fi, err := os.Lstat(s.path(src))
	if err != nil {
		return named(src, err)
	}
	if err := s.canMove(src, dst, fi); err != nil {
		return err
	}
	warned := false
	c := &copier{
		s: s, recursive: true, keep: true, top: fi,
		tmp: tempName(dst), dst: dst,
		failed: func(err error) error { return err },
		warn: func(err error) {
			if !warned {
				warn(err)
			}
			warned = true
		},
	}
	err = c.copy(src, c.tmp, true)
	if err == nil {
		err = s.ctx.Err()
	}
	if err == nil {
		if err = rename(s.path(c.tmp), s.path(dst)); err != nil {
			err = named(dst, err)
		}
	}
	if err != nil {
		if derr := s.discard(s.path(c.tmp)); derr != nil {
			return fmt.Errorf("%w (%s is left over: %s)", err, c.tmp, pathErr(derr))
		}
		return err
	}
	if fi.IsDir() {
		err = s.removeAll(s.path(src))
	} else {
		err = os.Remove(s.path(src))
	}
	if err != nil && !interrupted(err) {
		return fmt.Errorf("%s: copied, but not completely removed: %s", src, pathErr(err))
	}
	return err
}

// canMove finds what rename would refuse before anything is copied: fi, which
// is src, may be unfit to move, or to replace what dst is.
func (s *Shell) canMove(src, dst string, fi os.FileInfo) error {
	switch filepath.Base(src) {
	case ".", "..", "/":
		return named(src, syscall.EINVAL)
	}
	// Of "link/" the directory would be copied, but the link removed.
	if strings.HasSuffix(src, "/") {
		li, err := os.Lstat(s.path(strings.TrimRight(src, "/")))
		if err != nil || !li.IsDir() {
			return named(src, syscall.ENOTDIR)
		}
	}
	if fi.IsDir() {
		if err := checkOutside(fi, s.path(dst)); err == errIntoItself {
			return fmt.Errorf("%s: cannot move a directory into itself", src)
		} else if err != nil {
			return named(dst, err)
		}
	}
	old, err := os.Lstat(s.path(dst))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return named(dst, err)
	case os.SameFile(fi, old):
		// One volume can be mounted in two places.
		return errSameFile(src, dst)
	case fi.IsDir() && !old.IsDir():
		return named(dst, syscall.ENOTDIR)
	case !fi.IsDir() && old.IsDir():
		return named(dst, syscall.EISDIR)
	case old.IsDir():
		ents, err := os.ReadDir(s.path(dst))
		if err != nil {
			return named(dst, err)
		}
		if len(ents) > 0 {
			return named(dst, syscall.ENOTEMPTY)
		}
	}
	return nil
}

// discard removes an unfinished copy. It does so after an interrupt too, but a
// second one stops it, as with an EXIT trap.
func (s *Shell) discard(path string) error {
	defer s.begin(context.WithoutCancel(s.base))()
	// Directories that are finished may have a mode that keeps their
	// contents from being removed.
	filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o700)
		}
		return s.ctx.Err()
	})
	return s.removeAll(path)
}

func biRm(s *Shell, sio *IO, args []string) int {
	type rmOpts struct {
		Recursive bool `getopt:"-r remove directories recursively"`
		RecAlias  bool `getopt:"-R remove directories recursively"`
		Force     bool `getopt:"-f ignore missing files, never prompt"`
	}
	opts := &rmOpts{}
	rest, ok := parseFlags("rm", opts, args, sio)
	if !ok {
		return 2
	}
	recursive := opts.Recursive || opts.RecAlias
	if len(rest) == 0 && !opts.Force {
		return errf(sio, "rm", "missing operand")
	}
	status := 0
	for _, p := range rest {
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		// With -f it is no failure if there is nothing to remove. All others are.
		missing := func(err error) bool {
			return opts.Force && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR))
		}
		fi, err := os.Lstat(s.path(p))
		if err != nil {
			if !missing(err) {
				status = errf(sio, "rm", "%s: %v", p, pathErr(err))
			}
			continue
		}
		if fi.IsDir() {
			if !recursive {
				status = errf(sio, "rm", "%s: is a directory", p)
				continue
			}
			err = s.removeAll(s.path(p))
		} else {
			err = os.Remove(s.path(p))
		}
		if err != nil && !missing(err) {
			status = errf(sio, "rm", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

// removeAll is os.RemoveAll, except that an interrupt stops it.
func (s *Shell) removeAll(path string) error {
	// Not filepath.Split, which makes "." of "link/..".
	path = strings.TrimRight(path, "/")
	dir, name := ".", path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		dir, name = path[:i+1], path[i+1:]
	}
	if name == "" || name == "." || name == ".." {
		return &os.PathError{Op: "remove", Path: path, Err: syscall.EINVAL}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return s.removeTree(root, name)
}

// removeTree removes name, and all below it, from dir. The names are looked up
// in the open directory, so that a directory swapped for a symbolic link in
// the meantime does not lead out of it.
func (s *Shell) removeTree(dir *os.Root, name string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	err := dir.Remove(name)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if fi, serr := dir.Lstat(name); serr != nil || !fi.IsDir() {
		return err
	}
	sub, err := dir.OpenRoot(name)
	if err != nil {
		return err
	}
	defer sub.Close()
	ents, first := fs.ReadDir(sub.FS(), ".")
	for _, e := range ents {
		if err := s.removeTree(sub, e.Name()); err != nil && (first == nil || interrupted(err)) {
			first = err
		}
		if interrupted(first) {
			return first
		}
	}
	if err := dir.Remove(name); err == nil || first == nil {
		return err
	}
	return first
}

func biMkdir(s *Shell, sio *IO, args []string) int {
	type mkdirOpts struct {
		Parents bool `getopt:"-p create parent directories as needed"`
	}
	opts := &mkdirOpts{}
	rest, ok := parseFlags("mkdir", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "mkdir", "missing operand")
	}
	status := 0
	for _, p := range rest {
		var err error
		if opts.Parents {
			err = os.MkdirAll(s.path(p), 0777)
		} else {
			err = os.Mkdir(s.path(p), 0777)
		}
		if err != nil {
			status = errf(sio, "mkdir", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biRmdir(s *Shell, sio *IO, args []string) int {
	args, ok := parseFlags("rmdir", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	if len(args) == 0 {
		return errf(sio, "rmdir", "missing operand")
	}
	status := 0
	for _, p := range args {
		fi, err := os.Lstat(s.path(p))
		_, link := s.linkToDir(p) // the system may remove where "link/" leads
		if err == nil && !fi.IsDir() || link {
			status = errf(sio, "rmdir", "%s: not a directory", p)
			continue
		}
		if err := os.Remove(s.path(p)); err != nil {
			status = errf(sio, "rmdir", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biTouch(s *Shell, sio *IO, args []string) int {
	type touchOpts struct {
		NoCreate bool `getopt:"-c do not create missing files"`
	}
	opts := &touchOpts{}
	rest, ok := parseFlags("touch", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) == 0 {
		return errf(sio, "touch", "missing operand")
	}
	status := 0
	for _, p := range rest {
		if _, err := os.Stat(s.path(p)); err != nil {
			if opts.NoCreate {
				continue
			}
			f, cerr := os.OpenFile(s.path(p), os.O_WRONLY|os.O_CREATE, 0666)
			if cerr != nil {
				status = errf(sio, "touch", "%s: %v", p, pathErr(cerr))
				continue
			}
			f.Close()
			continue
		}
		now := time.Now()
		if err := os.Chtimes(s.path(p), now, now); err != nil {
			status = errf(sio, "touch", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biLn(s *Shell, sio *IO, args []string) int {
	type lnOpts struct {
		Symbolic bool `getopt:"-s create a symbolic link"`
		Force    bool `getopt:"-f remove existing destination"`
	}
	opts := &lnOpts{}
	rest, ok := parseFlags("ln", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) != 2 {
		return errf(sio, "ln", "usage: ln [-sf] target linkname")
	}
	target, link := rest[0], rest[1]
	if fi, err := os.Stat(s.path(link)); err == nil && fi.IsDir() {
		link = filepath.Join(link, filepath.Base(target))
	}
	create := func(link string) error {
		if opts.Symbolic {
			return os.Symlink(target, s.path(link))
		}
		return os.Link(s.path(target), s.path(link))
	}
	err := create(link)
	if opts.Force && errors.Is(err, fs.ErrExist) {
		err = s.replaceByLink(target, link, opts.Symbolic, create)
	}
	if err != nil {
		return errf(sio, "ln", "%v", pathErr(err))
	}
	return 0
}

// replaceByLink has create make a link to target under another name, and gives it
// the name link only then, so that what has that name is not lost if it fails.
func (s *Shell) replaceByLink(target, link string, symbolic bool, create func(string) error) error {
	if symbolic && !filepath.IsAbs(target) {
		dir, _ := splitName(link)
		target = joinName(dir, target) // where it leads
	}
	if fi, err := os.Lstat(s.path(link)); err == nil && fi.IsDir() {
		return named(link, syscall.EISDIR)
	}
	if s.sameEntry(target, link) {
		return fmt.Errorf("%s: a file cannot be replaced by a link to itself", link)
	}
	tmp := tempName(link)
	if err := create(tmp); err != nil {
		return err
	}
	// Two names of one file stay as they are, and so tmp may still be there.
	defer os.Remove(s.path(tmp))
	return rename(s.path(tmp), s.path(link))
}

func biChmod(s *Shell, sio *IO, args []string) int {
	args, ok := parseFlags("chmod", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	if len(args) < 2 {
		return errf(sio, "chmod", "usage: chmod octal-mode file...")
	}
	mode, err := strconv.ParseUint(args[0], 8, 32)
	if err != nil {
		return errf(sio, "chmod", "%s: invalid octal mode", args[0])
	}
	status := 0
	for _, p := range args[1:] {
		if err := os.Chmod(s.path(p), os.FileMode(mode)); err != nil {
			status = errf(sio, "chmod", "%s: %v", p, pathErr(err))
		}
	}
	return status
}

func biUmask(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		old := syscall.Umask(0)
		syscall.Umask(old)
		fmt.Fprintf(sio.out, "%04o\n", old)
		return 0
	}
	n, err := strconv.ParseUint(args[0], 8, 32)
	if err != nil {
		return errf(sio, "umask", "%s: invalid octal mask", args[0])
	}
	syscall.Umask(int(n))
	return 0
}
