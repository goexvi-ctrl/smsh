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
*  [Aliases](#aliases)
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

The options `-e`, `-f`, `-u`, `-x` and `-o name` go before the rest, and are
described under [Shell options](#shell-options-and-traps). With `-c`, the first
word after the commands is `$0` and the others are `$1`, `$2` and so on.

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
and to define the functions and the [aliases](#aliases) you use often:

    PATH=$HOME/bin:$HOME/work/tools:.
    PS1='$ '
    alias ll='ls -l'
    lsl() { ls -l "$@" | more; }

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

GoVi reads [`.smshrc`](#the-startup-file) for each of them, so the `PATH`,
the functions and the aliases in it work in `:!` commands too. Only `:shell` shows what the file
prints and the errors in it.

Each `:!` command and filter has a shell of its own, so a variable set in one
is gone in the next. In `:shell`, variables, functions and the directory last
until you leave.

GoVi has no [`more`](#more), since its output is in a view that scrolls. If you
use the same `.smshrc` in another app, this line lets the functions after it
pipe to `more` in both:

    command -v more >/dev/null || alias more=cat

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

## Aliases

    alias name='text' ...

makes `name` short for the text. Where a command could start, smsh replaces the
name by the text when it reads the line, so the text can be a command with
options, several commands, or any other part of a line.

```sh
alias e='echo the word is' dirs='find . -type d | sort'
mkdir -p a/b
e hello
dirs
```

prints

```text
the word is hello
.
./a
./a/b
```

*  An alias works from the next line on, not in the rest of its own line. The
   lines of a function or of an `if` count as one. A function keeps the aliases
   of the time when it was defined. What is in `$( )`, or given to `eval`, is
   read only when it runs, with the aliases that there are then.
*  In its own text the name stands for itself, so `alias ls='ls -F'` works.
*  `\ls` or `'ls'`, with any part of the name quoted, is the command and not the
   alias.
*  If the text ends with a blank, the word after it can be an alias too.
*  An alias has no arguments of its own. For anything that needs `$1`, write a
   [function](#functions).
*  The name can have most signs in it, as in `alias ..='cd ..'`, but not `/`,
   `=`, `$`, quotation marks and those that end a word. A word of the
   language such as `if` cannot be an alias.

`alias` alone lists them, and `unalias name` removes one. [Scripts run by their
name](#scripts-as-commands) and a nested `sh` do not see your aliases, and can
have their own. A file run with `.` sees them.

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
| `$'text'` | this text, in which `\n` is a new line, `\t` a tab, `\'` a `'`, `\\` a `\`, `\e` an escape character, and `\x41`, `\101` and `\u00e9` the characters with these numbers |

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
only and are passed to it. Several on one line are made from left to right, so
`D=$HOME/work F=$D/notes` can use `D` for `F`.

| Form | Value |
|---|---|
| `${x:-word}` | `x`, or `word` if `x` is unset or empty |
| `${x:=word}` | the same, and sets `x` to `word` |
| `${x:+word}` | `word` if `x` is set and not empty, otherwise nothing |
| `${x:?message}` | `x`, or stop with the message if it is unset or empty |
| `${#x}` | the number of characters in `x` |
| `${x#pattern}`, `${x##pattern}` | `x` without the shortest, or longest, match at the start |
| `${x%pattern}`, `${x%%pattern}` | `x` without the shortest, or longest, match at the end |
| `${x/pattern/text}`, `${x//pattern/text}` | `x` with `text` in place of the first match, or of all; without `/text` the match is removed |
| `${x/#pattern/text}`, `${x/%pattern/text}` | the same for a match at the start, or at the end |
| `${x:start}`, `${x:start:length}` | the characters of `x` from `start` on, counted from 0, all or `length` of them |

Without the colon, the first four look only at whether `x` is set. Quotes in
their `word` count, as in `${x:-"two words"}`, but inside double quotes a `'` is
an ordinary character: `"${1:?can't go on without a name}"`. The
[patterns](#file-name-patterns) are those of file names; a match in `/` is
always the longest one.

`start` and `length` are [arithmetic expressions](#arithmetic). A negative one
is counted from the end, and needs a blank after the colon if it comes first:
`${x: -3}`. `"${@:2}"` is all the arguments from the second on.

```sh
p=/home/ann/notes.tar.gz
echo "${p##*/}" "${p%/*}" "${p%.gz}" "${p%%.*}"
echo "${editor:-vi}" "${#p}"
echo "${p/ann/bob}" "${p//\//:}" "${p:6:3}" "${p: -2}"
```

prints

```text
notes.tar.gz /home/ann /home/ann/notes.tar /home/ann/notes
vi 22
/home/bob/notes.tar.gz :home:ann:notes.tar.gz ann gz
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
| `$FOLDERS` | where the links of [addfolder](#addfolder) are, if there is that command |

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
It waits for commands in the background too, as a pipe does, unless their output
goes elsewhere.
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
| `[[:digit:]]`, `[[:alpha:]_]` | one character of a class, or also a `_`; the classes are those of [`tr`](#tr) |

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
| `<<< word` | read `word`, as one line: `read -r first rest <<< "$line"` |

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
| `-o pipefail` | a pipe fails if any command in it does, and not only the last; its status is that of the last one that failed |

The others have names for `-o` too: `errexit`, `noglob`, `nounset` and
`xtrace`. `set -o` alone lists them all. Many scripts begin with
`set -euo pipefail`. A command that ends early because the next one has read
enough, as in `cat file | head -n 1`, has not failed.

`trap 'commands' EXIT` runs the commands when the shell ends, but not when `^C`
or another signal ends the program `smsh` itself. It is the place to remove a
temporary file. A subshell and a nested `sh` have an EXIT trap of their own, and
so do a background command and each part of a pipe but the last. `trap - EXIT`
removes it. Traps for signals can be set but never run, but the EXIT trap does
run when `^C` ends a subshell, a nested `sh` or a `:!` command in GoVi. A second
`^C` stops the trap. The trap also runs when a subshell or a nested `sh` ends
because nobody reads its pipe.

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

A script that others may run at the same time should not choose the name
itself: [`mktemp`](#commands-for-files) finds one that is free, as in
`tmp=$(mktemp)`.

## The commands

`help` lists them. A command given an option it does not have prints the ones
it has. Single letters can be combined, as in `ls -la`. Options come before
the file names.

### Commands of the shell

| Command | What it does |
|---|---|
| `:`, `true`, `false` | do nothing, and succeed (`false` fails) |
| `. file [argument ...]`, `source` | run a script in this shell, so that what it sets stays set |
| `alias [-p] [name[='text'] ...]` | [make a name short for a text](#aliases), or list those that are; `-p` prints them as commands |
| `break`, `continue` | [leave a loop, or start its next round](#break-and-continue) |
| `cd [-LP] [directory]` | [change the current directory](#cd); `cd` alone goes home, `cd -` goes back |
| `command name` | run the builtin or the script even if a function has its name; `-v` prints the name, or the file of the script, if it exists, and for an alias the command that defines it |
| `echo [-n] [-e] ...` | print the arguments; `-n` without a new line, `-e` with escapes such as `\t` |
| `eval ...` | run the arguments as a command line |
| `exec` | [redirect the rest of the script](#redirection); it cannot run a program |
| `exit [n]` | end the shell with status `n` |
| `export [name[=value]]` | [pass a variable on](#variables); alone or with `-p`, list those passed on |
| `getopts letters name` | [read the script's options](#reading-options) |
| `help` | list the commands, with a line about each |
| `local`, `typeset` | [declare the variables of a function](#functions) |
| `printf format ...` | print by a format, with `%s %d %i %u %o %x %X %c %e %E %f %g %G %b %%`, widths and precisions; an argument that is not a number gives a message and status 1 |
| `pwd [-LP]` | print the current directory; `-P` [without symbolic links](#cd) |
| `read [-r] [-p prompt] [name ...]` | read a line and split it among the variables; the last gets the rest; without a name, `REPLY` |
| `readonly name[=value]` | the same as `export`; the variable can still be changed |
| `return [n]` | leave a function or a script run with `.` |
| `set` | set [options](#shell-options-and-traps) or [arguments](#variables); alone, list the variables |
| `sh`, `smsh` | [run a script in a new shell](#sh) |
| `shift [n]` | drop the first `n` arguments |
| `test`, `[` | [compare strings, numbers and files](#tests) |
| `trap` | [run commands at the end](#shell-options-and-traps); alone, list the traps |
| `type name` | say whether a name is an alias, a function, a builtin or a script |
| `umask [mode]` | show or set the permissions that new files do not get, in octal |
| `unalias name ...`, `unalias -a` | remove aliases, or with `-a` all of them |
| `unset [-v] [-f] name` | remove a variable or a function |
| `wait` | wait for the commands started with `&` |

### Commands for text

They read the files named, or standard input if there are none. `-` as a file
name is standard input.

| Command | What it does |
|---|---|
| `base64 [-w width] [file]`, `base64 -d [file]` | write a file as base64, in one line as on macOS (GNU breaks it at 76), or in lines of `width` characters; `-d` (or `-D`) turns base64 back into what it was |
| `cat [-n]` | print the files one after another; `-n` numbers the lines |
| `cfmt [-n width] [-d mark]` | re-fill the comment (`//`, `#` or `-- `) at the start of standard input to 80 columns, and copy the rest; directives such as `//go:generate` and a `#!` line at the start stay as they are |
| `comm [-123] file1 file2` | compare two sorted files: in three columns, the lines only in the first, only in the second, and in both; `-1`, `-2` and `-3` leave a column out, so `-12` prints the lines in both |
| `cut -f list [-d char]`, `cut -c list` | print some fields or characters of each line; the list is like `1,3-5,7-`, and fields are separated by tabs or by `char` |
| `expand [-i] [-t list]` | change tabs to spaces; the tab stops are 8 columns apart, with `-t 4` or `-4` 4 columns, and with `-t 4,8,20` at these; `-i` only at the start of a line |
| `fmt` | fill paragraphs; `fmt -72` to 72 columns, and `fmt -h` lists the options |
| `fold [-bs] [-w width]` | break lines longer than 80 columns, or `width`; `-s` after a blank where there is one, `-b` counting bytes |
| `grep [-cFhHilnoqrRvw] [-A n] [-B n] [-C n] pattern [file ...]`, `grep -e pattern ... [file ...]` | [print the lines that match](#grep): `-c` count them, `-F` plain text and not a pattern, `-i` ignore case, `-l` only the names of the files, `-n` line numbers, `-o` only the parts that match, `-q` print nothing, `-r` search directories, `-v` the lines that do not match, `-w` match whole words |
| `head [-n lines]` | print the first 10 lines, or as many as given |
| `more` | show the text [a screen at a time](#more) |
| `paste [-s] [-d list]` | join the lines of the files side by side with a tab, or in turn with the characters of the list, which can have `\n`, `\t`, `\\` and `\0` (nothing); `-s` puts the lines of each file in one. Each `-` takes the next line of standard input: `ls \| paste - - -` prints three columns |
| `rev` | reverse the characters of each line |
| `sed [-nE] script`, `sed [-nE] -e script ...` | [edit the lines by a script](#sed) and print them; `-n` prints only what the script does, and with `-E` (or `-r`) the patterns are extended ones |
| `sha256sum` | print the SHA-256 checksum of each file, and its name |
| `sort [-bfnru] [-t char] [-k key ...]` | sort the lines: `-n` by number, `-f` ignoring case, `-r` in reverse; `-u` prints only the first of the lines that compare equal. `-k` sorts [by a part of the line](#sort) |
| `tail [-n lines]`, `tail -n +line` | print the last 10 lines, or as many as given; with a `+`, everything from the line with that number on, so `tail -n +2` leaves out the first |
| `tee [-a] [file ...]` | copy standard input to the files and to the output; `-a` adds to the files |
| `tr [-cs] set1 set2`, `tr [-c] -d set1`, `tr [-c] -s set1`, `tr [-c] -ds set1 set2` | on standard input, [replace the characters of one set](#tr) with those of the other, or with `-d` delete them; `-s` prints a repeated character of the last set once; `-c` (or `-C`) takes all characters that are not in `set1` |
| `unexpand [-a] [-t list]` | change the blanks at the start of a line to tabs, and with `-a` or `-t` all runs of two or more that reach a tab stop; `-t` is that of `expand` |
| `uniq [-cdu]` | drop repeated neighboring lines: `-c` with counts, `-d` only repeated ones, `-u` only the others |
| `wc [-clmw]` | count lines, words and bytes: `-l`, `-w` and `-c` choose, and `-m` counts characters, in which a byte that is not UTF-8 is one |

The patterns of `grep` are Go's [regular
expressions](https://pkg.go.dev/regexp/syntax), close to those of `grep -E`:
write `a|b` and `(ab)+` without backslashes.

### Commands for files

| Command | What it does |
|---|---|
| `addfolder [name]`, `addfolder -l`, `addfolder -r folder ...` | on an iPad or iPhone, [get access to another folder](#addfolder), list those you have added, or give some up |
| `basename path [suffix]` | the last part of the path, without the suffix |
| `chmod mode file ...` | set the permissions; the mode is octal, such as 644 |
| `cp [-fr] file ... target` | copy; `-r` (or `-R`) for directories, in which symbolic links are copied as links, and FIFOs and devices not at all |
| `diff [-iqruw] [-U lines] file1 file2` | print the lines that differ, in the formats that `patch` reads: by default as `2,3c2`, with `-u` the unified format with 3 lines around each change, and with `-U` as many as given. `-i` ignores case, `-w` all white space, and `-q` says only that the files differ. Two directories are compared name by name, with `-r` those in them too; a file and a directory, with the file of that name in it. One of the names can be `-` for standard input. The status is 0 for no difference, 1 for some and 2 after an error |
| `dirname path` | the path without its last part |
| `du [-hks] [path ...]` | the disk space that each directory takes with all that is in it, in units of 1024 bytes, as with `-k` (on macOS the unit without `-k` is 512): `-h` prints sizes such as `1.5K` and `12M`, `-s` only the sums for the paths given. A file with several links counts once |
| `find [path ...] [expression]` | [list the files below a directory](#find), all of them or those that pass some tests |
| `ln [-fs] file name` | make a link; `-s` a symbolic one, `-f` replacing a file that is there, but not a directory |
| `ls [-1adFhlRrSt] [file ...]` | [list files and directories](#ls), one name to a line |
| `mkdir [-p] directory ...` | create directories; `-p` with those above, and without complaint if they exist |
| `mktemp [-d] [-t prefix \| template]` | create an empty file that only you can read, or with `-d` a directory, and print its name. It gets a new name in `$TMPDIR`, or in `/tmp`; `-t` chooses how that starts. A template such as `work.XXXXXX` is a name in the current directory in which the `X` at the end, three or more, are replaced |
| `mv [-f] file ... target` | rename, or move into a directory; it replaces an existing file without asking. To another volume it copies, with modes and modification times, and deletes the original once the copy is complete. A symbolic link is moved itself, also when written as `link/` |
| `readlink [-fn] path ...` | print where a symbolic link leads, and fail if it is not one; `-f` prints what `realpath` does, but the last part of the path may be missing, `-n` leaves out the last new line |
| `realpath [path ...]` | the absolute name of a file that exists, without symbolic links, `.` and `..` |
| `rm [-fr] file ...` | delete, without asking: `-r` (or `-R`) directories and all that is in them, `-f` no complaint about missing files |
| `rmdir directory ...` | delete empty directories, but neither a symbolic link nor, for `link/`, the directory it leads to |
| `touch [-c] file ...` | set the time to now, and create the file if it is missing unless `-c` is given |

### Other commands

| Command | What it does |
|---|---|
| `cookies [-v] [-f file] [site [name]]`, `cookies -d ... site [name]`, `cookies -x ...` | [list the cookies in a file, or delete some](#cookies) |
| `curl [option ...] url ...` | [print what a URL names](#curl), or save it, or send something there |
| `date [-u] [+format]` | the date and time; `-u` in UTC. The format has `%Y %y %m %d %e %H %M %S %a %A %b %h %B %T %D %F %Z %j %s %N %n %t %%` |
| `env [name=value ...] [command]` | run a builtin or a script with these variables, or list the exported ones |
| `ftp [-ainvV] [-P port] [[user@]host [port]]`, `ftp [-o file] ftp://host/file` | [get files from an FTP server, and send some](#ftp) |
| `man [-w columns] name ...` | [show the manual page of a command](#man) |
| `open file ...`, `open link ...` | on an iPad or iPhone, [show files, or open links](#open) |
| `pbcopy`, `pbpaste` | on an iPad or iPhone, [copy to the clipboard, and paste from it](#pbcopy-and-pbpaste) |
| `seq [first [step]] last` | print the whole numbers from `first` (1) to `last` |
| `sleep seconds` | wait; the number can have a fraction |
| `wget [option ...] url ...` | [download files](#wget) |
| `telnet host [port]` | [connect to a port of another computer](#telnet), 23 if no port is given |
| `which name ...` | print the names that are commands or functions, the files of scripts and the definitions of aliases |
| `xargs [-0rt] [-n number] [-I text] [command [argument ...]]` | run a builtin or a script, but not a function (without a command, `echo`), with the words of standard input as further arguments, in as many runs as it takes. In the input, quotes and `\` protect blanks. `-0`: a NUL ends each word and nothing is special, for `find -print0`; `-n`: at most so many words to a run; `-I`: a run for each line, which takes the place of `text` in the arguments; `-t`: print the commands too. Each run is on its own, as in `( )`, and has no input. Without any words nothing is run, with or without `-r`. The status is 123 if a run failed |

### curl

`curl` gets what a URL names, and prints it or puts it into a file. It knows
`http`, `https` and `ftp`. Without one of them in the URL it takes `http`, or `ftp` if
the name of the host begins with `ftp.`. An app that has smsh in it may leave out
this command, and `cookies`, `ftp`, `telnet` and `wget` too.

    $ curl -O https://example.com/notes.txt
    $ curl -s https://api.example.com/items | grep name
    $ curl --json '{"name": "x"}' -u me https://api.example.com/items
    $ curl -T notes.txt ftp://me:secret@ftp.example.com/docs/

The options can come after the URL too. These are the ones it has, and they do what
they do in the real curl:

| Option | What it does |
|---|---|
| `-o file`, `-O` | write to this file, or to one with the name at the end of the URL. The first `-o` or `-O` is for the first URL, and so on; `--remote-name-all` is `-O` for all |
| `--output-dir dir`, `--create-dirs` | where to put the files, and create the directories for them |
| `-C offset`, `-C -` | go on at this byte, or where the file ends |
| `-R` | give the file the time that it has on the server |
| `-L` | follow redirections, 50 or as many as `--max-redirs` says |
| `-f` | fail with status 22 if the server answers with an error, such as 404. Without it the page with the error is printed, and the status is 0. `--fail-with-body` does both |
| `-s`, `-S` | print no errors and no progress; with `-S`, errors all the same |
| `-i`, `-I`, `-D file` | print the headers too, or only them, or write those of all URLs to a file |
| `-v` | show the headers in both directions |
| `-w format` | print this at the end. It can have `\n`, `\t` and variables such as `%{http_code}` |
| `-d data` | send data by POST, as a form does. `@file` is what is in the file, without its ends of lines, and `@-` is standard input. `--data-binary` keeps the ends of lines, for `--data-raw` an `@` is nothing special, and `--data-urlencode name=text` encodes the text |
| `--json data` | send JSON |
| `-F name=value` | send a form with files: the value can be `@file`, or `<file` for its text, with `;type=` and `;filename=` after it. `--form-string` takes only text |
| `-G` | put the data of `-d` into the URL |
| `-T file` | send a file, by PUT or FTP; `-` is standard input. `-a` adds to the file, with FTP |
| `-X method`, `-H 'Name: value'`, `-A agent`, `-e url` | set the method, a header, the `User-Agent`, the `Referer`. `-H 'Name:'` takes a header away |
| `-b 'name=value'`, `-b file`, `-c file`, `-j` | send a cookie, or [those in a file](#cookies); write all to a file at the end; leave out those of a session |
| `-u user:password`, `-n` | log in; without the password, curl asks for it. `-n` looks in `~/.netrc` |
| `-r first-last` | get only these bytes |
| `-l` | list only the names in an FTP directory, which a URL with a `/` at its end is |
| `-m seconds`, `--connect-timeout seconds` | the most time for all, or to connect |
| `--retry number` | try again if the server is busy or does not answer in time; `--retry-delay`, `--retry-connrefused` and `--retry-all-errors` say when |
| `-x url`, `--noproxy list` | use this proxy, and not for these hosts |
| `-k`, `--cacert file` | do not check the certificate of the server, or check it by those in a file |
| `-4`, `-6`, `--http1.1`, `--compressed`, `--proto =https` | limits and wishes for the connection |

The variables of `-w` are `http_code`, `content_type`, `errormsg`, `exitcode`,
`filename_effective`, `http_version`, `method`, `num_redirects`, `redirect_url`,
`remote_ip`, `remote_port`, `response_code`, `scheme`, `size_download`, `size_header`,
`size_upload`, `speed_download`, `time_appconnect`, `time_connect`, `time_namelookup`,
`time_starttransfer`, `time_total`, `url` and `url_effective`.

The status tells what went wrong, with the numbers of the real curl: 6 for a host that
is not found, 7 if nothing answers there, 22 for `-f`, 28 if the time is up, 60 for a bad
certificate.

These things differ from the real curl:

*  Headers are printed by name, and not in the order in which the server sent them,
   with a plain end of line and no `\r`. `%{size_header}` counts them like that.
*  `{a,b}` and `[1-9]` in a URL are nothing special, as with `-g`.
*  There is no `~/.curlrc`, and only the Basic way to log in.
*  A file for `-b` that is missing gets a warning, unless it is that of `-c` too. One that
   cannot be read, or has no cookies but something else, is an error, so that `-c` does
   not write over it.
*  After a redirection to another server, `-b 'name=value'` is not sent there.
*  With `--retry` only the last answer is printed. `-D` writes the headers of all.
*  What `-T -` has read from standard input is not kept. If it is needed again, for
   `--retry`, a redirection or a second URL, curl fails with status 65, and does not send
   an empty file. With `-F` and `@-`, all URLs get the same.
*  The progress is one line, and only on a [terminal](#more).

A program from the net is no use to smsh, but a script is: `curl -fsSL url | sh`
runs one. Look at it first.

### wget

`wget` downloads files, each under the name at the end of its URL. One that is there
already stays: the new one is then `name.1`, or `name.2`. It follows redirections, and
when a connection breaks it tries again and goes on where it was, but
not if the host is not found or refuses the connection.

    $ wget https://example.com/big.zip
    $ wget -c https://example.com/big.zip
    $ wget -qO- https://example.com/notes.txt | head

| Option | What it does |
|---|---|
| `-O file` | write everything to this file, in place of what was in it, or with `-` to standard output |
| `-P dir` | put the files into this directory |
| `-c` | go on with a file of which there is a part |
| `-nc` | leave out what is there already |
| `-N` | get only what is newer than the file, has another size, or has no time on the server, and replace it |
| `-i file` | take the URLs from a file, one in a line; `-` is standard input |
| `-q`, `-nv` | print nothing, or a line for each file |
| `-S` | print the headers |
| `--spider` | only look whether it is there |
| `-t number`, `-T seconds` | try so often (20), and give up if nothing comes for so long (900) |
| `-w seconds` | wait between the files |
| `--header line`, `-U agent`, `--referer url` | send this too |
| `--post-data data`, `--post-file file` | send data by POST; with `--method`, another way, the data is that of `--body-data` or `--body-file` |
| `--user name`, `--password password` | log in; otherwise `~/.netrc` is asked |
| `--load-cookies file`, `--save-cookies file` | send [the cookies in a file](#cookies), and write all to a file at the end, in place of what was in it; with `--keep-session-cookies`, those of a session too |
| `--max-redirect number` | follow so many redirections (20) |
| `--no-check-certificate`, `--no-proxy`, `-4`, `-6` | as they say |

The status is 3 if a file cannot be written, 4 if the network fails, 5 for a bad
certificate, 6 if the server wants a login, and 8 if it answers with an error.

There is no `-r`: wget here does not follow the links in a page.

### cookies

Some sites need cookies: you log in, the site sets a cookie, and wants it back with every
request. `curl` and `wget` keep them in a file if you name one. `-c` writes it, and `-b`
reads it, the next time:

    $ curl -c ~/.cookies -d user=me -d password=secret https://example.com/login
    $ curl -b ~/.cookies https://example.com/private

With both, curl begins with the cookies in the file and writes back what has become of
them. `-c` alone begins without any, and **what was in the file is gone**. Without `-b` and
`-c`, curl has no cookies at all; `-b ''` keeps them until this curl ends, for a login that
redirects you. To have them always, put this into `~/.smshrc`:

    alias curl='curl -b ~/.cookies -c ~/.cookies'

`cookies` shows what is in the file, a line for each cookie: the site, the path, the name,
when it expires, and `https` if it goes out only with encryption. A dot before the site
says that all hosts in it get the cookie. `session` is for one that a browser would forget
when it is closed; `curl -j` does not take these from the file.

    $ cookies
    .example.com      /      session  2027-03-01T10:00  https
    shop.example.org  /cart  id       session           -

| Command | What it does |
|---|---|
| `cookies [site]` | list all, or those of this site and the hosts in it |
| `cookies -v [site]` | show the values too. They are left out otherwise, as some are as good as a password |
| `cookies -d site [name]` | delete all of a site and the hosts in it, or those with this name, and print what was deleted |
| `cookies -x` | delete those that have expired |
| `cookies -f file ...` | any of these with another file than `~/.cookies` |

If there are none for the site, the file stays as it was, and the status is 1, or 0 with `-x`. To
delete all, `rm` the file. That makes only your side forget a login: for the site it goes
on until you log out there, or it expires.

A cookie goes only to the site and the path that it is for, and one with `https` in the
list only to `https` URLs, or to your own device. The file has the format `cookies.txt`, which the real `curl` and `wget` use
too. It is written so that only you can read it. Of two commands that write it at the same
time, the last one wins.

### ftp

`ftp host` connects to an FTP server, asks for your name and password, and then takes
commands. `help` lists them. The start of a name is enough if no other has it:

    $ ftp ftp.example.com
    Name (ftp.example.com:me): anonymous
    Password:
    ftp> cd pub
    ftp> ls
    ftp> get notes.txt
    ftp> put report.pdf
    ftp> bye

| Command | What it does |
|---|---|
| `open host [port]`, `user name`, `close`, `quit` | connect, log in, end the connection, and leave; `bye` and `exit` are `quit` |
| `ls [name [file]]`, `nlist` | list a directory, or only the names; also into a file |
| `cd`, `cdup`, `pwd` | change or print the directory on the server |
| `lcd`, `lpwd` | the same here. Only ftp goes there, and not the shell |
| `get name [file]`, `reget` | get a file, or the rest of it; with `-` as the file, show it |
| `put file [name]`, `append` | send a file, or add it to the one there |
| `mget`, `mput`, `mdelete` | get, send or delete several; the names can have `*`, `?` and `[ ]` |
| `delete`, `rename`, `mkdir`, `rmdir` | change what is there |
| `size`, `modtime` | the size of a file, and its time in UTC |
| `ascii`, `binary` | change the ends of lines, for text, or transfer files as they are, which is what ftp does at first |
| `prompt`, `verbose`, `status` | ask or not about each file of `mget` and its like; print what the server says or not; print the settings |
| `quote` | send a command of the protocol |

`-a` logs in as `anonymous`, `-i` asks nothing for `mget` and its like, `-n` does not log
in, `-v` and `-V` print what the server says or not, and `-P` is the port. If `~/.netrc`
has the host, its name and password are used:

    machine ftp.example.com login me password secret

In a script the commands come from a here document. Nothing is asked then. The status
is 1 if one of the commands failed, but those after it are still carried out:

    ftp -n ftp.example.com <<END
    user me secret
    put report.pdf
    END

For one file, `ftp ftp://host/dir/file` is enough. The path of such a URL starts in
the directory where you are after the login; `ftp://host//dir` is `/dir`. This is so
for `curl` and `wget` too.

**FTP encrypts nothing**, not even the password. There is no `ftps` and no `sftp`. `^C`
ends ftp and not only the transfer.

### Proxies

`curl` and `wget` use the proxies in the variables `http_proxy`, `https_proxy` and
`all_proxy`, but not for the hosts in `no_proxy`, which are separated by commas. They
need not be exported. `HTTP_PROXY` in capitals does not count; the others do. None of them
counts for `localhost` and `127.0.0.1`, and FTP uses no proxy, not even that of `-x`.

### pbcopy and pbpaste

`pbcopy` puts its standard input on the clipboard, and `pbpaste` prints the text that
is there:

    $ ls -l | pbcopy
    $ pbpaste > notes.txt
    $ pbpaste | sort | pbcopy

They are the commands of macOS, without their options. Like `addfolder` they are
there only in some apps.

`pbcopy` takes UTF-8 text, 16 MB at most, and otherwise leaves the clipboard as it
was. `pbpaste` adds no new line at the end, and prints nothing if there is no text on
the clipboard, such as when it has a picture. iOS may ask you whether the app
can have what another app has copied. If you say no, `pbpaste` fails.

### open

`open` shows files on the screen, and opens links in the app for them:

    $ open report.pdf photo.jpg
    $ open https://go.dev

What files it can show, and where, is up to the app that the shell is in. It does not
wait until you have closed them. The status is 1 if something could not be opened;
the others are, all the same.

What has the name of a file is a file, even if it looks like a link, and
`file:///path` is one too. There is no `-a` to choose an app. Like `addfolder` the
command is there only in some apps.

### addfolder

An app on an iPad or iPhone can open only its own files, and the folders that you
have chosen for it. `addfolder` lets you choose one, in the dialog of the Files
app. The folder is then there under its name in the app's own folder, for the
shell and for the app, until you give it up:

    $ addfolder
    ~/Downloads -> /private/var/mobile/Containers/Shared/AppGroup/.../Downloads
    $ ls Downloads

Only some apps have the command, and a terminal has no need of it.

| Usage | What it does |
|---|---|
| `addfolder` | choose a folder, and add it under its own name, with `-` in place of blanks |
| `addfolder name` | the same, under this name |
| `addfolder -l` | list the folders added, and where they are |
| `addfolder -r folder ...` | give up folders |

The dialog opens where you last were in it.

`$FOLDERS` is the directory that the links are in, so `ls $FOLDERS/Downloads` works
wherever you are, also if you have set another `HOME`.

`-r` takes the name of a folder, whatever your current directory is:
`addfolder -r Downloads` gives up `$FOLDERS/Downloads`. An argument with a `/`
in it is the path of the link or the real path. Tab completes them all.

The link goes, and the app can no longer open the folder, so first save the files in
it that you are editing. Nothing happens to the folder or what is in it. To add it
again you have to choose it again.

The link is a symbolic link. `rm -r name` and `mv name other` act on the link and
not on the folder, but leave it to `-r` to remove it: the app makes it
again the next time it starts. Commands on what is inside, such as
`rm name/file`, act on the real files.

The long options are `--list` and `--release`.

### cd

`cd` remembers the symbolic links it went through. `pwd` and `$PWD` have them
in the name of the directory, and `cd ..` goes back to where the link is:

```sh
mkdir -p far/away
ln -s far/away near
cd near
basename "$PWD"
cd ..
ls -F
```

prints

```text
near
far/
near@
```

All other commands take `..` for the directory that really is above. After
`cd near`, `ls ..` lists `far`. `cd -P` does the same, and gives the new
directory its name without links, which is also what `pwd -P` prints. `-L` asks
for the usual behavior.

### find

`find` prints the names of all files and directories below the paths, or below
the current directory, sorted within each directory. An expression selects some
of them:

| Expression | Selects |
|---|---|
| `-name pattern`, `-iname pattern` | names that match the [pattern](#file-name-patterns), in which `*` also matches a leading dot; `-iname` ignores case. Quote the pattern |
| `-path pattern` | the same for the whole path, in which `*` also matches a `/` |
| `-type letter` | `f` files, `d` directories, `l` symbolic links, `p` FIFOs, `s` sockets, `b` and `c` devices |
| `-size n` | files of `n` blocks of 512 bytes, rounded up; or of exactly `n` bytes, KB, MB or GB with a `c`, `k`, `M` or `G` after the number |
| `-mtime n` | files changed `n` whole days ago |
| `-newer file` | files changed later than `file` |
| `-maxdepth n`, `-mindepth n` | nothing more than `n`, or less than `n`, directories down; this holds for the whole expression |
| `-prune` | everything, but does not go into the directory |
| `-print`, `-print0` | everything, and prints it, `-print0` with a NUL at the end instead of a new line. Without either, what the whole expression selects is printed |
| `! a`, `a b`, `a -o b`, `( a )` | not `a`; both; one of them; `a` first. The parentheses need quotes |

`+n` is more than `n`, and `-n` less. `find` does not follow symbolic links. It
has no `-exec` and no `-delete`: pass the names to `xargs`.

```sh
mkdir -p src/old
touch src/a.go 'src/b c.go' src/old/d.go
find src -name old -prune -o -name '*.go' -print
find src -name '*.go' -print0 | xargs -0 rm
find src
```

prints

```text
src/a.go
src/b c.go
src
src/old
```

### grep

`grep` prints the lines of the files, or of standard input, that match a
pattern, as `grep -E` does elsewhere. The status is 0 if there were any, 1 if
not, and 2 after an error.

```sh
mkdir -p src/lib
printf '%s\n' 'int max;' 'int maximum;' 'return max;' >src/a.c
printf '%s\n' '#define MAX 10' >src/lib/b.h
grep -n int src/a.c
grep -rnwi max src
grep -A1 -e define -e maximum src/a.c src/lib/b.h
grep -o 'max[a-z]*' src/a.c
```

prints

```text
1:int max;
2:int maximum;
src/a.c:1:int max;
src/a.c:3:return max;
src/lib/b.h:1:#define MAX 10
src/a.c:int maximum;
src/a.c-return max;
--
src/lib/b.h:#define MAX 10
max
maximum
max
```

| Option | What it does |
|---|---|
| `-e pattern` | a pattern, also one that starts with `-`; with several, a line has to match one of them. Each line of a pattern is a pattern of its own |
| `-r`, `-R` | search all files in the directories named, or in the current one. `-r` leaves out symbolic links, but for those named, and `-R` follows them |
| `-w` | a match counts only without a letter, a digit or `_` on either side |
| `-o` | print each part that matches on a line of its own; with `-v`, and for the lines of `-A`, `-B` and `-C`, whole lines |
| `-A n`, `-B n`, `-C n` | print also the `n` lines after a match, before it, or both, with `-` instead of `:` after the name and the number, and `--` between groups |
| `-H`, `-h` | print the name of the file before each line, or do not; without them that depends on whether there are several files, or `-r` |

With `-r`, a file that contains a NUL character is a binary one, for which
`grep` prints only `Binary file x matches`. FIFOs and devices in a directory are
not read. The name of standard input is `(standard input)`.

`-o` prints the longest match at each place, unless the pattern has a repetition
such as `*?`, which prefers the shortest.

### ls

`ls` prints one name to a line, sorted. Of the names given, it lists the files
first and then what is in each directory.

| Option | What it does |
|---|---|
| `-a` | also names that start with a dot, but never `.` and `..` |
| `-d` | a directory itself, not what is in it |
| `-F` | put a `/` after a directory, `@` after a symbolic link, `*` after a file that can be executed, `\|` after a FIFO and `=` after a socket |
| `-h` | with `-l`, sizes such as `1.5K` and `12M` |
| `-l` | with permissions, size and time, and where a symbolic link leads; if the time is over six months ago, or in the future, the year takes the place of the time of day |
| `-R` | also what is in the directories below, each under a line with its path and a `:`; symbolic links are not followed, and without `-a` directories whose names start with a dot are left out |
| `-r` | in reverse order |
| `-S` | the largest first |
| `-t` | the newest first |
| `-1` | nothing: there is always one name to a line |

Of `-S` and `-t` the last counts, and files that are equal in it are sorted by
name. The name of a symbolic link to a directory lists what is in that
directory, but with `-d`, `-F` or `-l` the link itself; `ls -l link/` lists the
directory all the same.

On an iPad, iPhone or Mac, a cloud after the name, as in `notes.txt ☁`, is for a
file or directory of iCloud Drive that is not downloaded. An app can show the icon
of the Files app instead. `ls` does not download it,
but a command that reads it does, and waits for that. Only the screen shows the
cloud: in a pipe, a file or `$(ls)` there are just the names.

```sh
mkdir -p src/lib
echo hello >src/lib/greeting
echo hi >src/note
ln -s note src/link
ls -FR src
ls -S src/note src/lib/greeting
```

prints

```text
src:
lib/
link@
note

src/lib:
greeting
src/lib/greeting
src/note
```

### man

`man name` shows the manual page of the command `name`, as plain text to the width of the
screen, and a screen at a time like [`more`](#more). `-w 60` makes the lines at most 60
columns long; if the width of the screen is not known, that is 80.

Every command of smsh has a page, with its options, examples and statuses; they are in
[`shell/man`](shell/man) and [`shell/netcmd/man`](shell/netcmd/man) too.
[`man man`](shell/man/man.md) says how pages are found and how to write one. An app can
add pages of its own. For a name without a page, `man` fails with status 1.

### more

`more` shows files, or what a pipe brings, a screen at a time. If all of it fits
on the screen it just prints it. Otherwise it waits for a key after each screen:

| Key | What it does |
|---|---|
| Space, `f`, Page Down | show the next screen |
| `b`, Page Up | go back a screen |
| `d`, `u` | half a screen down, or up |
| Return, `j`, Down | show the next line |
| `k`, Up | go back a line |
| `g`, Home | go to the start |
| `G`, End | go to the end |
| `/pattern` | search forward; `?pattern` searches backward |
| `n`, `N` | search again, or again in the other direction |
| `h` | list the keys |
| `q` | quit |

`^F`, `^B`, `^D` and `^U` work as in vi. At the end of the text, which shows
`(END)`, the keys that go forward quit.

A pattern is one of [`grep`](#grep), and `more` shows all its matches in
reverse video. `/` and Return, without a pattern, searches for the last one
again. The line found moves to the top of the screen.

Several files are shown as one text, with the name of each before it. Control
characters look like `^[`, and bytes that are not UTF-8 like `<80>`. Of a very
long text, `more` keeps only the last part for going back: at most 64 MB, and less
if the lines are short.

`more` needs a terminal. When its output goes to a file or a pipe, in a
background command, or in an app that has no terminal for it, it copies its
input as `cat` does.

### sed

`sed` runs its script on each line and then prints the line, unless `-n` is
given or the script starts with `#n`. It has these commands, separated by `;`
or new lines:

| Command | What it does |
|---|---|
| `s/pattern/text/flags` | replace the first match; flags: `g` all of them, a number the match with that number (with `g`, from that one on), `i` or `I` ignore case, `p` print the line if anything was replaced |
| `y/abc/xyz/` | replace each `a` with `x`, each `b` with `y`, and so on |
| `p`, `d` | print the line; drop it and go on to the next |
| `=` | print the number of the line |
| `q` | print the line, and stop reading |
| `{ ... }` | a group of commands |
| `# ...` | a comment, to the end of the line |

A command applies to every line, or to those an address in front of it
selects: a number, `$` for the last line, `/pattern/` or `/pattern/I`, or two of
these with a comma between them for a range. A `!` after the address selects the
other lines. The files count as one text.

```sh
printf '%s\n' '# colors' 'red=1' 'green = 2' '' '[end]' 'blue=3' >conf
sed -e '/^#/d; /^$/d' -e 's/ *= */: /' conf
sed -n '/red/,/^$/{=;p;}' conf
sed -nE '$s/([a-z]+)=(.*)/\2 is "&"/p' conf
```

prints

```text
red: 1
green: 2
[end]
blue: 3
2
red=1
3
green = 2
4

3 is "blue=3"
```

Any character can take the place of the `/` in `s` and `y`, and in an address
after a `\`: `s|/usr/bin|/bin|`, `\|/usr|d`. In the text `&` is the match and
`\1` to `\9` its groups. `\n` is a new line, `\t` a tab and `\r` a carriage
return, in the text as in patterns: `s/\r$//` turns a file from Windows into a
plain one. An empty pattern stands for the last one used.

The patterns are not those of `grep` but the basic ones of POSIX: `\(ab\)`,
`a\{2\}`, `a\+`, `a\?` and `a\|b` need the backslash, and without it these
characters stand for themselves. With `-E` it is the other way around.

There is no `-i`. Write to another file, then rename that:
`sed s/a/b/ f >f.new && mv f.new f`. The other commands of `sed` (`a b c D G g H
h i l N n P r t w x`), `-f`, back-references such as `\1` in a pattern, and
escapes such as `\w`, `\b` and `\U` do not exist either. Each gives an error.

### sort

`sort` compares lines by their bytes, so capitals come before small letters.
`-n` compares the number a line starts with, such as `-12.50`, of any length;
a line without one counts as 0. It has no `+`, and ends at a comma: `1,000` is
1.

`-k start,end` compares only the fields from `start` to `end`, or to the end of
the line if there is no `end`. With more than one `-k`, the next decides
between lines that are equal by those before it. Lines equal by all of them are
ordered as whole lines, or with `-u` only the first is printed.

*  Fields begin with the blanks before them, unless `-t` gives the character
   that separates them, as in `-t ,`. For a tab write `-t $'\t'`.
*  After a key, `n`, `f` and `r` mean the same as the options, for this key
   only, and `b` leaves out the blanks at its start. A key with such letters
   does not follow the options `-b`, `-f`, `-n` and `-r`; the others do.
*  `2.3` is the third character of field 2: `-k 1.2,1.4` compares characters 2
   to 4 of the first field.

The end matters: `-k 2` is everything from field 2 on, and `-k 2,2` that field
alone. This sorts by the second column, the largest number first, and then by
name:

```sh
cat > stock << END
pears,9,Rome
figs,120,Izmir
apples,9,Kent
END
sort -t , -k 2,2nr -k 1,1 stock
```

prints

```text
figs,120,Izmir
apples,9,Kent
pears,9,Rome
```

### sh

    sh [-efux] [-o name] script [argument ...]
    sh [-efux] [-o name] -c 'commands' [name [argument ...]]
    sh [-efux] [-o name] [-s argument ...]

`sh` runs a script in a new shell, which gets the exported variables and none
of the functions. Nothing the script does to its variables or its current
directory affects the shell that called it. A script always runs in smsh,
whatever its `#!` line says. With `sh` it needs no such line. `sh` does not
look for the script along `PATH`.

The last form reads the script from standard input. The commands in such a
script have no input of their own, so a `read` in it fails.

### telnet

`telnet` connects to a port of another computer, and passes on what you type and
what comes back:

    $ telnet router
    $ telnet 192.168.1.20 2323
    $ telnet mail.example.org smtp

Nothing is encrypted, and neither is a password. Some apps do not have the command.

On port 23 it starts by asking for the options of telnet. On any other port it is a
plain TCP connection, until the other end sends one of them. So it can talk to
anything that takes lines of text. You edit a line as at the prompt of the shell,
and Return sends it, with a CR and a LF at its end.

A telnet server usually shows what you type itself. Then each key is sent as you
press it, `^C` too, and the server can ask for the type and the size of the
terminal. If a server only hides what you type, for a password, it is not shown
here either.

`^]` gives the prompt `telnet>`:

| Command | What it does |
|---|---|
| `quit`, `close`, `^D` | end the connection |
| `send brk` | send a break, for a serial console |
| `send ayt`, `send ip` | ask "are you there", or send an interrupt |
| `send escape` | send a `^]` |
| Return | go back to the connection |

While you edit lines here, `^C` ends `telnet`, and `^D` tells the other end that
nothing more will come.

The input can also be a file or a pipe:

    $ printf 'HEAD / HTTP/1.0\n\n' | telnet example.com 80

When it ends, `telnet` waits until nothing has come back for a second, tells the
other end, and goes on printing until that closes the connection. A new line in the
input is sent as CR and LF there too, unless it has its CR already, so a file that is
not text does not arrive as it was.

The status is 0 when the connection was closed by either side, and 1 if there was
none or it was lost.

There are no options, and `telnet` sends neither your name nor any variable but
`TERM`.

### tr

A set of `tr` is a list of characters, such as `abc`, in which these are
special:

| In a set | Means |
|---|---|
| `a-z` | all characters from `a` to `z`; a `-` at the start or the end of the set is one |
| `[:alpha:]` | a class, all letters; the others are `[:alnum:]`, `[:blank:]`, `[:cntrl:]`, `[:digit:]`, `[:graph:]`, `[:lower:]`, `[:print:]`, `[:punct:]`, `[:space:]`, `[:upper:]` and `[:xdigit:]` |
| `\n`, `\t`, `\\`, `\-` | a new line, a tab, a backslash, a `-` |
| `\101`, `\x41` | the byte with this octal or hexadecimal number |

The first character of `set1` becomes the first of `set2`, and so on; if `set2`
is shorter, its last character stands for the rest, and with `-c` for all. Two
classes in `set2` convert case, `[:upper:]` where `set1` has `[:lower:]` and the
other way round, and with `-ds` it can have any. If a class in `set1` meets
several characters, as in `tr '[:upper:]' a-z`, only its ASCII characters are
replaced.

```sh
echo 'Été 2024, à Paris' | tr '[:lower:]' '[:upper:]'
echo 'one, two -- three' | tr -cs '[:alpha:]' '\n'
echo 'a  b    c' | tr -s ' '
```

prints

```text
ÉTÉ 2024, À PARIS
one
two
three
a b c
```

Characters are those of UTF-8. A byte of 128 or more, such as `\377`, means one
that is not part of a character, but `\303\251` is `é`, and a character all of
whose bytes are in a set is in it too: `tr -d '\200-\377'` leaves only ASCII.
`[=x=]`, and `[x*n]` in `set2`, are not supported and give an error.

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
| any program: `awk`, `git`, `vi` ... | "command not found", status 127 |
| `[[ a = b ]]` | `[ a = b ]`, or `case` to match a pattern |
| `((n++))`, `let` | `n=$((n + 1))` |
| `for ((i = 0; i < 3; i++))` | `for i in $(seq 0 2)` |
| arrays, `x+=text` | none; `x=${x}text` |
| `{a,b}`, `<( )`, `&>`, `\|&` | none |
| `2 ** 3`, fractions | none |
| `select`, `print`, `time`, `jobs` | none; use `echo` or `printf` for `print` |
| `;&` in `case` | none |
| `set -o name` | only `errexit`, `noglob`, `nounset`, `pipefail` and `xtrace` |

`(( ))` is the one to watch for. It is read as two subshells, so `((n++))`
reports that `n++` is not a command and leaves `n` as it was. A `>` in it
creates a file or fails.

These behave differently:

*  `readonly` does not protect a variable.
*  `typeset` ignores its options and works only in a function.
*  smsh checks the whole of a script before it runs any of it. So one that
   defines an alias for half a statement, such as `alias loop='for i in 1 2; do'`,
   cannot use it where the script would not make sense without it.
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
