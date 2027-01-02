package shell

import (
	"cmp"
	"html"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

// The manual pages are in the part of Markdown that the Help of the app iPadSSH
// has, and are read here as they are there, so that both can show the same page.
// That part is simple: each line by itself says what kind of block it is in, and
// no block is inside another.

type blockKind int

const (
	noBlock blockKind = iota
	headingBlock
	paragraphBlock
	bulletBlock
	numberedBlock
	codeBlock
	noteBlock
	tableBlock
)

type pageBlock struct {
	kind   blockKind
	number int      // the level of a heading, or the number of an item
	lines  []string // Markdown, except in a code block
	tight  bool     // there is no blank line before it
}

// parsePage splits a page into its title and its blocks.
func parsePage(src string) (title string, blocks []pageBlock) {
	src = strings.TrimPrefix(strings.ToValidUTF8(src, "\uFFFD"), "\uFEFF")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	var b pageBlock
	blank := true
	start := func(kind blockKind, number int, lines ...string) {
		if b.kind != noBlock {
			blocks = append(blocks, b)
		}
		b = pageBlock{kind, number, lines, !blank}
	}
	for _, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		text := strings.TrimSpace(line)
		if b.kind == codeBlock {
			if strings.HasPrefix(text, "```") {
				start(noBlock, 0)
				blank = false
			} else {
				b.lines = append(b.lines, line)
			}
			continue
		}
		mark, rest, _ := strings.Cut(text, " ")
		rest = strings.TrimSpace(rest)
		switch {
		case strings.HasPrefix(text, "```"):
			start(codeBlock, 0)
		case text == "":
			start(noBlock, 0)
		case rest != "" && mark == "#":
			start(noBlock, 0)
			title = rest
		case rest != "" && (mark == "##" || mark == "###"):
			start(headingBlock, len(mark), rest)
		case rest != "" && (mark == "-" || mark == "*"):
			start(bulletBlock, 0, rest)
		case rest != "" && itemNumber(mark) >= 0:
			start(numberedBlock, itemNumber(mark), rest)
		case text[0] == '>':
			if b.kind != noteBlock {
				start(noteBlock, 0)
			}
			b.lines = append(b.lines, strings.TrimSpace(text[1:]))
		case text[0] == '|':
			if b.kind != tableBlock {
				start(tableBlock, 0)
			}
			b.lines = append(b.lines, text)
		case b.kind == noBlock || b.kind == headingBlock:
			start(paragraphBlock, 0, text)
		default:
			b.lines = append(b.lines, text)
		}
		blank = text == ""
	}
	start(noBlock, 0)
	return title, blocks
}

// itemNumber returns the number in the mark of an item, such as 12 for "12.", or
// -1 if it is none.
func itemNumber(mark string) int {
	digits, ok := strings.CutSuffix(mark, ".")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return -1
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return -1
	}
	return n
}

// tableCells returns the rows of a table, without the one of dashes.
func tableCells(lines []string) [][]string {
	var rows [][]string
	for _, line := range lines {
		line = strings.ReplaceAll(line, `\|`, "\x00")
		line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
		if strings.Trim(line, "|-: ") == "" {
			continue
		}
		cells := strings.Split(line, "|")
		for i, cell := range cells {
			cells[i] = strings.TrimSpace(strings.ReplaceAll(cell, "\x00", "|"))
		}
		rows = append(rows, cells)
	}
	return rows
}

