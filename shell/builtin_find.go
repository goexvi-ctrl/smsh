package shell

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func init() {
	reg("find", "list the files below a directory that pass some tests", biFind)
}

// biFind is find without the actions that run commands or delete files; xargs
// does those. Where the systems differ:
//
//   - Without a path it searches ".", as GNU find does.
//   - Symbolic links are not followed, except that "link/" is the directory,
//     and the file of -newer can be a link to the one that is meant.
//   - -size with a letter compares the size in bytes, as on macOS: "-size -1M"
//     finds what is smaller than a megabyte. GNU find rounds up to megabytes
//     first, so that only empty files are less than one.
//   - The names in a directory are sorted. Elsewhere they come in any order.
func biFind(s *Shell, sio *IO, args []string) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	n := 0
	for n < len(args) && !startsFindExpr(args[n]) {
		n++
	}
	paths := args[:n]
	if n == 0 {
		paths = []string{"."}
	}
	out := &textOut{sio: sio, cmd: "find"}
	p := &findParser{s: s, out: out, args: args[n:], max: math.MaxInt, now: time.Now()}
	expr, err := p.parse()
	if err != nil {
		return errf(sio, "find", "%v", err)
	}
	f := &finder{s: s, out: out, expr: expr, min: p.min, max: p.max, needInfo: p.needInfo}
	for _, path := range paths {
		f.walk(path)
		if s.ctx.Err() != nil {
			return statusInterrupted
		}
		if out.err != nil {
			break
		}
	}
	return out.finish(f.status)
}

func startsFindExpr(arg string) bool {
	return strings.HasPrefix(arg, "-") || arg == "!" || arg == "(" || arg == ")"
}

// A foundFile is what the expression is applied to.
type foundFile struct {
	path  string
	name  string      // the last part of path
	typ   fs.FileMode // the type bits only
	info  fs.FileInfo // or nil, if no test needs it
	prune bool        // set by -prune: do not go into this directory
}

// A findExpr is an expression, or a part of one.
type findExpr func(*foundFile) bool

// A finder walks the trees of one find command.
type finder struct {
	s        *Shell
	out      *textOut
	expr     findExpr
	min, max int  // the depths at which expr applies
	needInfo bool // expr looks at more than the name and the type
	status   int
}

func (f *finder) failed(path string, err error) {
	f.status = errf(f.out.sio, "find", "%s: %s", path, pathErr(err))
}

// findLevel is a directory that the walk is in.
type findLevel struct {
	path string
	todo []fs.DirEntry
}

// walk goes through the tree at path, each directory before what is in it.
// The directories it is in are on a stack of its own, because the depth of a
// tree is not up to us.
func (f *finder) walk(path string) {
	if f.s.ctx.Err() != nil {
		return
	}
	info, err := os.Lstat(f.s.path(path))
	if err != nil {
		f.failed(path, err)
		return
	}
	top := &foundFile{path: path, name: findName(path), typ: info.Mode().Type(), info: info}
	if !f.visit(top, 0) {
		return
	}
	stack := []findLevel{f.enter(path)}
	for len(stack) > 0 && f.out.err == nil && f.s.ctx.Err() == nil {
		depth := len(stack)
		dir := &stack[depth-1]
		if len(dir.todo) == 0 {
			*dir = findLevel{} // the array of the stack would keep it
			stack = stack[:depth-1]
			continue
		}
		e := dir.todo[0]
		dir.todo = dir.todo[1:]
		file := &foundFile{path: joinName(dir.path, e.Name()), name: e.Name(), typ: e.Type()}
		if f.needInfo {
			if file.info, err = e.Info(); err != nil {
				f.failed(file.path, err)
				continue
			}
		}
		if f.visit(file, depth) {
			stack = append(stack, f.enter(file.path))
		}
	}
}

// visit applies the expression to file, and reports whether to go into it.
func (f *finder) visit(file *foundFile, depth int) bool {
	if depth >= f.min {
		f.expr(file)
	}
	return file.typ == fs.ModeDir && !file.prune && depth < f.max && f.out.err == nil
}

// enter reads the directory path. If that fails half way, what was read counts.
func (f *finder) enter(path string) findLevel {
	entries, err := os.ReadDir(f.s.path(path)) // sorted by name
	if err != nil {
		f.failed(path, err)
	}
	return findLevel{path, entries}
}

