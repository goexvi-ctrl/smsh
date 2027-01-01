// Command smsh is a builtin-only shell: it runs shell scripts using built-in
// commands and never executes an external program. All of the work is done by
// the shell package; this is just the command-line front end.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/pborman/options"

	"github.com/goexvi-ctrl/smsh/shell"
	"github.com/goexvi-ctrl/smsh/shell/netcmd"
)

type mainOptions struct {
	Command string   `getopt:"-c=COMMAND execute COMMAND and exit"`
	Errexit bool     `getopt:"-e exit on the first command failure"`
	Xtrace  bool     `getopt:"-x print commands as they execute"`
	Nounset bool     `getopt:"-u error on expansion of unset variables"`
	Noglob  bool     `getopt:"-f disable pathname expansion"`
	Names   []string `getopt:"-o=NAME turn on the option with this name, such as pipefail"`
	Help    bool     `getopt:"--help -h display help and exit"`
}

func main() {
	opts := &mainOptions{}
	args := options.RegisterAndParse(opts)
	if opts.Help {
		fmt.Println("usage: smsh [-cefux] [-o name] [command_string | script_file] [args...]")
		fmt.Println("A builtin-only shell: it runs shell scripts using built-in")
		fmt.Println("commands and never executes external programs.")
		fmt.Println("Run 'help' inside the shell for the list of builtins.")
		os.Exit(0)
	}

	netcmd.Register()
	shell.RegisterTelnet(nil)
	sh := shell.New()
	so := shell.Options{
		Errexit: opts.Errexit,
		Xtrace:  opts.Xtrace,
		Nounset: opts.Nounset,
		Noglob:  opts.Noglob,
	}
	for _, name := range opts.Names {
		if err := so.Set(name, true); err != nil {
			fmt.Fprintf(os.Stderr, "smsh: %v\n", err)
			os.Exit(2)
		}
	}
	sh.SetOptions(so)
	// So that a cd in a background job, or in the middle of a pipe, does not
	// move the whole shell. If the directory is gone, the process's will do.
	_ = sh.SetDir(".")
	sio := shell.StdIO()
	term := newConsole(sh)
	if term != nil {
		sh.SetTerminal(term)
	}

	switch {
	case opts.Command != "":
		if len(args) > 0 {
			sh.SetArgs(args[0], args[1:]...)
		}
		sh.Run(opts.Command, sio)
	case len(args) > 0:
		if _, err := sh.RunFile(args[0], args[1:], sio); err != nil {
			fmt.Fprintf(os.Stderr, "smsh: %s: %v\n", args[0], err)
			os.Exit(127)
		}
	default:
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			repl(sh, term, sio)
		} else {
			data, _ := io.ReadAll(os.Stdin)
			sh.Run(string(data), sio)
		}
	}
	sh.RunExitTrap(sio)
	os.Exit(sh.Status())
}
