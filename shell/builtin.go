package shell

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	getopt "github.com/pborman/getopt/v2"
	"github.com/pborman/options"
)

type builtinFn func(s *Shell, sio *IO, args []string) int

type builtinCmd struct {
	name string
	desc string
	fn   builtinFn
}

var builtinTab = map[string]*builtinCmd{}

func reg(name, desc string, fn builtinFn) {
	builtinTab[name] = &builtinCmd{name, desc, fn}
}

// parseFlags parses args for a builtin using github.com/pborman/options.
// opts is a pointer to an options struct with getopt tags. On error it
// prints usage to sio.err and returns ok=false.
func parseFlags(name string, opts interface{}, args []string, sio *IO) ([]string, bool) {
	set := getopt.New()
	if err := options.RegisterSet(name, opts, set); err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", name, err)
		return nil, false
	}
	if err := set.Getopt(append([]string{name}, args...), nil); err != nil {
		fmt.Fprintf(sio.err, "%s: %v\n", name, err)
		set.PrintUsage(sio.err)
		return nil, false
	}
	return set.Args(), true
}

func errf(sio *IO, name, format string, args ...interface{}) int {
	fmt.Fprintf(sio.err, "%s: %s\n", name, fmt.Sprintf(format, args...))
	return 1
}

func init() {
	reg("true", "return success", func(s *Shell, sio *IO, args []string) int { return 0 })
	reg(":", "null command", func(s *Shell, sio *IO, args []string) int { return 0 })
	reg("false", "return failure", func(s *Shell, sio *IO, args []string) int { return 1 })

	reg("echo", "write arguments to standard output", biEcho)
	reg("printf", "print formatted output", biPrintf)
	reg("exit", "exit the shell", biExit)
	reg("return", "return from a function or sourced script", biReturn)
	reg("break", "exit a for/while/until loop", biBreak)
	reg("continue", "continue the next loop iteration", biContinue)
	reg("shift", "shift positional parameters", biShift)
	reg("set", "set shell options or positional parameters", biSet)
	reg("export", "export variables to the environment", biExport)
	reg("readonly", "mark variables read-only (accepted, not enforced)", biExport)
	reg("unset", "unset variables or functions", biUnset)
	reg("local", "declare function-local variables", biLocal)
	reg("typeset", "declare function-local variables", biLocal)
	reg("read", "read a line into variables", biRead)
	reg("eval", "evaluate arguments as a command", biEval)
	reg("source", "run a script in the current shell", biSource)
	reg(".", "run a script in the current shell", biSource)
	reg("test", "evaluate a conditional expression", biTest)
	reg("[", "evaluate a conditional expression", biBracket)
	reg("type", "describe a command name", biType)
	reg("command", "run a builtin or a script, bypassing functions", biCommand)
	reg("exec", "apply redirections to the shell (no external exec)", biExec)
	reg("trap", "set the EXIT trap", biTrap)
	reg("wait", "wait for background commands", biWait)
	reg("umask", "set the file creation mask", biUmask)
	reg("getopts", "parse positional parameters as options", biGetopts)
	reg("help", "list builtin commands", biHelp)
}

func biEcho(s *Shell, sio *IO, args []string) int {
	newline, escapes := true, false
	for len(args) > 0 {
		switch args[0] {
		case "-n":
			newline = false
		case "-e":
			escapes = true
		case "-E":
			escapes = false
		case "-ne", "-en":
			newline = false
			escapes = true
		default:
			goto done
		}
		args = args[1:]
	}
done:
	out := strings.Join(args, " ")
	stop := false
	if escapes {
		out, stop = expandEscapes(out, false)
	}
	if newline && !stop {
		out += "\n"
	}
	return printed(sio, "echo", out)
}

// expandEscapes processes backslash escapes for echo -e and, with plain, for
// printf %b, where an octal number need not begin with a 0.
// The bool result is true if \c was seen (suppress further output).
func expandEscapes(s string, plain bool) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		text, n, stop := unescape(s[i:], true, plain)
		if stop {
			return b.String(), true
		}
		b.WriteString(text)
		i += n
	}
	return b.String(), false
}

