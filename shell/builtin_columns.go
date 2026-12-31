package shell

import (
	"bufio"
	"fmt"
	"io"
)

func init() {
	reg("paste", "join the lines of files side by side", biPaste)
	reg("comm", "compare two sorted files line by line", biComm)
}

func biPaste(s *Shell, sio *IO, args []string) int {
	type pasteOpts struct {
		Serial bool   `getopt:"-s join the lines of each file into one"`
		Delims string `getopt:"-d=LIST characters to join lines with, in turn (default TAB)"`
	}
	opts := &pasteOpts{Delims: `\t`}
	names, ok := parseFlags("paste", opts, args, sio)
	if !ok {
		return 2
	}
	delims, err := pasteDelims(opts.Delims)
	if err != nil {
		errf(sio, "paste", "%v", err)
		return 2
	}
	out := &textOut{sio: sio, cmd: "paste"}
	w := bufio.NewWriter(out)
	if !opts.Serial {
		return s.pasteParallel(out, w, names, delims)
	}
	return out.finish(s.forEachInput(out, names, func(name string, r io.Reader) error {
		in := allLines(flushFirst{r, w})
		n := 0
		for ; out.err == nil && in.next(); n++ {
			if n > 0 {
				w.WriteString(delims[(n-1)%len(delims)])
			}
			w.WriteString(in.line)
		}
		// A file without lines gives none, as on macOS. GNU gives an empty one.
		if n > 0 {
			w.WriteByte('\n')
		}
		w.Flush()
		return in.readErr()
	}))
}

// pasteDelims splits the list of -d into its characters. One can be empty:
// that is \0, and an empty list, which GNU accepts and macOS does not.
func pasteDelims(list string) ([]string, error) {
	if list == "" {
		return []string{""}, nil
	}
	var delims []string
	for text := []byte(list); len(text) > 0; {
		escaped := text[0] == '\\'
		if escaped {
			text = text[1:]
			if len(text) == 0 {
				return nil, fmt.Errorf("the list %q ends in a single backslash", list)
			}
		}
		n, _, _ := firstChar(text, true)
		delim := string(text[:n])
		text = text[n:]
		if escaped {
			switch delim {
			case "n":
				delim = "\n"
			case "t":
				delim = "\t"
			case "0":
				delim = ""
			case "b", "f", "r", "v":
				// Control characters for GNU, and plain letters for macOS.
				return nil, fmt.Errorf(`unknown escape \%s in the list %q`, delim, list)
			}
		}
		delims = append(delims, delim)
	}
	return delims, nil
}

// pasteParallel joins the first lines of all files, then the second ones, and
// so on until the longest ends. As POSIX has it, there is no output at all
// if a file cannot be opened.
func (s *Shell) pasteParallel(out *textOut, w *bufio.Writer, names, delims []string) int {
	type input struct {
		name string
		*lineReader
	}
	var stdin *lineReader // every "-" takes its lines from this one
	var inputs []input    // each once, for their errors
	var columns []*lineReader
	status := 0
	if len(names) == 0 {
		names = []string{"-"}
	}
	for _, name := range names {
		if name == "-" {
			if stdin == nil {
				stdin = allLines(flushFirst{out.sio.in, w})
				inputs = append(inputs, input{name, stdin})
			}
			columns = append(columns, stdin)
			continue
		}
		f, err := s.open(name)
		if err != nil {
			status = errf(out.sio, out.cmd, "%s: %v", name, pathErr(err))
			continue
		}
		defer f.Close()
		in := allLines(flushFirst{f, w})
		inputs = append(inputs, input{name, in})
		columns = append(columns, in)
	}
	if status != 0 {
		return status
	}

	for out.err == nil {
		// Whether there is a row at all is known at the first column that
		// has a line. Until then its delimiters wait.
		var waiting []byte
		found := false
		for i, in := range columns {
			if i > 0 {
				delim := delims[(i-1)%len(delims)]
				if found {
					w.WriteString(delim)
				} else {
					waiting = append(waiting, delim...)
				}
			}
			if in.next() {
				if !found {
					w.Write(waiting)
					found = true
				}
				w.WriteString(in.line)
			}
		}
		if !found {
			break
		}
		w.WriteByte('\n')
	}
	w.Flush()
	if out.err == nil {
		for _, in := range inputs {
			if err := in.readErr(); err != nil {
				status = readFailed(out.sio, out.cmd, in.name, err)
			}
		}
	}
	return out.finish(status)
}

func biComm(s *Shell, sio *IO, args []string) int {
	type commOpts struct {
		No1 bool `getopt:"-1 leave out the lines only in the first file"`
		No2 bool `getopt:"-2 leave out the lines only in the second file"`
		No3 bool `getopt:"-3 leave out the lines in both files"`
	}
	opts := &commOpts{}
	names, ok := parseFlags("comm", opts, args, sio)
	if !ok {
		return 2
	}
	if len(names) != 2 {
		errf(sio, "comm", "usage: comm [-123] file1 file2")
		return 2
	}
	if names[0] == "-" && names[1] == "-" {
		errf(sio, "comm", "only one of the files can be standard input")
		return 2
	}
	out := &textOut{sio: sio, cmd: "comm"}
	w := bufio.NewWriter(out)
	var files [2]*commFile
	for i, name := range names {
		r := sio.in
		if name != "-" {
			f, err := s.open(name)
			if err != nil {
				return errf(sio, "comm", "%s: %v", name, pathErr(err))
			}
			defer f.Close()
			r = f
		}
		files[i] = &commFile{name: name, sio: sio, in: allLines(flushFirst{r, w})}
	}

	// A column is indented by a tab for each column shown before it.
	indent := ""
	column := func(hidden bool) func(line string) {
		if hidden {
			return func(string) {}
		}
		tabs := indent
		indent += "\t"
		return func(line string) {
			w.WriteString(tabs)
			w.WriteString(line)
			w.WriteByte('\n')
		}
	}
	only1, only2, both := column(opts.No1), column(opts.No2), column(opts.No3)

	a, b := files[0], files[1]
	a.next()
	b.next()
	for out.err == nil && a.err == nil && b.err == nil && (a.more || b.more) {
		switch {
		case !b.more || a.more && a.line < b.line:
			only1(a.line)
			a.next()
		case !a.more || b.line < a.line:
			only2(b.line)
			b.next()
		default:
			both(a.line)
			a.next()
			b.next()
		}
	}
	w.Flush()
	status := 0
	for _, f := range files {
		if f.unsorted {
			status = 1
		}
		if f.err != nil && out.err == nil {
			status = readFailed(sio, "comm", f.name, f.err)
		}
	}
	return out.finish(status)
}

// commFile is one of the two files that comm reads.
type commFile struct {
	name     string
	sio      *IO
	in       *lineReader
	more     bool   // there is a line
	line     string // it
	unsorted bool   // the file is out of order, which has been reported
	err      error  // from reading. It ends comm: what is not there cannot be compared.
}

func (f *commFile) next() {
	before, any := f.line, f.more
	f.more = f.in.next()
	f.line = f.in.line
	f.err = f.in.readErr()
	if any && f.more && f.err == nil && f.line < before && !f.unsorted {
		f.unsorted = true
		name := f.name
		if isStdin(name) {
			name = "standard input"
		}
		errf(f.sio, "comm", "%s: not in sorted order", name)
	}
}
