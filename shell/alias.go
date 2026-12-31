package shell

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func init() {
	reg("alias", "define or list short names for commands", biAlias)
	reg("unalias", "remove aliases", biUnalias)
}

// As in other shells, an alias is replaced by its text while a command is
// read, and so can stand for any part of one. A script is parsed as a whole
// here, but should see its own aliases from the next line on: runList parses
// what is left of it again when they have changed.

// maxAliases is how many aliases are replaced in one script. A few that each
// stand for two of the next could otherwise come to more text than there is
// memory.
const maxAliases = 10000

var errAliases = errors.New("too many aliases")

// parse is parseScript with the aliases of s.
func (s *Shell) parse(src string) (*List, error) {
	return parseWith(src, s.aliases, 0)
}

// parseWith parses src, which follows as many lines as above.
func parseWith(src string, aliases map[string]string, above int) (*List, error) {
	p := newParser(src)
	p.aliases = aliases
	p.l.above = above
	list, err := p.parseProgram()
	if p.replaced > maxAliases {
		err = errAliases
	}
	if err != nil {
		return nil, err
	}
	list.src, list.above = src, above
	return list, nil
}

// parseRest parses again what follows the command ao of l.
func (s *Shell) parseRest(l *List, ao *AndOr) (*List, error) {
	at := len(l.src) - ao.rest
	list, err := parseWith(l.src[at:], s.aliases, l.above+strings.Count(l.src[:at], "\n"))
	if err == ErrIncomplete {
		err = errors.New("syntax error: unexpected end of file")
	}
	return list, err
}

// An aliasText is the text of an alias in the source being parsed.
type aliasText struct {
	name string
	end  int // how much source follows it

	// blank says that it ends with a blank. Then the next word can be an alias
	// too, as in "s ll" with s='command '.
	blank bool
}

// leaveAliases drops the texts that end before the current token.
func (p *parser) leaveAliases() {
	p.eligible = false
	left := len(p.l.src) - p.l.pos // after the token
	p.texts = slices.DeleteFunc(p.texts, func(t aliasText) bool {
		if left >= t.end {
			return false
		}
		p.eligible = p.eligible || t.blank
		return true
	})
}

// inAlias reports whether the place that left bytes of source follow is in the
// text of the alias called name, or of any if name is empty.
func (p *parser) inAlias(name string, left int) bool {
	return slices.ContainsFunc(p.texts, func(t aliasText) bool {
		return left > t.end && (name == "" || name == t.name)
	})
}

// expandAliases replaces the current word, if it is an alias, by the text of
// that, and so on with the first word of the text. It reports whether the
// current token is another one now.
func (p *parser) expandAliases() (expanded bool) {
	for p.tok.kind == tWord && p.expandAlias() {
		expanded = true
	}
	return expanded
}

func (p *parser) expandAlias() bool {
	name, l := p.tok.val, p.l
	value, ok := p.aliases[name]
	if !ok || reservedWord[name] {
		return false
	}
	rest := l.src[l.pos:]
	if p.inAlias(name, len(rest)+len(name)) {
		return false // as in ls='ls -F'
	}
	if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "(") {
		return false // it is the name of a function, defined here
	}
	if p.replaced++; p.replaced > maxAliases {
		return false
	}
	blank := strings.HasSuffix(value, " ") || strings.HasSuffix(value, "\t")
	p.texts = append(p.texts, aliasText{name, len(rest), blank})
	l.above += strings.Count(l.src[:l.pos], "\n") - strings.Count(value, "\n")
	// The blank keeps the text apart from what follows, such as a >.
	l.src, l.pos = value+" "+rest, 0
	p.next()
	return true
}

var reservedWord = map[string]bool{
	"!": true, "{": true, "}": true, "case": true, "do": true, "done": true,
	"elif": true, "else": true, "esac": true, "fi": true, "for": true,
	"function": true, "if": true, "then": true, "until": true, "while": true,
}

// checkAlias returns what is wrong with name as that of an alias, or "".
func checkAlias(name string) string {
	switch {
	case name == "" || name[0] == '#' || strings.ContainsAny(name, " \t\r\n|&;<>()$`\\\"'=/"):
		return "not a valid name"
	case reservedWord[name]:
		return "a word of the shell language cannot be an alias"
	}
	return ""
}

// aliasLine returns the command that defines the alias name, or "" if there is
// none.
func (s *Shell) aliasLine(name string) string {
	value, ok := s.aliases[name]
	if !ok {
		return ""
	}
	return "alias " + name + "=" + quoteVal(value)
}

func biAlias(s *Shell, sio *IO, args []string) int {
	type aliasOpts struct {
		Print bool `getopt:"-p print each alias as the command that defines it"`
	}
	opts := &aliasOpts{}
	rest, ok := parseFlags("alias", opts, args, sio)
	if !ok {
		return 2
	}
	print := func(name string) {
		line := s.aliasLine(name)
		if !opts.Print {
			line = strings.TrimPrefix(line, "alias ")
		}
		fmt.Fprintln(sio.out, line)
	}
	if len(rest) == 0 {
		var names []string
		for name := range s.aliases {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			print(name)
		}
		return 0
	}
	status := 0
	for _, arg := range rest {
		name, value, defines := strings.Cut(arg, "=")
		if !defines {
			if _, ok := s.aliases[name]; ok {
				print(name)
			} else {
				status = errf(sio, "alias", "%s: not found", name)
			}
			continue
		}
		if wrong := checkAlias(name); wrong != "" {
			status = errf(sio, "alias", "%q: %s", name, wrong)
			continue
		}
		if old, ok := s.aliases[name]; !ok || old != value {
			s.aliases[name] = value
			s.aliasChanges++
		}
	}
	return status
}

func biUnalias(s *Shell, sio *IO, args []string) int {
	type unaliasOpts struct {
		All bool `getopt:"-a remove all aliases"`
	}
	opts := &unaliasOpts{}
	names, ok := parseFlags("unalias", opts, args, sio)
	if !ok {
		return 2
	}
	if len(names) == 0 && !opts.All {
		errf(sio, "unalias", "usage: unalias name ... or unalias -a")
		return 2
	}
	s.aliasChanges++
	if opts.All {
		clear(s.aliases)
		return 0
	}
	status := 0
	for _, name := range names {
		if _, ok := s.aliases[name]; !ok {
			status = errf(sio, "unalias", "%s: not found", name)
		}
		delete(s.aliases, name)
	}
	return status
}
