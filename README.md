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

The shell itself lives in the importable package `smsh/shell`; `main.go` is
just a thin command-line front end over it.

## Building

    go build -o smsh .
    go test ./...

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

Ordinary POSIX-style shell scripts run unchanged as long as they stick to
the builtin command set:

- Simple commands, pipelines (`|`), lists (`;` `&` `&&` `||`), `!` negation
- `if`/`elif`/`else`, `while`, `until`, `for`, `case` (with `|` patterns),
  `{ ...; }` groups, `( ... )` subshells
- Functions (`name() ...` and ksh-style `function name ...`), `local`,
  `return`, recursion
- Quoting: `'...'`, `"..."`, backslash, line continuations
- Parameter expansion: `$var`, `${var}`, `${var:-d}`, `${var:=d}`,
  `${var:+d}`, `${var:?msg}`, `${#var}`, `${var#pat}`, `${var##pat}`,
  `${var%pat}`, `${var%%pat}`, positionals, `$@ $* $# $? $$ $0 $! $-`
- Command substitution `$(...)` and backticks, arithmetic `$((...))`
  (full C-style operator set including assignment, `?:`, `++`/`--`)
- Field splitting with custom `IFS`; proper `"$@"` semantics
- Globbing: `*`, `?`, `[...]`, `[!...]` (unmatched patterns stay literal)
- Redirections: `<`, `>`, `>>`, `>|`, `<>`, `2>`, `>&2`, `2>&1`, `<&-`,
  heredocs `<<` and `<<-` (with quoted-delimiter suppression),
  `exec > file` to redirect the shell itself
- Tilde expansion, `~user`
- Background jobs with `&` and `wait` (goroutines, no job control)
- `set -e -x -u -f`, `trap ... EXIT`, `eval`, `.`/`source`, `getopts`,
  `read` (with `-r`/`-p` and IFS-aware field assignment)

### Builtins

Shell: `: true false cd pwd echo printf exit return break continue shift
set export readonly unset local typeset read eval source . test [ type
command exec trap wait umask getopts help`

Utilities: `ls cat cp mv rm mkdir rmdir touch ln chmod grep head tail wc
sort uniq tr cut tee basename dirname seq sleep env date which fmt cfmt sh smsh`

`fmt` fills paragraphs with the options and the output of the macOS `fmt`,
so vi's `!}fmt` works; the package comment of `shell/textfmt` lists the few
differences.

`cfmt` is [github.com/pborman/cfmt](https://github.com/pborman/cfmt): it
fills the comment block at the start of its input to `-n N` columns (80)
and copies the rest through, so vi's `!}cfmt` works; its `--spell` (which
runs `aspell`) is left out.

## Deliberate limits

- **No exec, ever.** Unknown commands fail with status 127. `exec` with
  arguments is refused; `exec` with only redirections works.
- `grep` patterns are Go/extended regexps (no BRE mode).
- File-descriptor redirection is limited to fds 0, 1, 2.
- Background jobs are goroutines: there is no job control, `$!` is always 0.
- `readonly` is accepted but not enforced; `typeset` flags are ignored.
- No aliases, no `[[ ]]`, no arrays, no process substitution.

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