// unescape expands the escape that s begins with, and returns its length too.
// One it does not know stays as it is. stop is true for \c.
//
// Octal numbers are written in two ways: with zero, as \0 and up to three
// digits more, and with plain, as one to three digits. In the format of printf
// \0101 is \010 and a 1, but for %b it is an A.
func unescape(s string, zero, plain bool) (text string, n int, stop bool) {
	if len(s) < 2 {
		return s, len(s), false
	}
	c := s[1]
	if i := strings.IndexByte(`abefnrtv\`, c); i >= 0 {
		return "\a\b\x1b\f\n\r\t\v\\"[i : i+1], 2, false
	}
	switch {
	case c == 'c':
		return "", 2, true
	case c == 'x':
		v, n := 0, 2
		for n < len(s) && n < 4 && isHex(s[n]) {
			v = v*16 + hexVal(s[n])
			n++
		}
		if n > 2 {
			return string([]byte{byte(v)}), n, false
		}
	case c == '0' || plain && '1' <= c && c <= '7':
		end := 4
		if zero && c == '0' {
			end = 5
		}
		v, n := 0, 1
		for n < len(s) && n < end && '0' <= s[n] && s[n] <= '7' {
			v = v*8 + int(s[n]-'0')
			n++
		}
		return string([]byte{byte(v)}), n, false
	}
	return s[:2], 2, false
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}

func biPrintf(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, "printf", "usage: printf format [arguments...]")
	}
	if args[0] == "--" && len(args) > 1 {
		args = args[1:]
	}
	format := args[0]
	args = args[1:]
	out := &textOut{sio: sio, cmd: "printf"}
	status := 0
	for out.err == nil {
		used, text, bad, stop := formatOnce(format, args)
		for _, err := range bad {
			status = errf(sio, "printf", "%v", err)
		}
		io.WriteString(out, text)
		if stop || used == 0 || used >= len(args) {
			break
		}
		args = args[used:]
	}
	return out.finish(status)
}

// The numbers that printf takes, as in C.
var (
	wholeNumber = regexp.MustCompile(`^[-+]?(?:0[xX][0-9a-fA-F]+|0[0-7]*|[1-9][0-9]*)`)
	realNumber  = regexp.MustCompile(`^[-+]?(?:` +
		`0[xX](?:[0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)(?:[pP][-+]?[0-9]+)?|` +
		`(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][-+]?[0-9]+)?|` +
		`(?i:infinity|inf|nan))`)
)

// numberIn returns the number that arg starts with, by the pattern re, or "0"
// if there is none, and an error if that is not all of arg. An empty argument
// is 0, and one that starts with a quotation mark the code of the character
// after it.
func numberIn(arg string, re *regexp.Regexp) (string, error) {
	text := strings.TrimSpace(arg)
	if text == "" {
		return "0", nil
	}
	if text[0] == '\'' || text[0] == '"' {
		r, size := utf8.DecodeRuneInString(text[1:])
		if r == utf8.RuneError && size == 1 {
			r = rune(text[1])
		}
		if size > 0 && 1+size == len(text) {
			return strconv.Itoa(int(r)), nil
		}
	}
	num := re.FindString(text)
	var err error
	if num != text {
		what := "number"
		if re == wholeNumber {
			what = "whole number"
		}
		err = fmt.Errorf("%s: not a %s", arg, what)
	}
	if num == "" {
		num = "0"
	}
	return num, err
}

// parsed returns err, or if there is none what was wrong with the value of arg.
func parsed(arg string, err, valueErr error) error {
	if err == nil && valueErr != nil {
		err = fmt.Errorf("%s: number out of range", arg)
	}
	return err
}

// signed reads a number for %d. If it is too large, it is the largest one.
func signed(arg string) (int64, error) {
	num, err := numberIn(arg, wholeNumber)
	n, perr := strconv.ParseInt(num, 0, 64)
	return n, parsed(arg, err, perr)
}

// unsigned reads a number for %u, %o and %x, which print a negative one as the
// unsigned number with the same 64 bits.
func unsigned(arg string) (uint64, error) {
	num, err := numberIn(arg, wholeNumber)
	if num[0] == '-' {
		n, perr := strconv.ParseInt(num, 0, 64)
		return uint64(n), parsed(arg, err, perr)
	}
	n, perr := strconv.ParseUint(strings.TrimPrefix(num, "+"), 0, 64)
	return n, parsed(arg, err, perr)
}

// float reads a number for %f, %e and %g.
func float(arg string) (float64, error) {
	num, err := numberIn(arg, realNumber)
	if strings.ContainsAny(num, "xX") && !strings.ContainsAny(num, "pP") {
		num += "p0" // which Go wants
	}
	f, perr := strconv.ParseFloat(num, 64)
	return f, parsed(arg, err, perr)
}

// formatOnce applies the format once, returning how many args were consumed,
// and what was wrong with the numbers among them. stop is true after a \c,
// which ends the output.
func formatOnce(format string, args []string) (used int, text string, bad []error, stop bool) {
	var b strings.Builder
	ai := 0
	check := func(err error) {
		if err != nil {
			bad = append(bad, err)
		}
	}
	nextArg := func() string {
		if ai < len(args) {
			a := args[ai]
			ai++
			return a
		}
		return ""
	}
	i := 0
	for i < len(format) {
		c := format[i]
		if c == '\\' && i+1 < len(format) {
			seg, n, stop := unescape(format[i:], false, true)
			b.WriteString(seg)
			if stop {
				return ai, b.String(), bad, true
			}
			i += n
			continue
		}
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteByte('%')
			i += 2
			continue
		}
		// parse %[flags][width][.prec]conv
		j := i + 1
		for j < len(format) && strings.IndexByte("-+ 0#", format[j]) >= 0 {
			j++
		}
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
		}
		if j < len(format) && format[j] == '.' {
			j++
			for j < len(format) && format[j] >= '0' && format[j] <= '9' {
				j++
			}
		}
		if j >= len(format) {
			b.WriteByte('%')
			i++
			continue
		}
		spec := format[i : j+1]
		conv := format[j]
		arg := ""
		switch conv {
		case 'd', 'i', 'o', 'u', 'x', 'X', 'c', 's', 'b', 'e', 'E', 'f', 'g', 'G':
			arg = nextArg()
		}
		switch conv {
		case 'd', 'i':
			n, err := signed(arg)
			check(err)
			fmt.Fprintf(&b, spec[:len(spec)-1]+"d", n)
		case 'u':
			n, err := unsigned(arg)
			check(err)
			fmt.Fprintf(&b, spec[:len(spec)-1]+"d", n)
		case 'o', 'x', 'X':
			n, err := unsigned(arg)
			check(err)
			fmt.Fprintf(&b, spec, n)
		case 'e', 'E', 'f', 'g', 'G':
			f, err := float(arg)
			check(err)
			fmt.Fprintf(&b, spec, f)
		case 'c':
			if arg != "" {
				b.WriteByte(arg[0])
			}
		case 'b':
			seg, stop := expandEscapes(arg, true)
			b.WriteString(seg)
			if stop {
				return ai, b.String(), bad, true
			}
		case 's':
			fmt.Fprintf(&b, spec, arg)
		default:
			b.WriteString(spec)
		}
		i = j + 1
	}
	return ai, b.String(), bad, false
}

func biExit(s *Shell, sio *IO, args []string) int {
	code := s.status
	if s.trapStatus != nil {
		code = *s.trapStatus // "trap 'rm -f tmp; exit' EXIT" hides no failure
	}
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			code = n & 0xff
		}
	}
	panic(exitErr{code})
}

func biReturn(s *Shell, sio *IO, args []string) int {
	code := s.status
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil {
			code = n & 0xff
		}
	}
	panic(returnErr{code})
}

func biBreak(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
			n = v
		}
	}
	if s.loopDepth == 0 {
		return 0
	}
	s.status = 0
	panic(breakErr{min(n, s.loopDepth)})
}

func biContinue(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
			n = v
		}
	}
	if s.loopDepth == 0 {
		return 0
	}
	s.status = 0
	panic(continueErr{min(n, s.loopDepth)})
}

func biShift(s *Shell, sio *IO, args []string) int {
	n := 1
	if len(args) > 0 {
		v, err := strconv.Atoi(args[0])
		if err != nil || v < 0 {
			return errf(sio, "shift", "bad count %q", args[0])
		}
		n = v
	}
	if n > len(s.params) {
		return errf(sio, "shift", "shift count out of range")
	}
	s.params = s.params[n:]
	return 0
}

func biSet(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		names := make([]string, 0, len(s.vars))
		for n := range s.vars {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(sio.out, "%s=%s\n", n, quoteVal(s.vars[n]))
		}
		return 0
	}
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if len(a) >= 2 && (a[0] == '-' || a[0] == '+') {
			on := a[0] == '-'
			ok := true
			for _, c := range a[1:] {
				if c == 'o' {
					if i+1 == len(args) {
						s.listOptions(sio, on)
						continue
					}
					i++ // the name is the next argument, as in -euo pipefail
					if err := s.opts.Set(args[i], on); err != nil {
						errf(sio, "set", "%v", err)
						ok = false
					}
				} else if !s.opts.setLetter(c, on) {
					errf(sio, "set", "unknown option %q", a)
					ok = false
				}
			}
			if !ok {
				return 1
			}
			continue
		}
		break
	}
	if i < len(args) || (i > 0 && args[i-1] == "--") {
		s.params = append([]string(nil), args[i:]...)
	}
	return 0
}

// listOptions prints the options that have names: as a table for set -o, and
// for set +o as the commands that bring them back.
func (s *Shell) listOptions(sio *IO, table bool) {
	for _, n := range optionNames {
		on := *s.opts.flag(n.name)
		switch {
		case table && on:
			fmt.Fprintf(sio.out, "%-10s on\n", n.name)
		case table:
			fmt.Fprintf(sio.out, "%-10s off\n", n.name)
		case on:
			fmt.Fprintf(sio.out, "set -o %s\n", n.name)
		default:
			fmt.Fprintf(sio.out, "set +o %s\n", n.name)
		}
	}
}

func quoteVal(v string) string {
	if v == "" || strings.ContainsAny(v, " \t\n'\"\\$`*?[](){};&|<>~#") {
		return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
	}
	return v
}