// findName returns the last part of path, which for "/" is the "/".
func findName(path string) string {
	if _, name := splitName(path); name != "" {
		return name
	}
	return "/"
}

// A findParser turns the arguments after the paths into an expression.
type findParser struct {
	s        *Shell
	out      *textOut
	args     []string // what is left of them
	now      time.Time
	parens   int // how many are open
	min, max int
	needInfo bool
	acts     bool // there is a -print or -print0
}

func (p *findParser) parse() (findExpr, error) {
	if len(p.args) == 0 {
		return p.print("\n"), nil
	}
	expr, err := p.or()
	if err != nil {
		return nil, err
	}
	if len(p.args) > 0 {
		return nil, errors.New("): there is no ( before it") // or would go on
	}
	if !p.acts {
		return allOf([]findExpr{expr, p.print("\n")}), nil
	}
	return expr, nil
}

// accept takes the next argument if it is one of words.
func (p *findParser) accept(words ...string) bool {
	for _, w := range words {
		if len(p.args) > 0 && p.args[0] == w {
			p.args = p.args[1:]
			return true
		}
	}
	return false
}

// or parses "a -o b", in which -a, written or not, binds tighter.
func (p *findParser) or() (findExpr, error) {
	var parts []findExpr
	for {
		part, err := p.and()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
		if !p.accept("-o", "-or") {
			break
		}
	}
	return anyOf(parts), nil
}

func (p *findParser) and() (findExpr, error) {
	var parts []findExpr
	for {
		part, err := p.not()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
		if p.accept("-a", "-and") {
			continue
		}
		if len(p.args) == 0 || p.args[0] == "-o" || p.args[0] == "-or" || p.args[0] == ")" {
			return allOf(parts), nil
		}
	}
}

func (p *findParser) not() (findExpr, error) {
	negate := false
	for p.accept("!", "-not") {
		negate = !negate
	}
	expr, err := p.primary()
	if err != nil || !negate {
		return expr, err
	}
	return func(f *foundFile) bool { return !expr(f) }, nil
}

func allOf(parts []findExpr) findExpr {
	if len(parts) == 1 {
		return parts[0]
	}
	return func(f *foundFile) bool {
		for _, part := range parts {
			if !part(f) {
				return false
			}
		}
		return true
	}
}

func anyOf(parts []findExpr) findExpr {
	if len(parts) == 1 {
		return parts[0]
	}
	return func(f *foundFile) bool {
		for _, part := range parts {
			if part(f) {
				return true
			}
		}
		return false
	}
}

func always(*foundFile) bool { return true }

func (p *findParser) primary() (findExpr, error) {
	if len(p.args) == 0 {
		return nil, errors.New("an expression is missing at the end")
	}
	name := p.args[0]
	p.args = p.args[1:]
	switch name {
	case "(":
		return p.group()
	case ")", "-o", "-or", "-a", "-and":
		return nil, fmt.Errorf("%s: an expression is missing before it", name)
	case "-print":
		p.acts = true
		return p.print("\n"), nil
	case "-print0":
		p.acts = true
		return p.print("\x00"), nil
	case "-prune":
		return func(f *foundFile) bool { f.prune = true; return true }, nil
	case "-exec", "-execdir", "-ok", "-delete":
		return nil, fmt.Errorf(`%s: not supported; use "find ... -print0 | xargs -0 cmd"`, name)
	case "-name", "-iname", "-path", "-type", "-size", "-mtime", "-newer", "-maxdepth", "-mindepth":
	default:
		if !startsFindExpr(name) {
			return nil, fmt.Errorf("%s: a path must come before the expression", name)
		}
		return nil, fmt.Errorf("%s: unknown test or action", name)
	}

	if len(p.args) == 0 {
		return nil, fmt.Errorf("%s: an argument is missing", name)
	}
	arg := p.args[0]
	p.args = p.args[1:]
	expr, err := p.test(name, arg)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %s", name, arg, pathErr(err))
	}
	return expr, nil
}

// group parses what follows a "(".
func (p *findParser) group() (findExpr, error) {
	// The parser would overflow the stack, which ends the program.
	if p.parens++; p.parens > maxDepth {
		return nil, errors.New("(: nested too deeply")
	}
	expr, err := p.or()
	if err != nil {
		return nil, err
	}
	if !p.accept(")") {
		return nil, errors.New("(: the ) is missing")
	}
	p.parens--
	return expr, nil
}

