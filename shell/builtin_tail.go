package shell

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func biTail(s *Shell, sio *IO, args []string) int {
	type tailOpts struct {
		Lines string `getopt:"-n=NUM number of lines to print, or +NUM to start at that line"`
	}
	opts := &tailOpts{Lines: "10"}
	rest, ok := parseFlags("tail", opts, args, sio)
	if !ok {
		return 2
	}
	n, fromStart, err := parseTailCount(opts.Lines)
	if err != nil {
		errf(sio, "tail", "%v", err)
		return 2
	}
	multi := len(rest) > 1
	out := &textOut{sio: sio, cmd: "tail"}
	midLine := false // the output so far lacks its last newline
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		if multi {
			if midLine {
				fmt.Fprintln(out)
				midLine = false
			}
			fmt.Fprintf(out, "==> %s <==\n", name)
		}
		if out.err != nil {
			return nil
		}
		if fromStart {
			var err error
			midLine, err = copyFromLine(out, r, n)
			return err
		}
		in := allLines(r)
		older, newer := lastLines(in, n)
		w := bufio.NewWriter(out)
		for _, lines := range [][]string{older, newer} {
			for _, l := range lines {
				fmt.Fprintln(w, l)
			}
		}
		w.Flush()
		return in.readErr()
	}))
}

// parseTailCount parses the value of -n: the number of lines to print, which
// may have a minus sign that means nothing, or with a plus sign the number of
// the line to start at.
func parseTailCount(v string) (n int, fromStart bool, err error) {
	digits, fromStart := strings.CutPrefix(v, "+")
	if !fromStart {
		digits = strings.TrimPrefix(v, "-")
	}
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false, fmt.Errorf("not a number of lines: %q", v)
	}
	n, err = strconv.Atoi(digits)
	if errors.Is(err, strconv.ErrRange) {
		err = fmt.Errorf("the number of lines is too large: %s", v)
	}
	return n, fromStart, err
}

// copyFromLine copies r to out from line n on, the first being 1. It copies
// the bytes as they are, so that what follows the script in a file, say, need
// not be text, and reports whether they end within a line.
func copyFromLine(out *textOut, r io.Reader, n int) (midLine bool, err error) {
	buf := make([]byte, 32*1024)
	for {
		m, err := r.Read(buf)
		p := buf[:m]
		for ; n > 1 && len(p) > 0; n-- {
			i := bytes.IndexByte(p, '\n')
			if i < 0 {
				p = nil
				break
			}
			p = p[i+1:]
		}
		if len(p) > 0 {
			midLine = p[len(p)-1] != '\n'
			if _, werr := out.Write(p); werr != nil {
				return midLine, werr
			}
		}
		if err == io.EOF {
			return midLine, nil
		}
		if err != nil {
			return midLine, err
		}
	}
}

// lastLines reads in to the end and returns its last n lines, holding no more
// than those. They are in two parts, because once there are n the next one
// takes the place of the oldest.
func lastLines(in *lineReader, n int) (older, newer []string) {
	var lines []string
	oldest := 0
	for in.next() {
		if len(lines) < n {
			lines = append(lines, in.line)
		} else if n > 0 {
			lines[oldest] = in.line
			oldest = (oldest + 1) % n
		}
	}
	return lines[oldest:], lines[:oldest]
}