func biExport(s *Shell, sio *IO, args []string) int {
	type exportOpts struct {
		Print bool `getopt:"-p print exported variables"`
	}
	opts := &exportOpts{}
	rest, ok := parseFlags("export", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Print || len(rest) == 0 {
		names := make([]string, 0)
		for n, on := range s.exported {
			if _, ok := s.vars[n]; ok && on {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(sio.out, "export %s=%s\n", n, quoteVal(s.vars[n]))
		}
		return 0
	}
	status := 0
	for _, a := range rest {
		name, val := a, ""
		hasVal := false
		if eq := strings.IndexByte(a, '='); eq >= 0 {
			name, val = a[:eq], a[eq+1:]
			hasVal = true
		}
		if !validName(name) {
			status = errf(sio, "export", "%q: not a valid name", name)
			continue
		}
		if hasVal {
			s.setVar(name, val)
		} else if _, ok := s.vars[name]; !ok {
			s.vars[name] = ""
		}
		s.exported[name] = true
	}
	return status
}

func biUnset(s *Shell, sio *IO, args []string) int {
	type unsetOpts struct {
		Var  bool `getopt:"-v unset variables"`
		Func bool `getopt:"-f unset functions"`
	}
	opts := &unsetOpts{}
	rest, ok := parseFlags("unset", opts, args, sio)
	if !ok {
		return 2
	}
	for _, name := range rest {
		if opts.Func {
			delete(s.funcs, name)
		} else {
			s.unsetVar(name)
			if !opts.Var {
				delete(s.funcs, name)
			}
		}
	}
	return 0
}

func biLocal(s *Shell, sio *IO, args []string) int {
	if len(s.frames) == 0 {
		return errf(sio, "local", "can only be used in a function")
	}
	fr := s.frames[len(s.frames)-1]
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue // ignore typeset flags
		}
		name, val := a, ""
		hasVal := false
		if eq := strings.IndexByte(a, '='); eq >= 0 {
			name, val = a[:eq], a[eq+1:]
			hasVal = true
		}
		if !validName(name) {
			return errf(sio, "local", "%q: not a valid name", name)
		}
		if _, saved := fr[name]; !saved {
			old, ok := s.vars[name]
			fr[name] = savedVar{old, ok, s.exported[name]}
		}
		if hasVal {
			s.setVar(name, val)
		} else {
			s.setVar(name, "")
		}
	}
	return 0
}