func (p *findParser) print(end string) findExpr {
	return func(f *foundFile) bool {
		io.WriteString(p.out, f.path+end)
		return true
	}
}

// findTypes are the letters of -type.
var findTypes = map[string]fs.FileMode{
	"f": 0,
	"d": fs.ModeDir,
	"l": fs.ModeSymlink,
	"p": fs.ModeNamedPipe,
	"s": fs.ModeSocket,
	"b": fs.ModeDevice,
	"c": fs.ModeDevice | fs.ModeCharDevice,
}

// findClass matches the part of a pattern that names a class, or something else
// that our matcher would take for a list of characters.
var findClass = regexp.MustCompile(`\[[^]]*(\[:[^]]*:\]|\[\.[^]]*\.\]|\[=[^]]*=\])`)

// test returns the test, or the limit of the depth, called name.
func (p *findParser) test(name, arg string) (findExpr, error) {
	switch name {
	case "-name", "-iname", "-path":
		if m := findClass.FindStringSubmatch(arg); m != nil && sedClass(m[1]) == "" {
			return nil, fmt.Errorf("%s is not supported", m[1])
		}
		return findMatch(name, arg), nil
	case "-type":
		typ, ok := findTypes[arg]
		if !ok {
			return nil, errors.New("the type must be one of f d l p s b c")
		}
		return func(f *foundFile) bool { return f.typ == typ }, nil
	case "-size":
		p.needInfo = true
		return findSize(arg)
	case "-mtime":
		p.needInfo = true
		fits, err := findNumber(arg, 1)
		if err != nil {
			return nil, err
		}
		return func(f *foundFile) bool {
			return fits(int64(p.now.Sub(f.info.ModTime()) / (24 * time.Hour)))
		}, nil
	case "-newer":
		p.needInfo = true
		ref, err := os.Stat(p.s.path(arg))
		if err != nil {
			return nil, err
		}
		return func(f *foundFile) bool { return f.info.ModTime().After(ref.ModTime()) }, nil
	}
	depth, err := strconv.ParseUint(arg, 10, 31)
	if err != nil {
		return nil, errBadNumber
	}
	if name == "-maxdepth" {
		p.max = int(depth)
	} else {
		p.min = int(depth)
	}
	return always, nil
}

// findMatch returns the test for a pattern, in which, unlike in one that the
// shell expands, * and ? match a leading dot and a slash.
func findMatch(test, pat string) findExpr {
	if test == "-iname" {
		pat = strings.ReplaceAll(strings.ToLower(pat), "[:upper:]", "[:lower:]")
	}
	runes := textRunes(pat)
	return func(f *foundFile) bool {
		s := f.name
		switch test {
		case "-iname":
			s = strings.ToLower(s)
		case "-path":
			s = f.path
		}
		return matchRunes(runes, textRunes(s))
	}
}

// findSize returns the test for a size in blocks of 512 bytes, a part of one
// counting as a whole, or, with a letter after the number, in bytes.
func findSize(arg string) (findExpr, error) {
	units := map[byte]int64{'c': 1, 'k': 1 << 10, 'M': 1 << 20, 'G': 1 << 30}
	if arg != "" {
		if unit, ok := units[arg[len(arg)-1]]; ok {
			fits, err := findNumber(arg[:len(arg)-1], unit)
			return func(f *foundFile) bool { return fits(f.info.Size()) }, err
		}
	}
	fits, err := findNumber(arg, 1)
	return func(f *foundFile) bool {
		blocks := f.info.Size() / 512
		if f.info.Size()%512 > 0 {
			blocks++
		}
		return fits(blocks)
	}, err
}

var (
	errBadNumber = errors.New("not a number that can be used here")
	errTooLarge  = errors.New("the number is too large")
)

// findNumber returns the comparison that arg stands for: with "+N" more than N
// units, with "-N" less, and with "N" just as many.
func findNumber(arg string, unit int64) (func(int64) bool, error) {
	digits := strings.TrimLeft(arg, "+-")
	n, err := strconv.ParseUint(digits, 10, 63)
	if errors.Is(err, strconv.ErrRange) || int64(n) > math.MaxInt64/unit {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, errBadNumber
	}
	want := int64(n) * unit
	switch arg[:len(arg)-len(digits)] {
	case "":
		return func(v int64) bool { return v == want }, nil
	case "+":
		return func(v int64) bool { return v > want }, nil
	case "-":
		return func(v int64) bool { return v < want }, nil
	}
	return nil, errBadNumber
}