// renderPage lays out the page called name as text with lines of at most width
// columns. Only the lines of code blocks can be longer: they are not broken.
func renderPage(name, src string, width int) string {
	title, blocks := parsePage(src)
	p := &pageWriter{name: name, width: width}
	if title != "" {
		p.wrapped("", "", title)
		p.line(strings.Repeat("═", min(textfmt.Width(title), width)))
	}
	indent := strings.Repeat(" ", min(4, width/10))
	before := noBlock
	digits := 0 // of the longest number in this list
	for i, b := range blocks {
		item := b.kind == bulletBlock || b.kind == numberedBlock
		if p.text.Len() > 0 && before != headingBlock && !(item && b.tight) {
			p.line("")
		}
		text := strings.Join(b.lines, " ")
		switch b.kind {
		case headingBlock:
			p.wrapped(indent[:len(indent)/2*(b.number-2)], "", p.inline(text))
		case paragraphBlock:
			p.wrapped(indent, "", p.inline(text))
		case bulletBlock:
			p.wrapped(indent, "• ", p.inline(text))
		case numberedBlock:
			if before != numberedBlock {
				digits = 0
				for _, item := range blocks[i:] {
					if item.kind != numberedBlock {
						break
					}
					digits = max(digits, len(strconv.Itoa(item.number)))
				}
			}
			number := strconv.Itoa(b.number)
			p.wrapped(indent, strings.Repeat(" ", digits-len(number))+number+". ", p.inline(text))
		case noteBlock:
			p.wrapped(indent+"│ ", "", p.inline(text))
		case codeBlock:
			for _, line := range b.lines {
				p.line(indent + indent + expandTabs(line))
			}
		case tableBlock:
			p.table(indent, tableCells(b.lines))
		}
		before = b.kind
	}
	return p.text.String()
}

type pageWriter struct {
	text  strings.Builder
	name  string // of the page
	width int
}

func (p *pageWriter) line(text string) {
	// A no-break space has done its work, and is not for a command to be copied.
	text = strings.ReplaceAll(text, "\u00A0", " ")
	p.text.WriteString(strings.TrimRight(text, " "))
	p.text.WriteByte('\n')
}

// wrapped writes text with indent before each line, and mark before the first.
func (p *pageWriter) wrapped(indent, mark, text string) {
	used := textfmt.Width(indent + mark)
	for _, line := range wrapWords(text, p.width-used) {
		p.line(indent + mark + line)
		mark = strings.Repeat(" ", textfmt.Width(mark))
	}
}

// table writes rows, of which the first is the header. Columns that do not fit
// are made narrower, and the text in them wrapped.
func (p *pageWriter) table(indent string, rows [][]string) {
	const gap = "  "
	var natural []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(natural) {
				natural = append(natural, 1)
			}
			row[i] = p.inline(cell)
			natural[i] = max(natural[i], textfmt.Width(row[i]))
		}
	}
	widths := fitColumns(natural, p.width-len(indent)-len(gap)*(len(natural)-1))

	// Once a cell before the last one has several lines, only a blank line shows
	// where the next row starts.
	cells := make([][][]string, len(rows))
	apart := false
	for i, row := range rows {
		for j, cell := range row {
			lines := wrapWords(cell, widths[j])
			cells[i] = append(cells[i], lines)
			apart = apart || len(lines) > 1 && j < len(widths)-1
		}
	}
	for i, row := range cells {
		if i > 1 && apart {
			p.line("")
		}
		height := 0
		for _, lines := range row {
			height = max(height, len(lines))
		}
		for n := range height {
			text := indent
			for j, lines := range row {
				cell := ""
				if n < len(lines) {
					cell = lines[n]
				}
				text += cell + strings.Repeat(" ", max(widths[j]-textfmt.Width(cell), 0)) + gap
			}
			p.line(text)
		}
		if i == 0 {
			text := indent
			for _, width := range widths {
				text += strings.Repeat("─", width) + gap
			}
			p.line(text)
		}
	}
}

// fitColumns divides room among columns. One that needs no more than an equal
// share gets what it needs, and the others share what is left.
func fitColumns(natural []int, room int) []int {
	order := make([]int, len(natural))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(natural[a], natural[b]) })
	widths := make([]int, len(natural))
	for n, i := range order {
		widths[i] = max(min(natural[i], room/(len(order)-n)), 1)
		room -= widths[i]
	}
	return widths
}