func biRead(s *Shell, sio *IO, args []string) int {
	type readOpts struct {
		Raw    bool   `getopt:"-r do not treat backslash specially"`
		Prompt string `getopt:"-p=PROMPT print PROMPT before reading"`
	}
	opts := &readOpts{}
	rest, ok := parseFlags("read", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Prompt != "" {
		fmt.Fprint(sio.err, opts.Prompt)
	}
	var line string
	var err error
	for {
		var part string
		part, err = readLine(sio.in)
		line += part
		slashes := len(part) - len(strings.TrimRight(part, "\\"))
		if !opts.Raw && slashes%2 == 1 && err == nil {
			line = line[:len(line)-1]
			continue
		}
		break
	}
	if len(rest) == 0 {
		rest = []string{"REPLY"}
	}
	fields := splitIFSN(line, s.ifs(), len(rest), !opts.Raw)
	for i, name := range rest {
		if !validName(name) {
			return errf(sio, "read", "%q: not a valid name", name)
		}
		if i < len(fields) {
			s.setVar(name, fields[i])
		} else {
			s.setVar(name, "")
		}
	}
	if err == io.EOF && line == "" {
		return 1
	}
	if err != nil && err != io.EOF {
		// Not 0, which would keep "while read x" going for ever.
		return readFailed(sio, "read", "", err)
	}
	return 0
}

// splitIFSN splits line into at most n fields for read. A field ends at blanks
// that are in ifs, with at most one other character of ifs among them. The last
// field is all that is left, without the blanks at its end, and if it has only one
// field, without what ends that. With escapes, a backslash is taken off, and
// makes the character after it an ordinary one.
func splitIFSN(line, ifs string, n int, escapes bool) []string {
	const (
		text = iota
		blank
		mark // another character of ifs
	)
	type char struct {
		s    string
		kind int
	}
	var chars []char
	for i := 0; i < len(line); {
		escaped := escapes && line[i] == '\\' && i+1 < len(line)
		if escaped {
			i++
		}
		_, size := utf8.DecodeRuneInString(line[i:])
		c := char{s: line[i : i+size]}
		if !escaped && strings.Contains(ifs, c.s) {
			c.kind = mark
			if strings.Contains(" \t\n", c.s) {
				c.kind = blank
			}
		}
		chars = append(chars, c)
		i += size
	}
	skip := func(i, kind int) int {
		for i < len(chars) && chars[i].kind == kind {
			i++
		}
		return i
	}
	// field returns where the field at i ends, and where the next one begins.
	field := func(i int) (end, next int) {
		end = skip(i, text)
		next = skip(end, blank)
		if next < len(chars) && chars[next].kind == mark {
			next = skip(next+1, blank)
		}
		return end, next
	}
	join := func(from, to int) string {
		var b strings.Builder
		for _, c := range chars[from:to] {
			b.WriteString(c.s)
		}
		return b.String()
	}
	var out []string
	at := skip(0, blank)
	for len(out) < n-1 && at < len(chars) {
		end, next := field(at)
		out = append(out, join(at, end))
		at = next
	}
	if at < len(chars) {
		end, next := field(at)
		if next < len(chars) {
			for end = len(chars); chars[end-1].kind == blank; end-- {
			}
		}
		out = append(out, join(at, end))
	}
	return out
}

func biEval(s *Shell, sio *IO, args []string) int {
	prog, err := s.parse(strings.Join(args, " "))
	if err != nil {
		return errf(sio, "eval", "%v", err)
	}
	if len(prog.AndOrs) == 0 {
		return 0 // not the status before it
	}
	if rerr := s.runList(prog, sio); rerr != nil {
		panic(rerr)
	}
	return s.status
}

func biSource(s *Shell, sio *IO, args []string) int {
	if len(args) == 0 {
		return errf(sio, ".", "filename argument required")
	}
	data, err := s.readFile(args[0])
	if interrupted(err) {
		return statusInterrupted
	}
	if err != nil {
		return errf(sio, ".", "%v", asTyped(err, args[0]))
	}
	prog, perr := s.parse(data)
	if perr != nil {
		return errf(sio, ".", "%s: %v", args[0], perr)
	}
	if len(prog.AndOrs) == 0 {
		return 0
	}
	oldParams := s.params
	if len(args) > 1 {
		s.params = args[1:]
	}
	rerr := s.runList(prog, sio)
	if len(args) > 1 {
		s.params = oldParams // otherwise a set or shift in the file stays
	}
	if rerr != nil {
		if re, ok := rerr.(returnErr); ok {
			return re.code
		}
		panic(rerr)
	}
	return s.status
}

func biType(s *Shell, sio *IO, args []string) int {
	status := 0
	for _, name := range args {
		value, alias := s.aliases[name]
		switch {
		case alias:
			fmt.Fprintf(sio.out, "%s is an alias for %s\n", name, quoteVal(value))
		case s.funcs[name] != nil:
			fmt.Fprintf(sio.out, "%s is a function\n", name)
		case builtinTab[name] != nil:
			fmt.Fprintf(sio.out, "%s is a shell builtin\n", name)
		case s.which(name) != "":
			fmt.Fprintf(sio.out, "%s is %s\n", name, s.which(name))
		default:
			fmt.Fprintf(sio.err, "%s: not found\n", name)
			status = 1
		}
	}
	return status
}

func biCommand(s *Shell, sio *IO, args []string) int {
	type cmdOpts struct {
		Verbose bool `getopt:"-v print a description of the command"`
	}
	opts := &cmdOpts{}
	rest, ok := parseFlags("command", opts, args, sio)
	if !ok {
		return 2
	}
	if opts.Verbose {
		status := 0
		for _, name := range rest {
			if where := cmp.Or(s.aliasLine(name), s.which(name)); where != "" {
				fmt.Fprintln(sio.out, where)
			} else {
				status = 1
			}
		}
		return status
	}
	if len(rest) == 0 {
		return 0
	}
	if builtinTab[rest[0]] != nil {
		return s.callBuiltin(rest[0], rest[1:], sio)
	}
	if err := s.runUnknown("command", rest[0], rest[1:], sio); err != nil {
		panic(err)
	}
	return s.status
}

func biExec(s *Shell, sio *IO, args []string) int {
	if len(args) > 0 {
		fmt.Fprintf(sio.err, "exec: %s: external command execution is disabled in this shell\n", args[0])
		return 127
	}
	if s.curBase != nil {
		*s.curBase = *sio.unwrapped()
	}
	return 0
}

func biTrap(s *Shell, sio *IO, args []string) int {
	if len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		if args[0] != "--" {
			// It is no command, and would replace the one that is set.
			errf(sio, "trap", "unknown option: %s", args[0])
			return 2
		}
		args = args[1:]
	}
	if len(args) == 0 {
		for _, sig := range slices.Sorted(maps.Keys(s.traps)) {
			fmt.Fprintf(sio.out, "trap -- %s %s\n", quoteVal(s.traps[sig]), sig)
		}
		return 0
	}
	action := args[0]
	for _, sig := range args[1:] {
		sig = strings.ToUpper(strings.TrimPrefix(sig, "SIG"))
		if sig == "0" {
			sig = "EXIT"
		}
		if action == "-" {
			delete(s.traps, sig)
		} else {
			s.traps[sig] = action
		}
	}
	return 0
}

