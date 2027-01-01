package shell

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

func init() {
	reg("base64", "encode or decode base64", biBase64)
	reg("sha256sum", "print SHA-256 checksums", biSha256sum)
}

func biBase64(s *Shell, sio *IO, args []string) int {
	type base64Opts struct {
		Decode   bool    `getopt:"-d decode"`
		DecAlias bool    `getopt:"-D decode"`
		Width    decimal `getopt:"-w=NUM break the text into lines of NUM characters (default 0: one line)"`
	}
	opts := &base64Opts{}
	rest, ok := parseFlags("base64", opts, args, sio)
	if !ok {
		return 2
	}
	if len(rest) > 1 {
		return errf(sio, "base64", "usage: base64 [-d] [-w width] [file]")
	}
	if opts.Width < 0 {
		errf(sio, "base64", "the width cannot be negative: %d", opts.Width)
		return 2
	}
	out := &textOut{sio: sio, cmd: "base64"}
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		if opts.Decode || opts.DecAlias {
			return decode64(out, r)
		}
		return encode64(out, r, int(opts.Width))
	}))
}

// encode64 writes r to out as base64, in lines of width characters, or in a
// single line if width is 0. It returns an error in reading; out keeps its own.
func encode64(out *textOut, r io.Reader, width int) error {
	in := make([]byte, 3*8*1024) // whole groups of three, or there is padding
	var text, lines []byte
	col := 0
	for {
		n, err := io.ReadFull(r, in)
		text = base64.StdEncoding.AppendEncode(text[:0], in[:n])
		if width > 0 {
			lines, col = wrap(lines[:0], text, width, col)
			text, lines = lines, text
		}
		if len(text) > 0 {
			out.Write(text)
		}
		if out.err != nil {
			return nil
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return err
		}
	}
	// Without a width there is a line even for empty input, as on macOS.
	if width == 0 || col > 0 {
		fmt.Fprintln(out)
	}
	return nil
}

// wrap appends text to dst with a newline after every width characters. col is
// how many the last line has, before and after.
func wrap(dst, text []byte, width, col int) ([]byte, int) {
	for len(text) > 0 {
		n := min(width-col, len(text))
		dst = append(dst, text[:n]...)
		text = text[n:]
		if col += n; col == width {
			dst = append(dst, '\n')
			col = 0
		}
	}
	return dst, col
}

var errNotBase64 = errors.New("not valid base64")

// decode64 writes what the base64 in r stands for to out, up to where it is
// not base64. It returns an error in reading; out keeps its own.
func decode64(out *textOut, r io.Reader) error {
	var g group64
	in := make([]byte, 32*1024)
	var data []byte
	for {
		n, err := r.Read(in)
		data = data[:0]
		for _, c := range in[:n] {
			var ok bool
			if data, ok = g.add(data, c); !ok {
				err = errNotBase64
				break
			}
		}
		if err == io.EOF && g.n == 1 {
			err = errNotBase64 // six bits are no byte
		}
		if err == io.EOF || err == errNotBase64 {
			data = g.end(data)
		}
		if len(data) > 0 {
			out.Write(data)
		}
		if err == io.EOF || out.err != nil {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// group64 is a group of four characters of base64 being read. The group that
// has padding need not be the last, so that encoded files can be put one after
// another, as with GNU.
type group64 struct {
	bits uint32
	n    int // how many characters there are, with the padding
	pad  int // how many of them are padding
}

// add takes the next character, and appends the bytes of the group to dst when
// it is complete. It reports whether c could stand here.
func (g *group64) add(dst []byte, c byte) ([]byte, bool) {
	var v byte
	switch {
	case c == '\n' || c == '\r' || c == ' ' || c == '\t':
		return dst, true
	case c == '=' && g.n >= 2:
		g.pad++
	case g.pad > 0:
		return dst, false
	case 'A' <= c && c <= 'Z':
		v = c - 'A'
	case 'a' <= c && c <= 'z':
		v = c - 'a' + 26
	case '0' <= c && c <= '9':
		v = c - '0' + 52
	case c == '+':
		v = 62
	case c == '/':
		v = 63
	default:
		return dst, false
	}
	g.bits = g.bits<<6 | uint32(v)
	if g.n++; g.n == 4 {
		dst = g.end(dst)
	}
	return dst, true
}

// end appends the bytes that the group has so far, and begins a new one.
func (g *group64) end(dst []byte) []byte {
	bits := g.bits << (6 * (4 - g.n))
	data := [3]byte{byte(bits >> 16), byte(bits >> 8), byte(bits)}
	dst = append(dst, data[:(g.n-g.pad)*6/8]...)
	*g = group64{}
	return dst
}

func biSha256sum(s *Shell, sio *IO, args []string) int {
	rest, ok := parseFlags("sha256sum", &struct{}{}, args, sio)
	if !ok {
		return 2
	}
	out := &textOut{sio: sio, cmd: "sha256sum"}
	return out.finish(s.forEachInput(out, rest, func(name string, r io.Reader) error {
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if name == "" {
			name = "-"
		}
		fmt.Fprintf(out, "%x  %s\n", h.Sum(nil), name)
		return nil
	}))
}
