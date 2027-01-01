package shell

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

func init() {
	reg("cfmt", "reformat the comment at the start of the input", biCfmt)
}

// biCfmt is cfmt built in, so the vi idiom "!}cfmt" reformats a block comment
// where no external program can run (the iPad). It fills text as
// github.com/pborman/cfmt does but shares no code with it: that one keeps the
// comment in a package variable, which shells running side by side in one
// process would mix up, and panics when there is no room for the text. On
// purpose it also differs in these ways: lengths are columns on the screen and
// not bytes, the directives of Go tools and "#!" lines are left alone, and
// there is no --spell, which runs aspell.
func biCfmt(s *Shell, sio *IO, args []string) int {
	type cfmtOpts struct {
		Delim  string  `getopt:"--delim=STRING -d comment delimiter (defaults to autodetect)"`
		Target decimal `getopt:"--target=N -n target line length of comments"`
	}
	opts := &cfmtOpts{Target: 80}
	rest, ok := parseFlags("cfmt", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) > 0 {
		return errf(sio, "cfmt", "unexpected argument %q (cfmt reads standard input)", rest[0])
	}
	err := cfmtFormat(sio.out, sio.in, int(opts.Target), opts.Delim)
	if errors.Is(err, io.ErrClosedPipe) {
		return 1 // in "cfmt | head" the reader leaves early; that needs no message
	}
	if err != nil {
		return errf(sio, "cfmt", "%v", err)
	}
	return 0
}

const (
	cfmtBlanks = " \t\r\n"
	cfmtTab    = 8         // columns that a tab of indentation takes
	cfmtExport = "export " // after the delimiter: a cgo directive, not a comment
)

// cfmtFormat copies r to w with the comment at its start filled to lines of
// at most target columns, counting a tab of indentation as 8. A word too long
// for that has a line of its own.
//
// The comment is the lines that begin as the first one does: with the same
// indentation, all spaces or all tabs, and then delim. If delim is empty it is
// whichever of "-- ", "//" and "#" is there. The first line without them ends
// the comment, and is copied like all that follows.
//
// A line of the comment with nothing in it separates paragraphs. One whose
// text is indented, by a tab or by more than one space, is kept as it is, and
// so are a directive (cfmtDirective) and a "#!" line at the start.
//
// If there is no room for the text, or the comment cannot be read to its end,
// nothing is written. All state is in the call, and only the comment is held
// in memory.
func cfmtFormat(w io.Writer, r io.Reader, target int, delim string) error {
	delim = strings.TrimSpace(delim) // the blanks around it are not part of it
	if strings.Contains(delim, "\n") {
		return errors.New("the delimiter cannot contain a newline")
	}
	sticky := &stickyReader{r: r}
	in := bufio.NewReader(sticky)

	// Errors are ignored until the comment is done: sticky keeps them.
	start, _ := in.Peek(in.Size())
	indent := cfmtIndent(string(start))
	if delim == "" {
		delim = cfmtDelim(string(start[len(indent):]))
	}
	c := &cfmtComment{prefix: indent + delim, target: target, slashes: delim == "//"}
	if delim == "#" && bytes.HasPrefix(start, []byte("#!")) {
		// The line that names the interpreter of a script is no comment, but
		// one can follow it.
		line, _ := in.ReadString('\n')
		c.out.WriteString(line)
	}
	c.room = target - textfmt.Width(delim) - len(indent)
	if strings.HasPrefix(indent, "\t") {
		c.room = target - textfmt.Width(delim) - len(indent)*cfmtTab
	}

	for {
		next, _ := in.Peek(len(c.prefix) + len(cfmtExport))
		text, ok := strings.CutPrefix(string(next), c.prefix)
		if !ok || text == cfmtExport {
			break
		}
		line, _ := in.ReadString('\n')
		if err := c.add(strings.TrimRight(line[len(c.prefix):], cfmtBlanks)); err != nil {
			return err
		}
	}
	c.endParagraph()
	if sticky.err != nil && sticky.err != io.EOF {
		return sticky.err
	}
	if _, err := w.Write(c.out.Bytes()); err != nil {
		return err
	}
	_, err := io.Copy(w, in)
	return err
}