func biWait(s *Shell, sio *IO, args []string) int {
	done := make(chan struct{})
	go func() {
		s.bgWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return 0
	case <-s.ctx.Done():
		return statusInterrupted
	}
}

func biHelp(s *Shell, sio *IO, args []string) int {
	names := make([]string, 0, len(builtinTab))
	for n := range builtinTab {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintln(sio.out, "smsh: a builtin-only shell (external commands are disabled)")
	for _, n := range names {
		fmt.Fprintf(sio.out, "  %-10s %s\n", n, builtinTab[n].desc)
	}
	return 0
}

func biGetopts(s *Shell, sio *IO, args []string) int {
	if len(args) < 2 {
		return errf(sio, "getopts", "usage: getopts optstring name [args...]")
	}
	optstring, name := args[0], args[1]
	params := s.params
	if len(args) > 2 {
		params = args[2:]
	}
	silent := strings.HasPrefix(optstring, ":")
	if silent {
		optstring = optstring[1:]
	}
	optind := 1
	if v, ok := s.getVar("OPTIND"); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			optind = n
		}
	}
	if optind != s.optIndex {
		s.optIndex = optind
		s.optSub = 0
	}
	setIndex := func() {
		sub := s.optSub // which setting OPTIND resets
		s.setVar("OPTIND", strconv.Itoa(s.optIndex))
		s.optSub = sub
	}
	done := func() int {
		setIndex()
		s.unsetVar("OPTARG")
		s.setVar(name, "?")
		return 1
	}
	if s.optIndex > len(params) {
		return done()
	}
	arg := params[s.optIndex-1]
	if s.optSub >= len(arg) {
		s.optSub = 0 // these are other arguments than last time
	}
	if s.optSub == 0 {
		if arg == "--" {
			s.optIndex++
			return done()
		}
		if len(arg) < 2 || arg[0] != '-' {
			return done()
		}
		s.optSub = 1
	}
	c := arg[s.optSub]
	s.optSub++
	if s.optSub >= len(arg) {
		s.optIndex++
		s.optSub = 0
	}
	idx := strings.IndexByte(optstring, c)
	if c == ':' || idx < 0 {
		if silent {
			s.setVar(name, "?")
			s.setVar("OPTARG", string(c))
		} else {
			s.setVar(name, "?")
			s.unsetVar("OPTARG")
			fmt.Fprintf(sio.err, "%s: illegal option -- %c\n", s.name0, c)
		}
		setIndex()
		return 0
	}
	if idx+1 < len(optstring) && optstring[idx+1] == ':' {
		// option takes an argument
		var optarg string
		if s.optSub != 0 {
			optarg = arg[s.optSub:]
			s.optIndex++
			s.optSub = 0
		} else if s.optIndex <= len(params) {
			optarg = params[s.optIndex-1]
			s.optIndex++
		} else {
			if silent {
				s.setVar(name, ":")
				s.setVar("OPTARG", string(c))
			} else {
				s.setVar(name, "?")
				fmt.Fprintf(sio.err, "%s: option requires an argument -- %c\n", s.name0, c)
			}
			setIndex()
			return 0
		}
		s.setVar("OPTARG", optarg)
	} else {
		s.unsetVar("OPTARG")
	}
	s.setVar(name, string(c))
	setIndex()
	return 0
}