// wrapWords breaks text into lines of at most width columns, between words if it
// can. There is always one line, which may be empty.
func wrapWords(text string, width int) []string {
	width = max(width, 1)
	var lines []string
	line, col := "", 0
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' }) {
		size := textfmt.Width(word)
		if col > 0 && col+1+size <= width {
			line += " " + word
			col += 1 + size
			continue
		}
		if col > 0 {
			lines = append(lines, line)
		}
		line, col = word, size
		if size <= width {
			continue
		}
		line, col = "", 0
		for rest := []byte(word); len(rest) > 0; {
			n, w, _ := firstChar(rest, true)
			if col > 0 && col+w > width {
				lines = append(lines, line)
				line, col = "", 0
			}
			line += string(rest[:n])
			col += w
			rest = rest[n:]
		}
	}
	return append(lines, line)
}

// expandTabs changes the tabs in a line to spaces, as it does not start in the
// first column.
func expandTabs(line string) string {
	var b strings.Builder
	col := 0
	for rest := []byte(line); len(rest) > 0; {
		n, width, _ := firstChar(rest, true)
		next := columnAfter(col, rest[:n], width)
		if rest[0] == '\t' {
			b.WriteString(strings.Repeat(" ", next-col))
		} else {
			b.Write(rest[:n])
		}
		col, rest = next, rest[n:]
	}
	return b.String()
}

// A piece of a text is some of it that is done, or a run of * or _.
type piece struct {
	text            string
	mark            byte // * or _, or 0
	count, left     int  // how many there were, and how many have no counterpart
	canOpen, canEnd bool
}

var (
	entity   = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]*);`)
	autoLink = regexp.MustCompile(`^<([A-Za-z][A-Za-z0-9+.-]+:[^\s<>]*|[^\s<>@]+@[^\s<>@]+)>`)
)

const asciiPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// inline returns text without its Markdown: what is bold, italic or code looks
// like the rest, and where a link leads is in parentheses after it.
func (p *pageWriter) inline(text string) string {
	var pieces []piece
	add := func(text string) { pieces = append(pieces, piece{text: text}) }
	for i := 0; i < len(text); {
		rest := text[i:]
		switch c := rest[0]; c {
		case '\\':
			if len(rest) > 1 && strings.IndexByte(asciiPunctuation, rest[1]) >= 0 {
				add(rest[1:2])
				i += 2
				continue
			}
		case '`':
			if code, n := codeSpan(rest); n > 0 {
				add(code)
				i += n
				continue
			}
			n := len(rest) - len(strings.TrimLeft(rest, "`"))
			add(rest[:n])
			i += n
			continue
		case '&':
			if found := entity.FindString(rest); found != "" {
				add(html.UnescapeString(found))
				i += len(found)
				continue
			}
		case '<':
			if found := autoLink.FindStringSubmatch(rest); found != nil {
				add(found[1])
				i += len(found[0])
				continue
			}
		case '!':
			if label, _, n := linkAt(rest[1:]); n > 0 {
				add(p.inline(label))
				i += 1 + n
				continue
			}
		case '[':
			if label, to, n := linkAt(rest); n > 0 {
				add(p.link(p.inline(label), to))
				i += n
				continue
			}
		case '*', '_':
			n := len(rest) - len(strings.TrimLeft(rest, string(c)))
			pieces = append(pieces, emphasis(text, i, n))
			i += n
			continue
		}
		n := 1 + strings.IndexAny(rest[1:], "\\`&<![*_")
		if n == 0 {
			n = len(rest)
		}
		add(rest[:n])
		i += n
	}
	pairEmphasis(pieces)
	var b strings.Builder
	for _, piece := range pieces {
		b.WriteString(piece.text)
		b.WriteString(strings.Repeat(string(rune(piece.mark)), piece.left))
	}
	return b.String()
}

