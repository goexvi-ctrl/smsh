# The smsh manual

smsh is a shell in the style of ksh. Its commands are all built in: it reads,
writes and creates files, but it never starts another program. That lets it
run where no program can be started, such as inside an iPad app.

If you write shell scripts already, read [Differences from
ksh](#differences-from-ksh) first. The [list of commands](#the-commands) gives
the options that each one has.

*  [Running smsh](#running-smsh)
*  [Commands, pipes and lists](#commands-pipes-and-lists)
*  [Control statements](#control-statements):
   [`if`](#if), [tests](#tests), [`case`](#case), [`for`](#for),
   [`while` and `until`](#while-and-until),
   [`break` and `continue`](#break-and-continue)
*  [Functions](#functions)
*  [Scripts as commands](#scripts-as-commands)
*  [Quoting](#quoting)
*  [Variables](#variables)
*  [Arithmetic](#arithmetic)
*  [Command substitution](#command-substitution)
*  [File name patterns](#file-name-patterns)
*  [Redirection](#redirection)
*  [Shell options and traps](#shell-options-and-traps)
*  [The commands](#the-commands)
*  [Differences from ksh](#differences-from-ksh)

## Running smsh

    smsh                              read commands from the terminal
    smsh script [argument ...]        run a script
    smsh -c 'commands' [name [argument ...]]
    smsh < script                     run a script from standard input

The options `-e`, `-f`, `-u` and `-x` go before the rest, and are described
under [Shell options](#shell-options-and-traps). With `-c`, the first word
after the commands is `$0` and the others are `$1`, `$2` and so on.

At the terminal, smsh prints the prompt `smsh$ ` and runs each line as you
type it. When a line leaves something open, such as a quotation mark or an
`if` without its `fi`, the prompt changes to `> ` until it is closed. The
prompts are the variables `PS1` and `PS2`, printed as they are. End with
`exit` or `^D`. There is no command history or line editing.

`^C` stops the command that is running, or drops the line you are typing, and
you get a new prompt. `$?` is then 130. Commands running in the background
carry on. In a script, `^C` ends smsh.

### The startup file

At the terminal, smsh first runs the commands in `.smshrc` in your home
directory, if there is such a file. It is the place to set `PATH` and `PS1`
and to define the functions you use often:

    PATH=$HOME/bin:$HOME/work/tools:.
    PS1='$ '
    lsl() { ls -l "$@"; }

The file needs no `#!` line. An `exit` in it ends the file and not smsh.
Scripts, `smsh -c` and a nested `sh` do not read it.

### In GoVi

GoVi on the iPad uses smsh for everything that vi asks of a shell:

*  `:!command` runs one command line and shows its output.
*  `:%!sort` replaces the lines with the output of the command.
*  `!Gsh` runs the lines from the cursor to the end of the file as a script,
   and replaces them with what it prints. `!!sh` does it for one line and
   `!}sh` for a paragraph.
*  `:shell` opens a pane where you type one command after another.

`^C` stops a command here too, and the text a filter was working on stays as it
was. In the `:shell` pane there is also a Stop button.

GoVi reads [`.smshrc`](#the-startup-file) for each of them, so the `PATH` and
the functions in it work in `:!` commands too. Only `:shell` shows what the file
prints and the errors in it.

Each `:!` command and filter has a shell of its own, so a variable set in one
is gone in the next. In `:shell`, variables, functions and the directory last
until you leave.

## Commands, pipes and lists

A command is a name followed by its arguments, separated by blanks. It ends
at the end of the line or at a `;`. A backslash at the end of a line continues
the command on the next one. A `#` at the start of a word begins a comment.

Every command has an exit status: 0 for success, and anything else for
failure. `$?` is the status of the last command.

| Form | Meaning |
|---|---|
| `a \| b` | `b` reads what `a` prints; the status is that of `b` |
| `a && b` | run `b` only if `a` succeeded |
| `a \|\| b` | run `b` only if `a` failed |
| `! a` | run `a` and reverse its status |
| `a &` | run `a` in the background; `wait` waits for all such commands |
| `{ a; b; }` | treat the commands as one, for a pipe or a redirection |
| `( a; b )` | the same in a subshell, a copy of the shell |

What a subshell does to variables, functions and the current directory is
undone at the `)`. The braces of `{ }` are words, so they need a blank after
`{` and a `;` or a new line before `}`.

```sh
mkdir -p work && cd work
{ echo pear; echo apple; } | sort
(cd /; pwd)
false || echo "that failed"
```

prints

```text
apple
pear
/
that failed
```

The last command of a pipe runs in the shell itself and the others in
subshells, as in ksh. So `echo a b | read x y` sets `x` and `y`.

A command that writes to a pipe after its reader has ended is ended too,
without a message, and so is the whole part of the pipe it belongs to.
`while :; do echo y; done | head -n 1` prints one `y` and stops. What comes
after the pipe runs as usual.

## Control statements

The words `if`, `then`, `do`, `done` and the rest are recognized only where a
command could start. That is why there is a `;` or a new line before `then`
and `do`. These are the same statement:

    if [ -f notes.txt ]; then cat notes.txt; fi

    if [ -f notes.txt ]
    then
        cat notes.txt
    fi

Each statement can be piped or redirected as a whole, as in
`for ...; done | sort` or `while ...; done < file`.

### if

    if commands
    then commands
    elif commands
    then commands
    else commands
    fi

`if` runs the first commands. If the last of them succeeds, the `then` part
runs. Otherwise each `elif` is tried in turn, and `else` runs if none
succeeded. `elif` and `else` can be left out.

```sh
echo "milk 2" > list
if grep -q bread list; then
    echo "have bread"
elif grep -q milk list; then
    echo "only milk"
else
    echo "nothing"
fi
```

prints

```text
only milk
```

Any command can be the condition. For comparisons there is `[`.

### Tests

`[ expression ]` succeeds if the expression is true. `[` is a command, so
there must be blanks around it, before the `]` and between all the parts.
`test expression` is the same command without the bracket. ksh's `[[ ]]` does
not exist in smsh.

| Expression | True if |
|---|---|
| `string`, `-n string` | the string is not empty |
| `-z string` | the string is empty |
| `a = b`, `a != b` | the strings are the same, or differ (`==` is `=`) |
| `a \< b`, `a \> b` | the string sorts before, or after; the backslash is needed |
| `m -eq n` | the numbers are equal; also `-ne` `-lt` `-le` `-gt` `-ge` |
| `-e file` | the file exists |
| `-f file`, `-d file` | it is a regular file, or a directory |
| `-L file`, `-h file` | it is a symbolic link |
| `-s file` | it is not empty |
| `-r file`, `-w file`, `-x file` | someone has permission to read, write or execute it |
| `-p`, `-S`, `-b`, `-c` | it is a pipe, a socket, a block or a character device |
| `a -nt b`, `a -ot b` | file `a` is newer, or older, than `b` |
| `a -ef b` | both names are the same file |
| `! expr` | the expression is false |
| `x -a y`, `x -o y` | both are true, or either is |

Put quotation marks around variables: `[ "$x" = yes ]`. Without them an empty
`x` leaves `[ = yes ]`, which is an error.

`-r`, `-w` and `-x` look only at the permission bits, for anyone. They do not
ask whether you in particular may open the file.

### case

    case word in
    pattern) commands ;;
    pattern | pattern) commands ;;
    *) commands ;;
    esac

`case` compares the word with each pattern from the top and runs the commands
of the first that matches. The patterns are those of [file
names](#file-name-patterns), except that `*` and `?` also match a `/` and a
leading dot. `*)` matches whatever is left. The last `;;` may be left out.

```sh
for f in main.go notes.txt Makefile; do
    case $f in
    *.go)          echo "$f: Go" ;;
    *.txt | *.md)  echo "$f: text" ;;
    [A-Z]*)        echo "$f: starts with a capital" ;;
    *)             echo "$f: something else" ;;
    esac
done
```

prints

```text
main.go: Go
notes.txt: text
Makefile: starts with a capital
```

### for

    for name in word ...
    do commands
    done

runs the commands once for each word, with the variable `name` set to it. The
words are expanded first, so they can be file name patterns, variables or the
output of a command. Without `in word ...`, `for` goes through `$1`, `$2` and
the rest.

```sh
touch a.txt b.txt
for f in *.txt; do
    mv "$f" "${f%.txt}.md"
done
ls
for i in $(seq 3); do
    echo "$i squared is $((i * i))"
done
```

prints

```text
a.md
b.md
1 squared is 1
2 squared is 4
3 squared is 9
```

A pattern that matches no file stays as it is, so in an empty directory the
first loop would run once with `f` set to `*.txt`. The form
`for ((i = 0; i < 3; i++))` does not exist; use `seq`, or `while`.

### while and until

    while commands
    do commands
    done

`while` repeats its body as long as the commands after `while` succeed.
`until` is the same with the condition reversed: it repeats as long as they
fail.

```sh
n=3
while [ $n -gt 0 ]; do
    echo $n
    n=$((n - 1))
done
until [ $n -ge 2 ]; do
    n=$((n + 1))
done
echo "n is $n"
```

prints

```text
3
2
1
n is 2
```

To go through a file line by line, read it with `read`:

```sh
printf 'ann 31\nbob 27\n' > ages
while read -r name age; do
    echo "$name is $age"
done < ages
```

prints

```text
ann is 31
bob is 27
```

`^C` stops a loop that never ends. The usual cause is a counter that does not
change. In particular `((n--))`, which counts in
ksh, does nothing in smsh except report an error. Write `n=$((n - 1))`.

### break and continue

`break` leaves the loop it is in, and `continue` goes on to the next round.
`break 2` and `continue 2` mean the loop around that one, and so on.

```sh
for i in 1 2 3 4 5; do
    [ $i = 2 ] && continue
    [ $i = 4 ] && break
    echo $i
done
```

prints

```text
1
3
```

## Functions

    name() { commands; }
    function name { commands; }

The two forms are the same. A function is called like a command, and inside it
`$1`, `$2`, `$#` and `$@` are its own arguments. `return n` leaves it with
status `n`; without `return`, the status is that of its last command.

Variables in a function are those of the shell, unless `local` (or `typeset`)
declares them. `local` works only in a function.

```sh
total=10
sum() {
    local total=0 n
    for n in "$@"; do total=$((total + n)); done
    echo $total
}
sum 1 2 3
echo $total
```

prints

```text
6
10
```

A function with the name of a builtin command replaces it. `command name`
runs the builtin. `unset -f name` removes a function.

## Scripts as commands

A shell script can be run by its name. When a command is neither a function
nor a builtin, smsh looks in each directory of `PATH` for a file with that
name, and then for one with `.sh` added. The first that is a shell script runs.

```sh
mkdir tools
cat > tools/greet.sh <<'END'
#!/bin/sh
echo "Hello, ${1:-you}."
END
PATH=$PATH:tools
greet Ann
type greet
```

prints

```text
Hello, Ann.
greet is tools/greet.sh
```

The file has to start with `#!` and the name of a shell, as in `#!/bin/sh` or
`#!/usr/bin/env bash`; a line with only `#!` will do. Whichever shell it names,
smsh runs it. The file does not have to be executable.

`PATH` is a list of directories separated by colons. smsh takes over the one
from its environment, or else starts with `$HOME/bin:.`, your own `bin` and the
current directory. A name with a slash, such as `./greet` or `tools/greet`, is
used as it is, without `PATH`.

The script runs in this shell, as with `.`: the variables and functions it
sets, and the directory it changes to, are still there afterwards. `exit`
ends only the script. Its arguments, the options it sets and its EXIT trap are
its own too. To keep a script from changing anything, run it with
[`sh`](#sh) or in `( )`.

## Quoting

| Form | Meaning |
|---|---|
| `'text'` | exactly this text; it cannot contain a `'` |
| `"text"` | `$`, `` ` `` and `\` keep their meaning, but the result is one word |
| `\c` | the character `c` itself |

Outside quotation marks, the value of a variable is split into words at
blanks, tabs and new lines, and each word is then a file name pattern. That is
seldom wanted for a file name, so write `"$file"`.

```sh
f='my file'
for w in $f; do echo "<$w>"; done
for w in "$f"; do echo "<$w>"; done
```

prints

```text
<my>
<file>
<my file>
```

The variable `IFS` holds the characters to split at.

## Variables

`name=value` sets a variable, with no blanks around the `=`. `$name` or
`${name}` is its value. A variable that was never set is empty. `unset name`
removes it.

`export name=value` also passes the variable on to scripts run with `sh`.
Assignments before a command, as in `LANG=C sh script`, hold for that command
only and are passed to it.

| Form | Value |
|---|---|
| `${x:-word}` | `x`, or `word` if `x` is unset or empty |
| `${x:=word}` | the same, and sets `x` to `word` |
| `${x:+word}` | `word` if `x` is set and not empty, otherwise nothing |
| `${x:?message}` | `x`, or stop with the message if it is unset or empty |
| `${#x}` | the number of characters in `x` |
| `${x#pattern}`, `${x##pattern}` | `x` without the shortest, or longest, match at the start |
| `${x%pattern}`, `${x%%pattern}` | `x` without the shortest, or longest, match at the end |

Without the colon, the first four look only at whether `x` is set.

```sh
p=/home/ann/notes.tar.gz
echo "${p##*/}" "${p%/*}" "${p%.gz}" "${p%%.*}"
echo "${editor:-vi}" "${#p}"
```

prints

```text
notes.tar.gz /home/ann /home/ann/notes.tar /home/ann/notes
vi 22
```

These are set by the shell:

| Name | Value |
|---|---|
| `$1` ... `$9`, `${10}` ... | the arguments |
| `$#` | the number of arguments |
| `"$@"` | all the arguments, each as a word of its own |
| `"$*"` | all the arguments as one word |
| `$0` | the name of the script |
| `$?` | the status of the last command |
| `$-` | the shell options in effect |
| `$$` | the process number, in GoVi that of the app |
| `$RANDOM` | a random number below 32768 |
| `$PATH` | where to look for [scripts](#scripts-as-commands) |
| `$PWD`, `$OLDPWD` | the current directory, and the one before the last `cd` |

`set -- a b c` replaces the arguments, and `shift` drops the first.

## Arithmetic

`$((expression))` is the value of an integer expression. Variables need no `$`
in it, and one that is not a number counts as 0. The operators are those of C,
with their precedence:

    + - * / %    == != < <= > >=    && || !    & | ^ ~ << >>    ?:    ,
    = += -= *= /= %= &= |= ^= <<= >>=    ++ --    ( )

Numbers can be written in hexadecimal (`0x1f`) and in octal (`017`), so a
leading zero matters: `010` is 8.

```sh
x=7
echo $((x / 2)) $((x % 2)) $(((x + 1) * 10)) $((x > 5 ? 1 : 0))
echo $((x += 3)) $x
```

prints

```text
3 1 80 1
10 10
```

There are no fractions and there is no `**`. In a script that is not
interactive, an error such as a division by zero ends the script.

## Command substitution

`$(commands)` is what the commands print, without the new lines at the end.
The older form `` `commands` `` does the same. The commands run in a subshell.

```sh
printf 'one\ntwo\n' > f
echo "f has $(wc -l < f | tr -d ' ') lines"
```

prints

```text
f has 2 lines
```

## File name patterns

A word with one of these characters outside quotation marks is replaced by the
names of the files that match it, in order.

| Pattern | Matches |
|---|---|
| `*` | any characters, or none |
| `?` | one character |
| `[abc]`, `[a-z]` | one of these characters |
| `[!abc]` | one character that is not one of these |

A `*` does not match a `/` or the dot at the start of a name. If nothing
matches, the word stays as it is. `~` at the start of a word is your home
directory, and `~name` is that of the user `name`. The form `{a,b}` is not
expanded.

## Redirection

| Form | Meaning |
|---|---|
| `< file` | read from the file |
| `> file`, `>\| file` | write to the file, which is emptied first |
| `>> file` | add to the end of the file |
| `2> file`, `2>> file` | the same for error messages |
| `2>&1` | send error messages where the output goes |
| `>&2` | send the output where error messages go |
| `<> file` | read from the file, and create it if it is missing |
| `<< word` | read the lines that follow, up to a line that is just `word` |

Redirections are applied from left to right, so to put output and errors in
one file write `> file 2>&1`. Only standard input, output and error (0, 1 and
2) can be redirected. `/dev/null` throws away what is written to it.

In the lines after `<< word`, variables and `$( )` are expanded unless the
word is quoted, as in `<< 'END'`. With `<<-` the tabs at the start of each
line are dropped.

```sh
who=Ann
cat << END
Dear $who,
2 and 2 is $((2 + 2)).
END
```

prints

```text
Dear Ann,
2 and 2 is 4.
```

`exec > file`, with no command, redirects the rest of the script.

## Shell options and traps

`set -e` turns an option on and `set +e` turns it off. They can also be given
when smsh starts.

| Option | Effect |
|---|---|
| `-e` | end the script when a command fails, except in a condition or before `&&` or `\|\|` |
| `-f` | do not expand file name patterns |
| `-u` | treat the use of an unset variable as an error |
| `-x` | print each command before it runs, after a `+` |

`trap 'commands' EXIT` runs the commands when the shell ends, however it ends.
It is the place to remove a temporary file. A subshell and a nested `sh` have
an EXIT trap of their own, and so do a background command and each part of a
pipe but the last. `trap - EXIT` removes it. Traps for signals can be
set but never run, but the EXIT trap does run when `^C` ends a subshell, a
nested `sh` or a `:!` command in GoVi. A second `^C` stops the trap. The trap
also runs when a subshell or a nested `sh` ends because nobody reads its pipe.

```sh
trap 'rm -f tmp; echo cleaned up' EXIT
echo data > tmp
cat tmp
exit 0
```

prints

```text
data
cleaned up
```

## The commands

`help` lists them. A command given an option it does not have prints the ones
it has. Single letters can be combined, as in `ls -la`. Options come before
the file names.

### Commands of the shell

| Command | What it does |
|---|---|
| `:`, `true`, `false` | do nothing, and succeed (`false` fails) |
| `. file [argument ...]`, `source` | run a script in this shell, so that what it sets stays set |
| `break`, `continue` | [leave a loop, or start its next round](#break-and-continue) |
| `cd [directory]` | change the current directory; `cd` alone goes home, `cd -` goes back |
| `command name` | run the builtin or the script even if a function has its name; `-v` prints the name, or the file of the script, if it exists |
| `echo [-n] [-e] ...` | print the arguments; `-n` without a new line, `-e` with escapes such as `\t` |
| `eval ...` | run the arguments as a command line |
| `exec` | [redirect the rest of the script](#redirection); it cannot run a program |
| `exit [n]` | end the shell with status `n` |
| `export [name[=value]]` | [pass a variable on](#variables); alone or with `-p`, list those passed on |
| `getopts letters name` | [read the script's options](#reading-options) |
| `help` | list the commands |
| `local`, `typeset` | [declare the variables of a function](#functions) |
| `printf format ...` | print by a format, with `%s %d %i %u %o %x %X %c %e %f %g %b %%`, widths and precisions |
| `pwd` | print the current directory |
| `read [-r] [-p prompt] [name ...]` | read a line and split it among the variables; the last gets the rest; without a name, `REPLY` |
| `readonly name[=value]` | the same as `export`; the variable can still be changed |
| `return [n]` | leave a function or a script run with `.` |
| `set` | set [options](#shell-options-and-traps) or [arguments](#variables); alone, list the variables |
| `sh`, `smsh` | [run a script in a new shell](#sh) |
| `shift [n]` | drop the first `n` arguments |
| `test`, `[` | [compare strings, numbers and files](#tests) |
| `trap` | [run commands at the end](#shell-options-and-traps); alone, list the traps |
| `type name` | say whether a name is a function, a builtin or a script |
| `umask [mode]` | show or set the permissions that new files do not get, in octal |
| `unset [-v] [-f] name` | remove a variable or a function |
| `wait` | wait for the commands started with `&` |

### Commands for text

They read the files named, or standard input if there are none. `-` as a file
name is standard input.

| Command | What it does |
|---|---|
| `cat [-n]` | print the files one after another; `-n` numbers the lines |
| `cfmt [-n width] [-d mark]` | re-fill the comment (`//`, `#` or `-- `) at the start of standard input to 80 columns, and copy the rest; directives such as `//go:generate` and a `#!` line at the start stay as they are |
| `cut -f list [-d char]`, `cut -c list` | print some fields or characters of each line; the list is like `1,3-5,7-`, and fields are separated by tabs or by `char` |
| `fmt` | fill paragraphs; `fmt -72` to 72 columns, and `fmt -h` lists the options |
| `grep [-cFilnqv] pattern` | print the lines that match: `-c` count them, `-F` plain text and not a pattern, `-i` ignore case, `-l` only the names of the files, `-n` line numbers, `-q` print nothing, `-v` the lines that do not match |
| `head [-n lines]` | print the first 10 lines, or as many as given |
| `sort [-nru]` | sort the lines: `-n` by number, `-r` in reverse, `-u` each line once |
| `tail [-n lines]` | print the last 10 lines, or as many as given |
| `tee [-a] file ...` | copy standard input to the files and to the output; `-a` adds to the files |
| `tr [-s] set1 set2`, `tr -d set1` | on standard input, replace the characters of one set with those of the other, or delete them; `-s` prints a repeated character once |
| `uniq [-cdu]` | drop repeated neighboring lines: `-c` with counts, `-d` only repeated ones, `-u` only the others |
| `wc [-clw]` | count lines, words and bytes: `-l`, `-w` and `-c` choose |

The patterns of `grep` are Go's [regular
expressions](https://pkg.go.dev/regexp/syntax), close to those of `grep -E`:
write `a|b` and `(ab)+` without backslashes. A set of `tr` can have ranges
(`a-z`) but not classes: `tr '[:lower:]' '[:upper:]'` gives wrong text without
an error. Write `tr a-z A-Z`.

### Commands for files

| Command | What it does |
|---|---|
| `basename path [suffix]` | the last part of the path, without the suffix |
| `chmod mode file ...` | set the permissions; the mode is octal, such as 644 |
| `cp [-fr] file ... target` | copy; `-r` (or `-R`) for directories, in which symbolic links are copied as links, and FIFOs and devices not at all |
| `dirname path` | the path without its last part |
| `ln [-fs] file name` | make a link; `-s` a symbolic one, `-f` replacing what is there |
| `ls [-adl] [file ...]` | list, one name to a line: `-a` with names that start with a dot, `-d` a directory itself, `-l` with permissions, size and time |
| `mkdir [-p] directory ...` | create directories; `-p` with those above, and without complaint if they exist |
| `mv file ... target` | rename, or move into a directory; it replaces an existing file without asking. To another volume it copies, with modes and modification times, and deletes the original once the copy is complete |
| `rm [-fr] file ...` | delete, without asking: `-r` (or `-R`) directories and all that is in them, `-f` no complaint about missing files |
| `rmdir directory ...` | delete empty directories |
| `touch [-c] file ...` | set the time to now, and create the file if it is missing unless `-c` is given |

### Other commands

| Command | What it does |
|---|---|
| `date [-u] [+format]` | the date and time; `-u` in UTC. The format has `%Y %y %m %d %e %H %M %S %a %A %b %B %T %D %F %Z %j %s %N %n %t %%` |
| `env [name=value ...] [command]` | run a builtin or a script with these variables, or list the exported ones |
| `seq [first [step]] last` | print the whole numbers from `first` (1) to `last` |
| `sleep seconds` | wait; the number can have a fraction |
| `which name ...` | print the names that are commands or functions, and the files of scripts |

### sh

    sh [-efux] script [argument ...]
    sh [-efux] -c 'commands' [name [argument ...]]
    sh [-efux] [-s argument ...]

`sh` runs a script in a new shell, which gets the exported variables and none
of the functions. Nothing the script does to its variables or its current
directory affects the shell that called it. A script always runs in smsh,
whatever its `#!` line says. With `sh` it needs no such line. `sh` does not
look for the script along `PATH`.

The last form reads the script from standard input. The commands in such a
script have no input of their own, so a `read` in it fails.

### Reading options

`getopts` takes the options of a script one at a time. A letter followed by a
`:` has a value, which is put in `OPTARG`. `OPTIND` is the number of the next
argument.

```sh
set -- -v -o out.txt file1 file2
while getopts vo: opt; do
    case $opt in
    v) echo "verbose" ;;
    o) echo "output to $OPTARG" ;;
    *) echo "usage: ..." >&2; exit 2 ;;
    esac
done
shift $((OPTIND - 1))
echo "files: $*"
```

prints

```text
verbose
output to out.txt
files: file1 file2
```

## Differences from ksh

These parts of ksh do not exist in smsh:

| ksh | In smsh |
|---|---|
| any program: `sed`, `awk`, `find`, `vi` ... | "command not found", status 127 |
| `[[ a = b ]]` | `[ a = b ]`, or `case` to match a pattern |
| `((n++))`, `let` | `n=$((n + 1))` |
| `for ((i = 0; i < 3; i++))` | `for i in $(seq 0 2)` |
| arrays, `x+=text` | none; `x=${x}text` |
| `${x/a/b}`, `${x:1:2}` | none; `tr` and `cut` cover some cases |
| `{a,b}`, `$'\t'`, `<<<`, `<( )`, `&>`, `\|&` | none |
| `2 ** 3`, fractions | none |
| `select`, `print`, `alias`, `time`, `jobs` | none; use `echo` or `printf` for `print` |
| `;&` in `case` | none |
| `set -o name` | the letters `-e -f -u -x` |

`(( ))` is the one to watch for. It is read as two subshells, so `((n++))`
reports that `n++` is not a command and leaves `n` as it was. A `>` in it
creates a file or fails.

These behave differently:

*  `readonly` does not protect a variable.
*  `typeset` ignores its options and works only in a function.
*  `echo` expands escapes such as `\t` only with `-e`.
*  A [script run by its name](#scripts-as-commands) runs in the shell itself, so
   its variables stay set. ksh runs it in a process of its own.
*  A file named to `.` is looked for in the current directory. There is no
   search along `PATH`.
*  Every background command shares the process, so `$!` is always 0 and there
   is no `kill`, `fg` or `^Z`. When smsh ends, so do they.
*  A pipe holds nothing: a write waits until the reader has taken all of it. So
   `{ echo a; echo b >f; } | true` never gets to `f`, where ksh often does.
*  The `umask` belongs to the process: one set in `( )` lasts after it, and
   two shells in one program share it.
*  `^C` does not stop a command that is held up in opening a file, such as a
   FIFO that nothing writes to.
