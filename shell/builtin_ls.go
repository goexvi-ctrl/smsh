package shell

import (
	"bufio"
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// biLs is ls. Where the systems differ, or this one does from both:
//
//   - -a leaves out "." and "..", as -A does elsewhere: a loop over the names
//     should not have to skip them.
//   - -1 does not turn off -l, as POSIX and GNU have it.
//   - With -R each directory has a header, the first and only one too. On macOS
//     the first has none, and scripts could not tell where its files are.
//   - Names go out as they are, even to a terminal, for "ls | while read". But
//     on a terminal, and only there, a cloud follows that of a file which is
//     not downloaded.
//   - A link named as an operand is followed, unless there is -l, -d or -F, so
//     that -t and -S go by the file it leads to, as on macOS.
func biLs(s *Shell, sio *IO, args []string) int {
	type lsOpts struct {
		All       bool `getopt:"-a include entries whose names begin with a dot"`
		Long      bool `getopt:"-l use a long listing format"`
		Dir       bool `getopt:"-d list directories themselves, not their contents"`
		One       bool `getopt:"-1 list one name to a line (always so)"`
		Time      bool `getopt:"-t sort by time, newest first"`
		Size      bool `getopt:"-S sort by size, largest first"`
		Reverse   bool `getopt:"-r reverse the order"`
		Human     bool `getopt:"-h with -l, print sizes such as 1.5K and 12M"`
		Recursive bool `getopt:"-R list the directories below too"`
		Classify  bool `getopt:"-F mark directories with /, links @, programs *, FIFOs |, sockets ="`
	}
	opts := &lsOpts{}
	rest, ok := parseFlags("ls", opts, args, sio)
	if !ok {
		return 2
	}
	out := &textOut{sio: sio, cmd: "ls"}
	l := &lister{
		s:         s,
		out:       out,
		w:         bufio.NewWriterSize(out, 32*1024),
		all:       opts.All,
		long:      opts.Long,
		human:     opts.Human,
		classify:  opts.Classify,
		recursive: opts.Recursive,
		reverse:   opts.Reverse,
	}
	if s.term != nil && s.term.Is(rawWriter(sio.out)) {
		l.cloud = lsCloud
		if t, ok := s.term.(CloudSigner); ok {
			l.cloud = t.CloudSign()
		}
	}
	// The last of -t and -S counts. None of the options takes a value, so all
	// letters before the operands are options.
	letters := strings.Join(args[:len(args)-len(rest)], "")
	if i := strings.LastIndexAny(letters, "tS"); i >= 0 {
		l.key = letters[i]
	}
	if len(rest) == 0 {
		rest = []string{"."}
	}
	l.operands(rest, opts.Dir)
	l.w.Flush()
	if s.ctx.Err() != nil {
		return statusInterrupted
	}
	return out.finish(l.status)
}

// lister is one run of ls.
type lister struct {
	s   *Shell
	out *textOut
	w   *bufio.Writer // to out, which keeps the error

	all, long, human, classify, recursive, reverse bool

	cloud string // the sign for what is not downloaded, if it is to be shown

	key     byte // 't' or 'S', or 0 to sort by name
	printed bool // a header needs a blank line before it
	status  int
}

// lsCloud is the sign for a file that is not downloaded. It is the character as
// text, which takes one column, and not as an emoji, which takes two.
const lsCloud = "\u2601"

// notDownloaded is dataless, but for a test.
var notDownloaded = dataless

// lsFile is one line of the output.
type lsFile struct {
	name string      // as it is printed
	path string      // the same, or with the directory before it
	typ  fs.FileMode // the type bits only
	info fs.FileInfo // or nil, if only the name and type are needed
}

// stopped reports that nothing more is to be read or printed.
func (l *lister) stopped() bool {
	return l.out.err != nil || l.s.ctx.Err() != nil
}

func (l *lister) failed(path string, err error) {
	l.w.Flush() // the message belongs after what was listed before it
	l.status = errf(l.out.sio, "ls", "%s: %s", path, pathErr(err))
}

// operands lists what the names stand for: first the files, then what is in
// the directories. With dirs, those are listed like files.
func (l *lister) operands(names []string, dirs bool) {
	stat := os.Stat
	if l.long || l.classify || dirs {
		stat = os.Lstat
	}
	var files, todo []lsFile
	for _, name := range names {
		if l.stopped() {
			return
		}
		info, err := stat(l.s.path(name))
		if err != nil {
			// A symbolic link that leads nowhere is there all the same.
			info, err = os.Lstat(l.s.path(name))
		}
		if err != nil {
			l.failed(name, err)
			continue
		}
		file := lsFile{name, name, info.Mode().Type(), info}
		if file.typ == fs.ModeDir && !dirs {
			todo = append(todo, file)
		} else {
			files = append(files, file)
		}
	}
	l.sort(files)
	l.print(files)

	// The directories still to be listed are on a stack of its own, the next
	// one last, because the depth of a tree is not up to us.
	l.sort(todo)
	header := l.recursive || len(names) > 1
	paths := pushDirs(nil, todo)
	for len(paths) > 0 && !l.stopped() {
		path := paths[len(paths)-1]
		paths = paths[:len(paths)-1]
		files := l.directory(path, header)
		if l.recursive {
			paths = pushDirs(paths, files)
		}
		l.w.Flush() // the next one may take a while
	}
}

// pushDirs puts the directories among files on the stack, the first on top.
func pushDirs(stack []string, files []lsFile) []string {
	for _, f := range slices.Backward(files) {
		if f.typ == fs.ModeDir {
			stack = append(stack, f.path)
		}
	}
	return stack
}

// directory lists what is in the directory path, and returns it. If reading
// fails half way, what was read counts.
func (l *lister) directory(path string, header bool) []lsFile {
	entries, err := os.ReadDir(l.s.path(path))
	if err != nil {
		l.failed(path, err)
		if len(entries) == 0 {
			return nil
		}
	}
	files := make([]lsFile, 0, len(entries))
	for _, e := range entries {
		if !l.all && strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if l.stopped() {
			return nil
		}
		file := lsFile{name: e.Name(), path: joinName(path, e.Name()), typ: e.Type()}
		// Only the mode tells a program from another file.
		if l.long || l.key != 0 || l.classify && file.typ == 0 {
			if file.info, err = e.Info(); err != nil {
				l.failed(file.path, err) // it may have been deleted just now
				continue
			}
			file.typ = file.info.Mode().Type()
		} else if l.cloud != "" {
			file.info, _ = e.Info() // without it there is just no cloud
		}
		files = append(files, file)
	}
	l.sort(files)
	if header {
		if l.printed {
			fmt.Fprintln(l.w)
		}
		fmt.Fprintf(l.w, "%s:\n", path)
		l.printed = true
	}
	l.print(files)
	return files
}

// sort sorts files by the key, and those that are equal in it by name.
func (l *lister) sort(files []lsFile) {
	slices.SortStableFunc(files, func(a, b lsFile) int {
		order := 0
		switch l.key {
		case 't':
			order = b.info.ModTime().Compare(a.info.ModTime())
		case 'S':
			order = cmp.Compare(b.info.Size(), a.info.Size())
		}
		if order == 0 {
			order = strings.Compare(a.name, b.name)
		}
		if l.reverse {
			return -order
		}
		return order
	})
}

func (l *lister) print(files []lsFile) {
	for _, f := range files {
		if l.stopped() {
			return
		}
		line := f.name
		if l.classify {
			line += lsMark(f)
		}
		if l.long {
			if f.typ == fs.ModeSymlink {
				target, err := os.Readlink(l.s.path(f.path))
				if err != nil {
					l.failed(f.path, err)
					continue
				}
				line += " -> " + target
			}
			size := strconv.FormatInt(f.info.Size(), 10)
			if l.human {
				size = humanSize(f.info.Size())
			}
			line = fmt.Sprintf("%s %8s %s %s", lsMode(f.info.Mode()), size, lsTime(f.info.ModTime(), time.Now()), line)
		}
		if l.cloud != "" && f.info != nil && notDownloaded(f.info) {
			line += " " + l.cloud
		}
		l.w.WriteString(line)
		l.w.WriteByte('\n')
		l.printed = true
	}
}

// lsMode writes a mode as ls has it. That of Go puts all it knows in front of
// the permissions: "Lrwxr-xr-x" for a link, "dtrwxrwxrwx" for /tmp.
func lsMode(m fs.FileMode) string {
	kind := byte('-')
	switch m.Type() {
	case fs.ModeDir:
		kind = 'd'
	case fs.ModeSymlink:
		kind = 'l'
	case fs.ModeNamedPipe:
		kind = 'p'
	case fs.ModeSocket:
		kind = 's'
	case fs.ModeDevice:
		kind = 'b'
	case fs.ModeDevice | fs.ModeCharDevice:
		kind = 'c'
	}
	b := []byte(m.Perm().String())
	b[0] = kind
	for _, special := range []struct {
		bit   fs.FileMode
		at    int
		x, no byte // with permission to execute, and without
	}{{fs.ModeSetuid, 3, 's', 'S'}, {fs.ModeSetgid, 6, 's', 'S'}, {fs.ModeSticky, 9, 't', 'T'}} {
		switch {
		case m&special.bit == 0:
		case b[special.at] == 'x':
			b[special.at] = special.x
		default:
			b[special.at] = special.no
		}
	}
	return string(b)
}

// lsMark returns what -F puts after the name of f.
func lsMark(f lsFile) string {
	switch f.typ {
	case fs.ModeDir:
		return "/"
	case fs.ModeSymlink:
		return "@"
	case fs.ModeNamedPipe:
		return "|"
	case fs.ModeSocket:
		return "="
	case 0:
		if f.info.Mode()&0o111 != 0 {
			return "*"
		}
	}
	return ""
}

// lsTime writes the time t of a file as POSIX has it: with the time of day if
// it is in the last six months, and otherwise, or in the future, with the year.
func lsTime(t, now time.Time) string {
	const halfYear = 31556952 / 2 * time.Second // of the Gregorian calendar
	if t.After(now) || t.Before(now.Add(-halfYear)) {
		return t.Format("Jan _2  2006")
	}
	return t.Format("Jan _2 15:04")
}