// codeSpan returns what is between the backticks that text starts with and as
// many others, and the length of all that, or 0 if there are no others.
func codeSpan(text string) (code string, size int) {
	n := len(text) - len(strings.TrimLeft(text, "`"))
	for i := n; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		run := len(text[i:]) - len(strings.TrimLeft(text[i:], "`"))
		if run != n {
			i += run
			continue
		}
		code = text[n:i]
		if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
			code = code[1 : len(code)-1]
		}
		// Several spaces are not to become one.
		return strings.ReplaceAll(code, "  ", "\u00A0\u00A0"), i + n
	}
	return "", 0
}

// linkAt returns the two parts of the [label](to) that text starts with, and its
// length, or 0 if it does not start with one.
func linkAt(text string) (label, to string, size int) {
	if !strings.HasPrefix(text, "[") || !strings.Contains(text, "](") {
		return "", "", 0
	}
	end := closing(text, '[', ']')
	if end < 0 || !strings.HasPrefix(text[end+1:], "(") {
		return "", "", 0
	}
	label, rest := text[1:end], text[end+1:]
	size = closing(rest, '(', ')')
	if size < 0 {
		return "", "", 0
	}
	to, _, _ = strings.Cut(strings.TrimSpace(rest[1:size]), " ") // a title can follow
	return label, strings.Trim(to, "<>"), end + 1 + size + 1
}

// closing returns where the bracket is that closes the one text starts with, or
// -1. Those after a backslash or in code do not count.
func closing(text string, opens, closes byte) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			if _, n := codeSpan(text[i:]); n > 0 {
				i += n - 1
			}
		case opens:
			depth++
		case closes:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// linkedPage returns the name of the manual page that a link leads to, or "" if it
// leads elsewhere. The directory in the link is for other readers of Markdown: man
// finds a page by its name.
func linkedPage(to string) string {
	file, _, _ := strings.Cut(to, "#")
	if name, ok := strings.CutSuffix(path.Base(file), ".md"); ok && !strings.Contains(file, ":") {
		return name
	}
	return ""
}

// link returns the text for a link, with where it leads unless that is clear.
func (p *pageWriter) link(label, to string) string {
	if page := linkedPage(to); page != "" {
		if page == p.name || page == label {
			return label
		}
		return label + " (man " + page + ")"
	}
	_, short, _ := strings.Cut(to, "://")
	if to == "" || to[0] == '#' || label == to || label == strings.TrimSuffix(short, "/") {
		return label
	}
	return label + " (" + to + ")"
}

// emphasis returns the piece for the n * or _ at place i of text. What is before
// and after them says whether they can start or end something, by the rules of
// CommonMark.
func emphasis(text string, i, n int) piece {
	before, _ := utf8.DecodeLastRuneInString(text[:i])
	after, _ := utf8.DecodeRuneInString(text[i+n:])
	isSpace := func(r rune) bool { return r == utf8.RuneError || unicode.IsSpace(r) }
	isPunct := func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
	left := !isSpace(after) && (!isPunct(after) || isSpace(before) || isPunct(before))
	right := !isSpace(before) && (!isPunct(before) || isSpace(after) || isPunct(after))
	p := piece{mark: text[i], count: n, left: n, canOpen: left, canEnd: right}
	if p.mark == '_' {
		p.canOpen = left && (!right || isPunct(before))
		p.canEnd = right && (!left || isPunct(after))
	}
	return p
}

// pairEmphasis finds the * and _ that belong together, and takes them away.
func pairEmphasis(pieces []piece) {
	for i := range pieces {
		end := &pieces[i]
		for j := i - 1; j >= 0 && end.canEnd && end.left > 0; j-- {
			open := &pieces[j]
			if open.mark != end.mark || !open.canOpen || open.left == 0 {
				continue
			}
			if (open.canEnd || end.canOpen) && (open.count+end.count)%3 == 0 && open.count%3 != 0 {
				continue
			}
			for k := j + 1; k < i; k++ {
				pieces[k].canOpen = false // pairs do not cross
			}
			n := 1
			if open.left > 1 && end.left > 1 {
				n = 2
			}
			open.left -= n
			end.left -= n
			if open.left > 0 {
				j++ // it can have another
			}
		}
	}
}