// cfmtIndent returns the spaces, or the tabs, that text begins with.
func cfmtIndent(text string) string {
	if text == "" || text[0] != ' ' && text[0] != '\t' {
		return ""
	}
	return text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
}

// cfmtDelim returns the delimiter of the comment that text begins with, or
// one it does not begin with if it is no comment.
func cfmtDelim(text string) string {
	switch {
	case strings.HasPrefix(text, "-- "):
		return "--"
	case strings.HasPrefix(text, "#"):
		return "#"
	}
	return "//"
}

// cfmtComment is a comment being formatted.
type cfmtComment struct {
	prefix  string // the indentation and the delimiter
	slashes bool   // the delimiter is "//", so there can be directives
	target  int    // as asked for
	room    int    // what of it is left after prefix

	para strings.Builder // the text of the paragraph so far, in one line
	out  bytes.Buffer
}

// add takes the next line, without its prefix and the blanks at its end.
func (c *cfmtComment) add(text string) error {
	filled := strings.TrimPrefix(text, " ")
	directive := c.slashes && cfmtDirective.MatchString(text)
	if directive || filled == "" || filled[0] == ' ' || filled[0] == '\t' {
		c.endParagraph()
		if strings.HasPrefix(filled, "\t") {
			text = filled // cfmt drops a space before a tab
		}
		c.out.WriteString(c.prefix + text + "\n")
		return nil
	}
	if c.room < 1 {
		return fmt.Errorf("comment does not fit in %d columns", c.target)
	}
	if c.para.Len() > 0 {
		if strings.HasSuffix(c.para.String(), ".") {
			c.para.WriteByte(' ') // two spaces after a sentence
		}
		c.para.WriteByte(' ')
	}
	c.para.WriteString(filled)
	return nil
}

// endParagraph writes the paragraph, if there is one, in lines that fit. The
// spaces between two words stay as they are unless the line is broken there.
func (c *cfmtComment) endParagraph() {
	text := c.para.String()
	c.para.Reset()
	if text == "" {
		return
	}
	start, end, col := 0, 0, 0 // the line so far is text[start:end], col wide
	for end < len(text) {
		word := len(text) - len(strings.TrimLeft(text[end:], cfmtBlanks))
		next := len(text)
		if n := strings.IndexAny(text[word:], cfmtBlanks); n >= 0 {
			next = word + n
		}
		width := textfmt.Width(text[word:next])
		// Before the text there is a space, so it has to be shorter than room.
		if gap := word - end; start == end || col+gap+width < c.room {
			col += gap + width
		} else {
			c.line(text[start:end])
			start, col = word, width
		}
		end = next
	}
	c.line(text[start:])
}

func (c *cfmtComment) line(text string) {
	c.out.WriteString(c.prefix + " " + text + "\n")
}

// cfmtDirective matches what follows the "//" of a comment that is meant for a
// tool, and stops being one with a space there or other text around it. These
// are the ones that gofmt knows, such as "//go:generate" and "//line x.go:1",
// and golangci-lint's "//nolint". gofmt's "//export" is cfmtExport. The old
// "// +build" is the one that may have a space.
var cfmtDirective = regexp.MustCompile(`^([a-z0-9]+:[a-z0-9]|line .*:[0-9]+$|extern |nolint( |$)| ?\+build([ \t]|$))`)

// stickyReader returns the first error of r, end of file included, for every
// Read after it. bufio.Reader forgets one once it has returned it, and would
// go on to wait for more from a terminal after ^D.
type stickyReader struct {
	r   io.Reader
	err error
}

func (s *stickyReader) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.r.Read(p)
	s.err = err
	return n, err
}
