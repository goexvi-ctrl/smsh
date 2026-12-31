package shell

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func init() {
	reg("sh", "run a shell script from stdin, -c, or a file", biSh)
	reg("smsh", "run a shell script from stdin, -c, or a file", biSh)
}

// biSh is the "sh"/"smsh" builtin. Like a real sh it runs a script: from the
// -c argument, from a named file, or -- with no arguments -- from its standard
// input. The no-argument form is what makes vi's "!Gsh" work: the filter feeds
// the buffer lines to sh's stdin, sh runs them, and the output replaces the
// lines. The script runs in a nested shell so it cannot disturb the caller's
// state, with its own empty stdin (the script text was the stdin).
func biSh(_ *Shell, sio *IO, args []string) int {
	var script string
	switch {
	case len(args) >= 1 && args[0] == "-c":
		script = strings.Join(args[1:], " ")
	case len(args) >= 1:
		data, err := os.ReadFile(args[0])
		if err != nil {
			fmt.Fprintf(sio.err, "sh: %s: %v\n", args[0], err)
			return 127
		}
		script = string(data)
	default:
		data, err := io.ReadAll(sio.in)
		if err != nil {
			fmt.Fprintf(sio.err, "sh: %v\n", err)
			return 1
		}
		script = string(data)
	}
	return New().Run(script, NewIO(nil, sio.out, sio.err))
}
