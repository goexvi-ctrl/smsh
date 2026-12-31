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

Shell options: `-e` (errexit), `-x` (xtrace), `-u` (nounset), `-f` (noglob),
also settable at runtime with `set -e` etc.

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
    sh.SetOptions / sh.Options        the -e -x -u -f flags
    sh.SetArgs / sh.Args              $0 and the positional parameters
    sh.Var / SetVar / Export / Unset  shell variables
    sh.Status / sh.Exited             result of the last run
    sh.RunExitTrap(io)                run the EXIT trap when finishing

You can add commands of your own, which then behave like any other builtin
(redirectable, pipeable):

    shell.RegisterBuiltin("greet", "say hello",
        func(s *shell.Shell, sio *shell.IO, args []string) int {
            fmt.Fprintf(sio.Out(), "hello, %s\n", strings.Join(args, " "))
            return 0
        })

A `*Shell` carries mutable state and is not safe for concurrent use; the
builtin table is package-global, so register before starting a shell.

## What it supports

Variables, quoting, pipes, redirection, here documents, `if`, `case`, `for`,
`while`, `until`, functions, arithmetic, command substitution and file name
patterns, with about sixty builtin commands. [MANUAL.md](MANUAL.md) describes
all of it, with examples, and lists the differences from ksh.

## Deliberate limits

- **No exec, ever.** Unknown commands fail with status 127. `exec` with
  arguments is refused; `exec` with only redirections works.
- `grep` patterns are Go/extended regexps (no BRE mode).
- File-descriptor redirection is limited to fds 0, 1, 2.
- Background jobs are goroutines: there is no job control, `$!` is always 0.
- `readonly` is accepted but not enforced; `typeset` flags are ignored.
- No aliases, no `[[ ]]`, no `(( ))`, no arrays, no process substitution.
- The current directory and the umask are those of the process, so two shells
  in one program share them.
- A running command cannot be interrupted from outside.

## Layout

    main.go                entry point, -c / script / interactive REPL
    shell/api.go           the exported API (New, IO, Run, REPL, ...)
    shell/lex.go           tokenizer (quotes, operators, heredocs)
    shell/parse.go         recursive-descent parser -> AST (ast.go)
    shell/expand.go        word expansion: parameters, substitution, splitting
    shell/arith.go         $(( )) evaluator
    shell/pattern.go       shell pattern matcher and globbing
    shell/exec.go          AST interpreter, pipelines, redirections
    shell/shell.go         shell state (variables, functions, options)
    shell/builtin*.go      the builtin commands
