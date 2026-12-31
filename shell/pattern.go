package shell

import (
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// textRunes returns the characters of s. A byte that is not part of one is a
// character of its own, as in tr, so that no two are taken for the same.
func textRunes(s string) []rune {
	if utf8.ValidString(s) {
		return []rune(s)
	}
	var rs []rune
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		if c == utf8.RuneError && n == 1 {
			c = trByte + rune(s[i])
		}
		rs = append(rs, c)
		i += n
	}
	return rs
}

// runesText is the inverse of textRunes.
func runesText(rs []rune) string {
	b := make([]byte, 0, len(rs))
	for _, c := range rs {
		b = appendTr(b, c)
	}
	return string(b)
}

// matchPat matches s against a shell pattern. The pattern may contain
// backslash escapes (a backslash makes the next character literal),
// *, ?, and [...] character classes, in which [:alpha:] and the like are known.
func matchPat(pat, s string) bool {
	return matchRunes(textRunes(pat), textRunes(s))
}

func matchRunes(p, s []rune) bool {
	// Only the last * seen has to be tried with more: whatever an earlier one
	// could take as well, this one can.
	star := false
	var starP, starS []rune
	for {
		if len(p) > 0 && p[0] == '*' {
			p = p[1:]
			star, starP, starS = true, p, s
			continue
		}
		if len(p) == 0 && (len(s) == 0 || len(starP) == 0 && star) {
			return true
		}
		if rest, ok := matchOne(p, s); ok {
			p, s = rest, s[1:]
			continue
		}
		if !star || len(starS) == 0 {
			return false
		}
		starS = starS[1:]
		p, s = starP, starS
	}
}

// matchOne matches s[0] against the start of p, which is not a *, and returns
// what follows in p.
func matchOne(p, s []rune) (rest []rune, ok bool) {
	if len(p) == 0 || len(s) == 0 {
		return nil, false
	}
	switch p[0] {
	case '?':
		return p[1:], true
	case '[':
		if ok, rest, valid := matchClass(p, s); valid {
			return rest, ok
		}
	case '\\':
		if len(p) > 1 {
			p = p[1:]
		}
	}
	return p[1:], s[0] == p[0]
}

// matchClass matches s[0] against a [...] class at the start of p.
// Returns (matched, pattern after class, class was well-formed).
func matchClass(p, s []rune) (bool, []rune, bool) {
	i := 1
	neg := false
	if i < len(p) && (p[i] == '!' || p[i] == '^') {
		neg = true
		i++
	}
	// find closing ]; a ] right after [ or [! is literal
	start := i
	end := -1
	for j := i; j < len(p); j++ {
		if p[j] == ']' && j > start {
			end = j
			break
		}
		if n := len(classAt(p[j:])); n > 0 {
			j += n - 1
			continue
		}
		if p[j] == '\\' {
			j++
		}
	}
	if end < 0 {
		return false, nil, false
	}
	if len(s) == 0 {
		return false, nil, true
	}
	c := s[0]
	matched := false
	for j := start; j < end; {
		if class := classAt(p[j:]); class != nil {
			matched = matched || inClass(string(class), c)
			j += len(class)
			continue
		}
		r := p[j]
		if r == '\\' && j+1 < end {
			j++
			r = p[j]
		}
		if j+2 < end && p[j+1] == '-' {
			hi := p[j+2]
			if hi == '\\' && j+3 < end {
				j++
				hi = p[j+2]
			}
			if r <= c && c <= hi {
				matched = true
			}
			j += 3
			continue
		}
		if r == c {
			matched = true
		}
		j++
	}
	if neg {
		matched = !matched
	}
	return matched, p[end+1:], true
}

// classAt returns the [:name:] that p starts with, or nil.
func classAt(p []rune) []rune {
	if len(p) < 4 || p[0] != '[' || p[1] != ':' {
		return nil
	}
	for i := 2; i+1 < len(p); i++ {
		if p[i] == ':' && p[i+1] == ']' {
			return p[:i+2]
		}
		if p[i] < 'a' || p[i] > 'z' {
			break
		}
	}
	return nil
}

// inClass reports whether c is in a class such as [:alpha:], which are those
// of sedClass. A class with another name has no characters.
func inClass(class string, c rune) bool {
	switch class {
	case "[:alpha:]":
		return unicode.IsLetter(c)
	case "[:digit:]":
		return '0' <= c && c <= '9'
	case "[:alnum:]":
		return unicode.IsLetter(c) || '0' <= c && c <= '9'
	case "[:lower:]":
		return unicode.Is(unicode.Ll, c)
	case "[:upper:]":
		return unicode.Is(unicode.Lu, c)
	case "[:punct:]":
		return unicode.IsPunct(c) || strings.ContainsRune("$+<=>^`|~", c)
	case "[:graph:]":
		return unicode.IsGraphic(c) && !unicode.Is(unicode.Zs, c)
	case "[:print:]":
		return unicode.IsGraphic(c)
	case "[:blank:]":
		return c == ' ' || c == '\t'
	case "[:space:]":
		return '\t' <= c && c <= '\r' || unicode.Is(unicode.Z, c)
	case "[:cntrl:]":
		return unicode.Is(unicode.Cc, c)
	case "[:xdigit:]":
		return c < utf8.RuneSelf && isHex(byte(c))
	}
	return false
}

