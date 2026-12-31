# smsh - a builtin-only shell

`smsh` is a small shell, similar in spirit to ksh, written in pure Go.
Like busybox it has every command built in -- but unlike busybox it goes
one step further: it **never calls exec**. It can open, read, and write
files, but it cannot start external processes. Everything a script runs
is a builtin, and pipelines are wired together in-process with goroutines.

Command-line flags of the individual builtins are parsed with
[github.com/pborman/options](https://github.com/pborman/options), so every
builtin gets consistent option handling and auto-generated usage text
(try `ls -Z` to see one).

The shell itself lives in the importable package
`github.com/goexvi-ctrl/smsh/shell`; `main.go` is just a thin command-line
front end over it.

## Building

    go install github.com/goexvi-ctrl/smsh@latest

or, in a copy of the source,

    go build -o smsh .
    go test ./...

It runs on macOS, Linux and iOS. It does not build on Windows.

## Usage

    smsh                      # interactive prompt (when stdin is a tty)
    smsh script.sh [args...]  # run a script
    smsh -c 'command'         # run a one-liner
    smsh < script.sh          # run a script from stdin

Shell options: `-e` (errexit), `-x` (xtrace), `-u` (nounset), `-f` (noglob) and
`-o pipefail`, also settable at runtime with `set -e` etc.

Run `help` inside the shell for the full list of builtins.

## Using it as a library

Because it never execs, the shell is safe to embed: scripts can only reach
the builtins you allow and the files the process can already touch.

    import "github.com/goexvi-ctrl/smsh/shell"

    sh := shell.New()
    sh.SetOptions(shell.Options{Errexit: true})
    sh.SetArgs("job", "arg1", "arg2")

    var out strings.Builder
    status := sh.Run(`echo "$1 of $#"`, shell.NewIO(nil, &out, os.Stderr))

Main entry points:

    shell.New()                       a shell seeded from the environment
    shell.NewIO(in, out, err)         stream set (nil means empty/discard)
    shell.StdIO()                     the process streams
    sh.Run(src, io) int               run shell source, return the status
    sh.RunFile(path, args, io)        run a script file
    sh.REPL(io)                       interactive loop with $PS1/$PS2
    sh.LineREPL()                     the same, fed one line at a time
    sh.Complete(line)                 what a tab at the end of line can add
    sh.SetOptions / sh.Options        the -e -x -u -f flags
    sh.SetArgs / sh.Args              $0 and the positional parameters
    sh.Var / SetVar / Export / Unset  shell variables
    sh.Status / sh.Exited             result of the last run
    sh.RunStartup(io)                 run $HOME/.smshrc, before the first command
    sh.RunExitTrap(io)                run the EXIT trap when finishing
    sh.SetDir / Dir / Path            a working directory of the shell's own
    sh.SetContext / Context           what ends the shell and all it runs
    sh.Interrupt()                    stop the running command, as ^C does
    sh.SetTerminal(t)                 a screen and a keyboard for more

You can add commands of your own, which then behave like any other builtin
(redirectable, pipeable):

    shell.RegisterBuiltin("greet", "say hello",
        func(s *shell.Shell, sio *shell.IO, args []string) int {
            fmt.Fprintf(sio.Out(), "hello, %s\n", strings.Join(args, " "))
            return 0
        })

A `*Shell` carries mutable state and is not safe for concurrent use, except
that `Interrupt` may be called from any goroutine.  The builtin table is
package-global, so register before starting a shell.

Several shells can run in one process.  `SetDir` gives each a working
directory of its own; without it a shell uses the process's, and `cd` changes
that for everybody.  A builtin of yours that opens files should open
`s.Path(name)`, and one that waits for something other than its streams should
watch `s.Context()`, or `Interrupt` cannot stop it.  That context is also done
once the command has written to a pipe whose reader is gone, which ends its
stage of the pipeline as `SIGPIPE` would.

A command stops at an interrupt where it next reads, writes or starts another
command.  If your reader waits for a user, make its `Read` fail at an
interrupt; `REPL` takes `shell.ErrInterrupted` from it as a `^C` at the prompt.
`terminal.go` does this for the smsh command.  EXIT traps run after an
interrupt, and another one stops them.

`Complete` is for a host with an input line of its own.  Give it the line up to
the cursor, or for a `LineREPL` call that one's `Complete`, which knows the
lines before.  Put `Insert` in at the cursor, and if that is empty show `Names`:

    c := repl.Complete("cat My")      // c.Insert is "\ Documents/"

It completes commands, files and variables, runs nothing, and like the other
methods must not be called while a command runs.

`more` needs a `shell.Terminal`: the size of the screen, and the keys as they are
pressed even if its input is a pipe.  Give one to `SetTerminal`.  Without it
`more` copies its input like `cat`, which is what you want where the output goes
to a view that scrolls.  `terminal.go` has the one of the smsh command.

## What it supports

Variables, quoting, pipes, redirection, here documents, `if`, `case`, `for`,
`while`, `until`, functions, aliases, arithmetic, command substitution and file
name patterns, with about eighty builtin commands. [MANUAL.md](MANUAL.md)
describes all of it, with examples, and lists the differences from ksh.

## Deliberate limits

- **No exec, ever.** A command that is not built in can only be a shell script
  in a directory of `$PATH`, which smsh runs itself; any other fails with status
  127. `exec` with
  arguments is refused; `exec` with only redirections works.
- `grep` patterns are Go/extended regexps (no BRE mode).
- File-descriptor redirection is limited to fds 0, 1, 2.
- Background jobs are goroutines: there is no job control, `$!` is always 0.
- `readonly` is accepted but not enforced; `typeset` flags are ignored.
- No `[[ ]]`, no `(( ))`, no arrays, no process substitution.
- The umask is that of the process, so two shells in one program share it. So
  is the current directory, unless the host calls `SetDir`.

## Layout

    main.go                entry point, -c / script / interactive REPL
    terminal.go            ^C at the terminal, and its keys for more
    shell/api.go           the exported API (New, IO, Run, REPL, ...)
    shell/startup.go       $HOME/.smshrc
    shell/script.go        scripts found along $PATH
    shell/context.go       working directory, context and interrupt
    shell/complete.go      completion of the word before the cursor
    shell/lex.go           tokenizer (quotes, operators, heredocs)
    shell/alias.go         aliases
    shell/parse.go         recursive-descent parser -> AST (ast.go)
    shell/expand.go        word expansion: parameters, substitution, splitting
    shell/arith.go         $(( )) evaluator
    shell/pattern.go       shell pattern matcher and globbing
    shell/exec.go          AST interpreter, pipelines, redirections
    shell/shell.go         shell state (variables, functions, options)
    shell/builtin*.go      the builtin commands
