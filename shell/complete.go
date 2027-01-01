package shell

import (
	"io"
	"io/fs"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// A Completion says how the word before the cursor can go on.
type Completion struct {
	// Insert is the text to put in at the cursor: as much as all Names have in
	// common, quoted as needed. After the only name it ends the word, with a
	// blank, or a slash if the name is that of a directory. It is empty if
	// there is nothing to add.
	Insert string

	// Names are all the names that the word can become, sorted and as they
	// are, without quotes or the directories before them. Those of directories
	// end with a slash. If there are several and Insert is empty, a host will
	// want to show them.
	Names []string
}

// Complete completes the last word of line, which is what the user has typed
// up to the cursor. Depending on where it is, the word is the name of a command,
// a file or a variable.
//
// Nothing in line is run. A word with a $( ) in it, or anything else that would
// have to be run to know what it stands for, has no completion. Like all
// methods but Interrupt, Complete must not be called while a command runs.
func (s *Shell) Complete(line string) Completion {
	return s.complete(line, 0)
}

// Complete is like that of Shell, for the next line to Feed. It takes the lines
// of an unfinished command into account.
func (r *LineREPL) Complete(line string) Completion {
	return r.sh.Complete(r.acc + line)
}

func (s *Shell) complete(src string, depth int) Completion {
	at, ok := findCursor(src)
	if !ok || depth > 100 {
		return Completion{}
	}
	raw := at.word
	_, value, assigns := splitAssign(raw)
	assigns = assigns && at.command == ""
	if assigns {
		raw = value
	}
	if raw == "~" {
		return Completion{Insert: "/", Names: []string{"~/"}}
	}
	w := s.typed(raw)
	switch {
	case !w.known:
		return Completion{}
	case w.inner:
		return s.complete(w.text, depth+1)
	case w.variable:
		return s.completeVariable(w)
	case at.redirected || assigns:
		return s.completeFile(w, false, assigns, false)
	case at.command == "" && !strings.Contains(w.text, "/"):
		return s.commandNames(w.text).completion(w.text, w.quote)
	}
	command := at.command
	if words := strings.Fields(s.aliases[command]); len(words) > 0 {
		command = words[0]
	}
	switch command {
	case "alias", "unalias":
		if !strings.Contains(raw, "=") {
			return withPrefix(s.aliases, w.text).completion(w.text, w.quote)
		}
	case "addfolder":
		return s.completeFolder(w, at.before)
	case "cd":
		return s.completeFile(w, true, false, true)
	case "rmdir":
		return s.completeFile(w, true, false, false)
	case "command", "xargs":
		if !at.arguments && !strings.Contains(w.text, "/") {
			return s.commandNames(w.text).completion(w.text, w.quote)
		}
	case "man":
		if !strings.Contains(w.text, "/") {
			return manNames(w.text).completion(w.text, w.quote)
		}
	case "type", "help":
		return s.commandNames(w.text).completion(w.text, w.quote)
	case "export", "local", "read", "readonly", "typeset", "unset":
		if !strings.Contains(w.text, "=") {
			return withPrefix(s.vars, w.text).completion(w.text, w.quote)
		}
	}
	return s.completeFile(w, false, false, false)
}

// cursor is the place at the end of a text.
type cursor struct {
	word       string   // the one that ends there, as it is written, or ""
	command    string   // whose argument it is, or "" if it is a command itself
	arguments  bool     // the command has some already, other than options
	redirected bool     // it is the file of a redirection
	before     []string // the arguments and options that the command has already
}

// findCursor finds out where the end of src is. It reports false if there is
// nothing to complete: in a comment or a here document.
func findCursor(src string) (at cursor, ok bool) {
	l := newLexer(src)
	first := func() { at = cursor{} } // a command comes next
	for {
		end := l.pos
		tok := l.next()
		if tok.kind == tEOF {
			// Only blanks are left, or a comment.
			return at, !strings.Contains(src[end:], "#")
		}
		if tok.kind == tWord && l.pos == len(src) {
			at.word = tok.val
			return at, l.lastHd == nil
		}
		switch tok.kind {
		case tNewline:
			if l.incomplete {
				return at, false // in a here document
			}
			first()
		case tOp:
			if redirOps[tok.val] {
				at.redirected = true
			} else {
				first()
			}
		case tWord:
			l.lastHd = nil
			_, _, assigns := splitAssign(tok.val)
			switch {
			case at.redirected:
				at.redirected = false
			case at.command != "":
				at.arguments = at.arguments || !strings.HasPrefix(tok.val, "-")
				at.before = append(at.before, tok.val)
			case !assigns && !beforeCommand[tok.val]:
				at.command = tok.val
			}
		}
	}
}

// beforeCommand are the words that a command can follow.
var beforeCommand = map[string]bool{
	"!": true, "{": true, "if": true, "then": true, "elif": true, "else": true,
	"while": true, "until": true, "do": true,
}

// typedWord is what a word that may not be finished stands for.
type typedWord struct {
	known    bool
	text     string
	quote    byte // the one still open: ' or ", or $ for $'
	variable bool // text is the start of a variable's name, after a $
	brace    bool // or after a ${
	inner    bool // text is the start of the commands in a $( ) or ` `
}

// typed finds out what the word raw stands for, as far as that can be done
// without running anything.
func (s *Shell) typed(raw string) typedWord {
	var unknown typedWord
	var text []byte
	inDQ := false
	i := 0
	if strings.HasPrefix(raw, "~") {
		e := &expander{s: s, mode: modeSingle}
		if i = e.tilde(raw); i == 0 || i == len(raw) {
			return unknown // of ~name only the shell knows where it ends
		}
		text = e.lit
	}
	for i < len(raw) {
		c := raw[i]
		switch {
		case c == '\\':
			if i+1 == len(raw) {
				return unknown
			}
			i += 2
			if n := raw[i-1]; n != '\n' {
				if inDQ && strings.IndexByte("$`\"\\", n) < 0 {
					text = append(text, c)
				}
				text = append(text, n)
			}
		case c == '"':
			inDQ = !inDQ
			i++
		case c == '\'' && !inDQ:
			quoted, _, closed := strings.Cut(raw[i+1:], "'")
			text = append(text, quoted...)
			if !closed {
				return typedWord{known: true, text: string(text), quote: '\''}
			}
			i += len(quoted) + 2
		case c == '`':
			l := &lexer{src: raw, pos: i}
			if l.scanBackquote(); !l.incomplete {
				return unknown
			}
			return typedWord{known: true, inner: true, text: raw[i+1:]}
		case c == '$':
			val, n, last := s.typedDollar(raw[i:], inDQ)
			if last.known {
				if !last.variable && !last.inner {
					last.text = string(text) + last.text
				}
				return last
			}
			if n == 0 {
				return unknown
			}
			text = append(text, val...)
			i += n
		default:
			text = append(text, c)
			i++
		}
	}
	w := typedWord{known: true, text: string(text)}
	if inDQ {
		w.quote = '"'
	}
	return w
}

// typedDollar returns the value of what starts with the $ at the start of raw,
// and its length, which is 0 if the value is not known. If the word ends in the
// middle of it, last is the end of the word instead.
func (s *Shell) typedDollar(raw string, inDQ bool) (val string, n int, last typedWord) {
	if raw == "$" {
		return "", 0, typedWord{known: true, variable: true}
	}
	l := &lexer{src: raw}
	switch c := raw[1]; {
	case c == '\'' && !inDQ:
		val, _ = ansiQuoted(raw[2:])
		if l.scanUnquotedDollar(); !l.incomplete {
			return val, l.pos, last
		}
		// After a \ that is not itself after one, more is needed.
		slashes := len(raw) - len(strings.TrimRight(raw, `\`))
		last = typedWord{known: slashes%2 == 0, text: val, quote: '$'}
	case c == '(':
		l.scanDollar(inDQ)
		arithmetic := strings.HasPrefix(raw, "$((")
		last = typedWord{known: l.incomplete && !arithmetic, inner: true, text: raw[2:]}
	case c == '{':
		if l.scanDollar(inDQ); l.incomplete {
			name := raw[2:]
			last = typedWord{known: name == "" || validName(name), variable: true, brace: true, text: name}
			break
		}
		if name := raw[2 : l.pos-1]; validName(name) {
			val, _ = s.getVar(name)
			n = l.pos
		}
	case isNameChar(c, 0):
		n = 2
		for n < len(raw) && isNameChar(raw[n], 1) {
			n++
		}
		if n == len(raw) {
			return "", 0, typedWord{known: true, variable: true, text: raw[1:]}
		}
		val, _ = s.getVar(raw[1:n])
	case c == '@' || c == '*':
	case '0' <= c && c <= '9' || strings.IndexByte("?$#!-", c) >= 0:
		val, _ = s.specialVar(raw[1:2])
		n = 2
	default:
		val, n = "$", 1
	}
	return val, n, last
}

// choices are the names that a word can become, with what to add after each if
// it is the only one: a slash for a directory.
type choices map[string]string

// completion returns the completion of a word of which the last part, typed, is
// the start of all choices, with the quote that is open there.
func (c choices) completion(typed string, quote byte) Completion {
	var names []string
	for name := range c {
		names = append(names, name)
	}
	if len(names) == 0 {
		return Completion{}
	}
	slices.Sort(names)
	// They are sorted: what the first and the last share is in all of them.
	first, last := names[0], names[len(names)-1]
	n := 0
	for n < len(first) && n < len(last) && first[n] == last[n] {
		n++
	}
	for n < len(first) && n > len(typed) && !utf8.RuneStart(first[n]) {
		n--
	}
	insert := quoteTyped(first[len(typed):max(n, len(typed))], quote)
	if len(names) == 1 {
		switch {
		case c[first] == "/":
			insert += "/" // and the quote stays open for what is in it
		case quote == '"':
			insert += `" `
		case quote != 0:
			insert += "' "
		default:
			insert += " "
		}
	}
	for i, name := range names {
		if c[name] == "/" {
			names[i] += "/"
		}
	}
	return Completion{Insert: insert, Names: names}
}

// quoteTyped quotes text to follow what is typed, where quote is open.
func quoteTyped(text string, quote byte) string {
	special := " '\"\\$`*?[](){};&|<>~#" // without quotes
	open, end := "$'", "'"               // to write a control character
	switch quote {
	case '"':
		special = "$`\"\\"
		open, end = `"$'`, `'"`
	case '\'':
		special = "" // but for the ' itself
		open, end = "'$'", "''"
	case '$':
		special = `'\`
		open, end = "", ""
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		c, n := utf8.DecodeRuneInString(text[i:])
		switch {
		case c < ' ' || c == 0x7f || c == utf8.RuneError && n == 1:
			b.WriteString(open)
			switch c {
			case '\n':
				b.WriteString(`\n`)
			case '\t':
				b.WriteString(`\t`)
			default:
				const digits = "0123456789abcdef"
				b.WriteString(`\x`)
				b.WriteByte(digits[text[i]>>4])
				b.WriteByte(digits[text[i]&15])
			}
			b.WriteString(end)
		case c == '\'' && quote == '\'':
			b.WriteString(`'\''`)
		case strings.ContainsRune(special, c):
			b.WriteByte('\\')
			b.WriteRune(c)
		default:
			b.WriteString(text[i : i+n])
		}
		i += n
	}
	return b.String()
}

// withPrefix are the keys of m that start with prefix.
func withPrefix[V any](m map[string]V, prefix string) choices {
	c := choices{}
	for name := range m {
		if strings.HasPrefix(name, prefix) {
			c[name] = ""
		}
	}
	return c
}

func (s *Shell) completeVariable(w typedWord) Completion {
	found := withPrefix(s.vars, w.text)
	done := found.completion(w.text, 0)
	if len(found) != 1 {
		return done
	}
	name := done.Names[0]
	done.Insert = name[len(w.text):]
	if w.brace {
		done.Insert += "}"
	} else if fi, err := os.Stat(s.path(s.vars[name])); err == nil && fi.IsDir() {
		done.Insert += "/" // more is likely to follow, as after $HOME
	}
	return done
}

// commandNames are the aliases, functions, builtins and scripts whose names
// start with prefix.
func (s *Shell) commandNames(prefix string) choices {
	c := withPrefix(s.aliases, prefix)
	maps.Copy(c, withPrefix(s.funcs, prefix))
	maps.Copy(c, withPrefix(builtinTab, prefix))
	for _, dir := range s.scriptDirs() {
		entries, _ := os.ReadDir(s.path(dir))
		for _, e := range entries {
			name := typedForm(e.Name())
			if s.ctx.Err() == nil && strings.HasPrefix(name, prefix) && s.isScript(dir+e.Name()) {
				c[name] = ""
			}
		}
	}
	return c
}

// isScript reports whether the file name is a script for this shell. It looks
// at the first line only, and there at the start.
func (s *Shell) isScript(name string) bool {
	if fi, err := os.Stat(s.path(name)); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	f, err := s.open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 256)
	n, _ := io.ReadFull(f, head)
	text, ok := strings.CutPrefix(string(head[:n]), "#!")
	return ok && forShell(text)
}

// completeFile completes the name of a file, or only of a directory. In an
// assignment, as in PATH=/bin:/usr/bin, a colon starts a new name. With forCd
// ".." is where cd would go.
func (s *Shell) completeFile(w typedWord, dirs, assigns, forCd bool) Completion {
	path := w.text
	if assigns {
		path = path[strings.LastIndexByte(path, ':')+1:]
	}
	slash := strings.LastIndexByte(path, '/') + 1
	dir, typed := path[:slash], typedForm(path[slash:])
	if typed == ".." {
		return Completion{Insert: "/", Names: []string{"../"}}
	}
	if dir == "" {
		dir = "."
	}
	at := s.path(dir)
	if forCd {
		if path, err := s.logicalPath(dir); err == nil {
			at = path
		}
	}
	entries, _ := os.ReadDir(at)
	c := choices{}
	for _, e := range entries {
		name := typedForm(e.Name())
		if !strings.HasPrefix(name, typed) || name[0] == '.' && typed == "" {
			continue
		}
		isDir := e.IsDir()
		if e.Type() == fs.ModeSymlink {
			fi, err := os.Stat(joinName(at, e.Name()))
			isDir = err == nil && fi.IsDir()
		}
		if isDir {
			c[name] = "/"
		} else if !dirs {
			c[name] = ""
		}
	}
	return c.completion(typed, w.quote)
}

// typedForm returns a file name as a keyboard writes it. Apps for iOS and macOS
// store an é as an e and an accent, which is not what is typed. The file system
// there takes both for the same name; others do not.
func typedForm(name string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return norm.NFC.String(name)
	}
	return name
}
