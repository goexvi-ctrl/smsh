package shell

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// wcCounts are the numbers that wc prints. chars is counted only for -m.
type wcCounts struct{ lines, words, chars, bytes int64 }

// biWc counts as chars the characters of UTF-8, and each byte that is part of
// none as one, as macOS does. -c and -m together print both, in the order of
// GNU; macOS heeds only the last of the two.
func biWc(s *Shell, sio *IO, args []string) int {
	type wcOpts struct {
		Lines bool `getopt:"-l count lines"`
		Words bool `getopt:"-w count words"`
		Chars bool `getopt:"-m count characters"`
		Bytes bool `getopt:"-c count bytes"`
	}
	opts := &wcOpts{}
	rest, ok := parseFlags("wc", opts, args, sio)
	if !ok {
		return 2
	}
	if !opts.Lines && !opts.Words && !opts.Chars && !opts.Bytes {
		opts.Lines, opts.Words, opts.Bytes = true, true, true
	}
	out := &textOut{sio: sio, cmd: "wc"}
	show := func(n wcCounts, name string) {
		var b strings.Builder
		for _, column := range []struct {
			on bool
			n  int64
		}{{opts.Lines, n.lines}, {opts.Words, n.words}, {opts.Chars, n.chars}, {opts.Bytes, n.bytes}} {
			if column.on {
				fmt.Fprintf(&b, "%8d", column.n)
			}
		}
		if name != "" {
			b.WriteString(" " + name)
		}
		fmt.Fprintln(out, b.String())
	}
	var total wcCounts
	st := s.forEachInput(out, rest, func(name string, r io.Reader) error {
		n, err := countText(r, opts.Chars)
		total.lines += n.lines
		total.words += n.words
		total.chars += n.chars
		total.bytes += n.bytes
		show(n, name)
		return err
	})
	if len(rest) > 1 {
		show(total, "total")
	}
	return out.finish(st)
}

// countText counts what is in r, the characters only if chars is set. Words
// are separated by the blanks of ASCII alone: for others, such as U+3000,
// macOS and GNU do not agree.
func countText(r io.Reader, chars bool) (n wcCounts, err error) {
	buf := make([]byte, 32*1024)
	held := 0 // bytes at the start of buf of a character not yet complete
	inWord := false
	for {
		m, err := r.Read(buf[held:])
		for _, b := range buf[held : held+m] {
			if b == '\n' {
				n.lines++
			}
			space := b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
			if space {
				inWord = false
			} else if !inWord {
				inWord = true
				n.words++
			}
		}
		n.bytes += int64(m)
		if chars {
			text := buf[:held+m]
			whole := len(text)
			if err == nil {
				whole -= cutRune(text)
			}
			n.chars += int64(utf8.RuneCount(text[:whole]))
			held = copy(buf, text[whole:])
		}
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}

// cutRune returns how many bytes at the end of p are the start of a character
// that goes on after it.
func cutRune(p []byte) int {
	for n := 1; n < utf8.UTFMax && n <= len(p); n++ {
		if last := p[len(p)-n:]; utf8.RuneStart(last[0]) {
			if utf8.FullRune(last) {
				return 0
			}
			return n
		}
	}
	return 0
}