// prefixMatcher finds the longest match of a pattern at the start of a text.
// It follows all ways to match at the same time, so that it reads the text
// only once.
type prefixMatcher struct {
	pat       []rune
	now, next []int // where in pat the ways are
	seen      []int // for each place in pat, the last step that put it in next
	step      int
}

func newPrefixMatcher(pat string) *prefixMatcher {
	p := textRunes(pat)
	return &prefixMatcher{pat: p, seen: make([]int, len(p)+1)}
}

// add adds the place i to next, and as a * can match nothing, what is after it.
func (m *prefixMatcher) add(i int) {
	for m.seen[i] != m.step {
		m.seen[i] = m.step
		m.next = append(m.next, i)
		if i == len(m.pat) || m.pat[i] != '*' {
			return
		}
		i++
	}
}

// longest returns the length of the longest match at the start of s, or -1.
func (m *prefixMatcher) longest(s []rune) int {
	found := -1
	m.step++
	m.next = m.next[:0]
	m.add(0)
	for n := 0; ; n++ {
		m.now, m.next = m.next, m.now[:0]
		m.step++
		for _, i := range m.now {
			if i == len(m.pat) {
				found = n
			} else if m.pat[i] == '*' && i == len(m.pat)-1 {
				return len(s) // a * at the end takes all the rest
			}
		}
		if n == len(s) || len(m.now) == 0 {
			return found
		}
		for _, i := range m.now {
			if i == len(m.pat) {
				continue
			}
			if m.pat[i] == '*' {
				m.add(i)
			} else if rest, ok := matchOne(m.pat[i:], s[n:]); ok {
				m.add(len(m.pat) - len(rest))
			}
		}
	}
}

// replacePat replaces matches of pat in val, always the longest: with op "/"
// the first, with "//" all, with "/#" one at the start and with "/%" one at
// the end.
func (s *Shell) replacePat(val, op, pat, with string) string {
	switch {
	case op == "/%":
		if rest, ok := s.cutSuffix(val, pat, true); ok {
			return rest + with
		}
		return val
	case op == "/#":
		rs := textRunes(val)
		if n := newPrefixMatcher(pat).longest(rs); n >= 0 {
			return with + runesText(rs[n:])
		}
		return val
	case pat == "":
		return val
	}
	m := newPrefixMatcher(pat)
	rs := textRunes(val)
	if len(rs) == 0 && m.longest(rs) == 0 {
		return with
	}
	var out strings.Builder
	done := 0 // what is before this is in out
	for i := 0; i < len(rs) && s.ctx.Err() == nil; {
		n := m.longest(rs[i:])
		if n < 0 {
			if m.pat[0] == '*' {
				break // it would have matched from further on, too
			}
			i++
			continue
		}
		out.WriteString(runesText(rs[done:i]))
		out.WriteString(with)
		i += n
		done = i
		if op == "/" {
			break
		}
	}
	out.WriteString(runesText(rs[done:]))
	return out.String()
}

// hasGlobChar reports whether pat has an unescaped glob character.
func hasGlobChar(pat string) bool {
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '\\':
			i++
		case '*', '?', '[':
			return true
		}
	}
	return false
}

// escapeGlob backslash-escapes glob special chars so quoted text is literal
// in a pattern context.
func escapeGlob(s string) string {
	if !strings.ContainsAny(s, `*?[\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', '\\':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func unescapeGlob(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// globPattern expands a pattern (with backslash escapes) against the
// filesystem. Returns nil if nothing matched.
func (s *Shell) globPattern(pat string) []string {
	dirOnly := strings.HasSuffix(pat, "/")
	pat = strings.TrimRight(pat, "/")
	if pat == "" {
		if dirOnly {
			return []string{"/"}
		}
		return nil
	}
	var dirs []string
	if strings.HasPrefix(pat, "/") {
		dirs = []string{"/"}
		pat = strings.TrimLeft(pat, "/")
	} else {
		dirs = []string{"."}
	}
	segs := strings.Split(pat, "/")
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		var next []string
		if !hasGlobChar(seg) {
			lit := unescapeGlob(seg)
			for _, d := range dirs {
				cand := joinPath(d, lit)
				if _, err := os.Lstat(s.path(cand)); err == nil {
					next = append(next, cand)
				}
			}
		} else {
			for _, d := range dirs {
				if s.ctx.Err() != nil {
					return nil
				}
				ents, err := os.ReadDir(s.path(d))
				if err != nil {
					continue
				}
				for _, e := range ents {
					name := e.Name()
					if strings.HasPrefix(name, ".") && !strings.HasPrefix(seg, ".") {
						continue
					}
					if matchPat(seg, name) {
						next = append(next, joinPath(d, name))
					}
				}
			}
		}
		dirs = next
		if len(dirs) == 0 {
			return nil
		}
	}
	if dirOnly {
		var out []string
		for _, d := range dirs {
			if fi, err := os.Stat(s.path(d)); err == nil && fi.IsDir() {
				out = append(out, d+"/")
			}
		}
		dirs = out
	}
	sort.Strings(dirs)
	return dirs
}

func joinPath(dir, name string) string {
	switch dir {
	case ".":
		return name
	case "/":
		return "/" + name
	default:
		return dir + "/" + name
	}
}
