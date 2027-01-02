package shell

import (
	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

func init() {
	reg("fmt", "reformat paragraphs of text", biFmt)
}

// biFmt is fmt(1), so the vi idiom "!}fmt" works where no external program
// can run (the iPad). It gives the output of the macOS fmt; the differences
// are listed in package textfmt.
func biFmt(s *Shell, sio *IO, args []string) int {
	return textfmt.RunFiles(args, s.open, sio.in, sio.out, sio.err)
}
