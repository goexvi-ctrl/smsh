# The smsh manual

smsh is a command interpreter similar to ksh, in which all commands are builtin. It
reads, writes and creates files, but never starts another program. It can therefore run
where no program can be started, such as in an iPad app.

Readers who know another shell can start with [Differences from
ksh](#differences-from-ksh). [The commands](#the-commands) lists every command, and
`man name` shows the complete manual page of one.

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

The options `-e`, `-f`, `-u`, `-x` and `-o name` precede the other arguments, and are
described under [Shell options](#shell-options-and-traps). With `-c`, the first argument
after the commands is `$0`, and the rest are the positional parameters `$1`, `$2` and so
on.

In a terminal, smsh prints the prompt `smsh$ ` and runs each line when it is complete.
If a line is incomplete, for example because a quotation mark is not closed or an `if`
has no `fi`, the prompt changes to `> ` until the command is complete. Set the variables
`PS1` and `PS2` to change the two prompts, which are printed literally. `exit` or `^D`
exits the shell. There is no command history or line editing.

`^C` interrupts the current command or discards the current line, and sets `$?` to 130.
Background commands continue. In a script, `^C` terminates smsh.

### The startup file

An interactive shell first runs the commands in `.smshrc` in the home directory, if that
file exists. Use it to set `PATH` and `PS1`, and to define functions and
[aliases](#aliases):

    PATH=$HOME/bin:$HOME/work/tools:.
    PS1='$ '
    alias ll='ls -l'
    lsl() { ls -l "$@" | more; }

The file does not need a `#!` line. An `exit` in it terminates only the processing of the
file, not smsh. Scripts, `smsh -c` and a nested `sh` do not read it.

### In GoVi

GoVi on the iPad uses smsh for all shell features of vi:

*  `:!command` runs a command line and shows its output.
*  `:%!sort` replaces the lines of the file with the output of the command.
*  `!Gsh` runs the lines from the cursor to the end of the file as a script, and replaces
   them with its output. `!!sh` does the same for one line, and `!}sh` for a paragraph.
*  `:shell` opens a pane with an interactive shell.

`^C` interrupts a command, and a filter that is interrupted does not change the text. The
`:shell` pane also has a Stop button.

GoVi reads [`.smshrc`](#the-startup-file) in each of these cases, so its `PATH`, functions
and aliases are also available in `:!` commands. Only `:shell` shows the output of the file
and the errors in it.

Each `:!` command and each filter runs in its own shell, so a variable set in one is not
set in the next. In `:shell`, variables, functions and the current directory persist until
the shell exits.

GoVi does not have the command [`more`](#more), because its output is shown in a view
that scrolls. If GoVi and another app use the same `.smshrc`, this line allows the
functions after it to use `more` in both:

    command -v more >/dev/null || alias more=cat

## Commands, pipes and lists

A command is a name followed by its arguments, separated by blanks. It ends at a newline
or a `;`. A backslash at the end of a line continues the command on the next line. A `#`
at the start of a word begins a comment.

Every command returns an exit status: 0 for success, and any other number for failure. `$?`
is the status of the last command.

| Form | Meaning |
|---|---|
| `a \| b` | Runs a pipeline: the output of `a` is the input of `b`. The status is that of `b` |
| `a && b` | Runs `b` only if `a` succeeds |
| `a \|\| b` | Runs `b` only if `a` fails |
| `! a` | Runs `a` and negates its status |
| `a &` | Runs `a` in the background. `wait` waits for all background commands |
| `{ a; b; }` | Groups the commands, for example to redirect their output together |
| `( a; b )` | The same, but runs them in a subshell, which is a copy of the shell |

Changes that a subshell makes to variables, functions and the current directory do not
affect the shell that started it. The braces of `{ }` are reserved words: the `{` must be
followed by a blank, and the `}` preceded by a `;` or a newline.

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

The last command of a pipeline runs in the current shell, and the others run in subshells,
as in ksh. Therefore `echo a b | read x y` sets `x` and `y`.

A command that writes to a pipe whose reader has exited is terminated without a message,
together with the rest of its part of the pipeline. `while :; do echo y; done | head -n 1`
prints one `y` and stops. Commands after the pipeline run as usual.

## Control statements

Reserved words such as `if`, `then`, `do` and `done` are recognized only as the first word
of a command. `then` and `do` therefore usually follow a `;` or a newline. These two
statements are equivalent:

    if [ -f notes.txt ]; then cat notes.txt; fi

    if [ -f notes.txt ]
    then
        cat notes.txt
    fi

A pipe or a redirection after a statement applies to the whole statement, as in
`for ...; done | sort` or `while ...; done < file`.

### if

    if commands
    then commands
    elif commands
    then commands
    else commands
    fi

`if` runs the first list of commands. If its last command succeeds, the commands after
`then` run. Otherwise, each `elif` condition is evaluated in turn, and the commands after
`else` run if no condition is true. `elif` and `else` are optional.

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

Any command can be a condition. The command `[` makes comparisons.

### Tests

`[ expression ]` returns true if the expression is true. `[` is a command, so it must be
followed by a blank, and there must be blanks between all parts of the expression and
before the `]`. `test expression` is the same command. The `[[ ]]` of ksh is not
supported.

| Expression | True if |
|---|---|
| `string`, `-n string` | The string is not empty |
| `-z string` | The string is empty |
| `a = b`, `a != b` | The strings are equal, or not equal. `==` is the same as `=` |
| `a \< b`, `a \> b` | `a` sorts before or after `b`. The backslash prevents a redirection |
| `m -eq n`, `m -ne n` | The numbers are equal, or not equal |
| `m -lt n`, `m -le n` | `m` is less than, or less than or equal to, `n` |
| `m -gt n`, `m -ge n` | `m` is greater than, or greater than or equal to, `n` |
| `-e file` | The file exists |
| `-f file`, `-d file` | It is a regular file, or a directory |
| `-L file`, `-h file` | It is a symbolic link |
| `-s file` | It is not empty |
| `-r file`, `-w file`, `-x file` | Its mode grants read, write, or execute permission to anyone, not necessarily to the current user |
| `-p`, `-S`, `-b`, `-c` | It is a pipe, a socket, a block device, or a character device |
| `a -nt b`, `a -ot b` | File `a` is newer, or older, than `b` |
| `a -ef b` | Both paths refer to the same file |
| `! x` | The expression `x` is false |
| `x -a y`, `x -o y` | Both expressions are true, or either is |

Quote variables, as in `[ "$x" = yes ]`. If `x` is empty, `[ $x = yes ]` becomes
`[ = yes ]`, which is an error.

### case

    case word in
    pattern) commands ;;
    pattern | pattern) commands ;;
    *) commands ;;
    esac

`case` compares the word with each pattern in order, and runs the commands of the first
pattern that matches. The patterns are [file name patterns](#file-name-patterns), except
that they also match a `/` and a leading period. A final `*)` matches any other word.
The last `;;` is optional.

```sh
for f in main.go notes.txt Makefile; do
    case $f in
    *.go)          echo "$f: Go" ;;
    *.txt | *.md)  echo "$f: text" ;;
    [A-Z]*)        echo "$f: starts with an uppercase letter" ;;
    *)             echo "$f: something else" ;;
    esac
done
```

prints

```text
main.go: Go
notes.txt: text
Makefile: starts with an uppercase letter
```

### for

    for name in word ...
    do commands
    done

`for` runs the commands once for each word, with the variable `name` set to the word. The
words are expanded first, so they can contain file name patterns, variables, and command
substitutions. Without `in word ...`, the words are the positional parameters.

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

A pattern that matches no file is not replaced, so in an empty directory the first loop
runs once, with `f` set to `*.txt`. The form `for ((i = 0; i < 3; i++))` is not supported;
use `seq` or `while`.

### while and until

    while commands
    do commands
    done

`while` repeats its body as long as the last command of the condition succeeds. `until`
repeats it as long as that command fails.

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

To process a file line by line, use `read` as the condition:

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

`^C` interrupts an infinite loop. A common cause is a counter that does not change. The
ksh command `((n--))` is not supported, and reports an error without changing `n`. Write
`n=$((n - 1))` instead.

### break and continue

`break` terminates the innermost loop, and `continue` starts its next iteration. `break 2`
and `continue 2` apply to the loop around that one, and so on.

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

The two forms are equivalent. A function is called like a command, and its arguments are
the positional parameters `$1`, `$2`, `$#` and `$@` while it runs. `return n` terminates
it with status `n`. Without `return`, the status is that of the last command.

A function shares the variables of the shell, except those declared with `local` or
`typeset`, which can be used only in a function.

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

A function takes precedence over a builtin command of the same name, which is still
available as `command name`. `unset -f name` removes a function.

## Aliases

    alias name='definition' ...

`alias` creates a command that is short for its definition. When the name is used as a
command, smsh replaces it with the definition before it parses the line. The definition
can therefore be a command with options, several commands, or any other part of a command
line.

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

*  An alias takes effect on the line after its definition. A function definition or a
   statement such as `if` counts as one line. Aliases in a function are expanded when the
   function is defined. Aliases in `$( )` and in the arguments of `eval` are expanded when
   the command runs.
*  An alias is not expanded within its own definition, so `alias ls='ls -F'` works.
*  Quoting any part of the name prevents expansion, as in `\ls` or `'ls'`.
*  If the definition ends with a blank, the next word is also checked for an alias.
*  A script is parsed completely before it defines its aliases. An alias for an
   incomplete statement, such as `alias loop='for i in 1 2; do'`, therefore cannot be
   used in the script that defines it, except in `eval`. At the prompt, it works.
*  An alias has no parameters. For a command that needs `$1`, define a
   [function](#functions).
*  A name can contain most punctuation, as in `alias ..='cd ..'`, but not `/`, `=`, `$`,
   a backslash, quotation marks, blanks, or operators. It cannot start with `#` or be a
   reserved word such as `if`.

Without arguments, `alias` lists all aliases. `unalias name` removes one. [Scripts run by
name](#scripts-as-commands) and a nested `sh` start without aliases, and can define their
own. A file run with `.` uses the aliases of the current shell.

## Scripts as commands

A shell script can be run by name. If a command is neither a function nor a builtin
command, smsh searches the directories in `PATH`. In each directory, it looks for a file
with that name, and then for one with `.sh` appended. It runs the first one that is a
shell script.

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

The file must start with `#!` and the path of a shell, such as `#!/bin/sh` or
`#!/usr/bin/env bash`. A line that contains only `#!` is also valid. smsh runs the
script itself, whether the line specifies `sh`, `smsh`, `ksh`, `mksh`, `bash`, `dash`,
`ash` or `zsh`. It refuses scripts for other interpreters, such as `csh` or `python`.
The file does not need execute permission.

`PATH` is a list of directories separated by colons. smsh inherits it from its
environment. If it is not set there, the default is `$HOME/bin:.`, which is the
directory `bin` in the home directory, and the current directory. A name that contains a
slash, such as `./greet` or `tools/greet`, is a path, and `PATH` is not searched. The
suffix `.sh` can be omitted there too.

The script runs in the current shell, as with `.`, so changes to variables, functions and
the current directory persist. It has its own arguments, options, aliases and `EXIT` trap,
and `exit` terminates only the script. To prevent a script from changing the current
shell, run it with [`sh`](#sh) or in `( )`.

## Quoting

| Form | Meaning |
|---|---|
| `'text'` | The literal text, which cannot contain a `'` |
| `"text"` | One word, in which `$`, `` ` `` and `\` keep their special meaning |
| `\c` | The literal character `c` |
| `$'text'` | The text with its escape sequences replaced: `\n` newline, `\t` tab, `\'` single quotation mark, `\\` backslash, `\e` escape, and `\x41`, `\101` and `\u00e9` the character with this hexadecimal, octal, or Unicode value |

Outside quotation marks, the value of a variable is split into words at spaces, tabs and
newlines, and each word is then expanded as a file name pattern. To prevent that, quote
the variable, as in `"$file"`.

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

The variable `IFS` contains the characters at which values are split.

## Variables

`name=value` sets a variable, without blanks around the `=`. `$name` or `${name}` is
replaced by its value, which is empty if the variable is not set. `unset name` removes the
variable.

`export name=value` also exports the variable to the environment of scripts run with `sh`.
Assignments before a command, as in `LANG=C sh script`, apply only to that command, and
are exported to it. Several assignments on one line are made from left to right, so in
`D=$HOME/work F=$D/notes` the value of `F` contains the new `D`.

| Form | Value |
|---|---|
| `${x:-word}` | `x`, or `word` if `x` is unset or empty |
| `${x:=word}` | The same, and assigns `word` to `x` |
| `${x:+word}` | `word` if `x` is set and not empty, otherwise nothing |
| `${x:?message}` | `x`. If it is unset or empty, prints the message and terminates the script, but not an interactive shell |
| `${#x}` | The number of characters in `x` |
| `${x#pattern}`, `${x##pattern}` | `x` without the shortest, or longest, match at the start |
| `${x%pattern}`, `${x%%pattern}` | `x` without the shortest, or longest, match at the end |
| `${x/pattern/string}`, `${x//pattern/string}` | `x` with the first match, or all matches, replaced by `string`. Without `/string`, the matches are removed |
| `${x/#pattern/string}`, `${x/%pattern/string}` | The same for a match at the start, or at the end |
| `${x:start}`, `${x:start:length}` | The characters of `x` from position `start`, counted from 0, to the end or for `length` characters |

Without the colon, the first four forms test only whether `x` is set. Quotation marks in
`word` are interpreted, as in `${x:-"two words"}`. Within double quotation marks,
however, a `'` is an ordinary character: `"${1:?can't go on without a name}"`. The
patterns are [file name patterns](#file-name-patterns), except that they also match a
`/` and a leading period. The forms with a `/` always replace the longest match.

`start` and `length` are [arithmetic expressions](#arithmetic). Negative values count from
the end. If `start` begins with a minus sign, a blank must precede it: `${x: -3}`.
`"${@:2}"` is all arguments from the second.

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

The shell sets these variables:

| Name | Value |
|---|---|
| `$1` ... `$9`, `${10}` ... | The positional parameters, which are the arguments of the script or function |
| `$#` | The number of positional parameters |
| `"$@"` | All positional parameters, each as a separate word |
| `"$*"` | All positional parameters as one word |
| `$0` | The name of the script |
| `$?` | The status of the last command |
| `$-` | The letters of the shell options that are set |
| `$$` | The process ID. In GoVi, it is that of the app |
| `$RANDOM` | A random number from 0 to 32767 |
| `$PATH` | The directories that are searched for [scripts](#scripts-as-commands) |
| `$PWD`, `$OLDPWD` | The current directory, and the previous one |
| `$FOLDERS` | The directory that contains the links of [addfolder](#addfolder), if that command is available |

`set -- a b c` replaces the positional parameters, and `shift` removes the first.

## Arithmetic

`$((expression))` is replaced by the value of an integer expression. Variables in it do not
need a `$`, and a variable that is not a number counts as 0. The operators are those of C,
with the same precedence:

    + - * / %    == != < <= > >=    && || !    & | ^ ~ << >>    ?:    ,
    = += -= *= /= %= &= |= ^= <<= >>=    ++ --    ( )

Numbers can be hexadecimal (`0x1f`) or octal (`017`). A leading zero means octal, so `010`
is 8.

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

Fractions and the operator `**` are not supported. An error such as a division by zero
terminates a script, but not an interactive shell.

## Command substitution

`$(commands)` is replaced by the output of the commands, without trailing newlines. The
older form `` `commands` `` is equivalent. The commands run in a subshell.

Like a pipeline, the substitution also waits for background commands in it, unless their
output is redirected.

```sh
printf 'one\ntwo\n' > f
echo "f has $(wc -l < f | tr -d ' ') lines"
```

prints

```text
f has 2 lines
```

## File name patterns

An unquoted word that contains one of these patterns is replaced by the names of the
matching files, in sorted order.

| Pattern | What it matches |
|---|---|
| `*` | Any string, including the empty string |
| `?` | Any single character |
| `[abc]`, `[a-z]` | Any one of the characters, or any character in the range |
| `[!abc]` | Any character that is not listed |
| `[[:digit:]]`, `[[:alpha:]_]` | Any character in the class, or in the class or listed. The classes are those of [`tr`](#tr) |

In a file name, none of them matches a `/` or a leading period; write these literally.
If no file matches, the word is not changed. A `~` at the start of a word is replaced by
the home directory, and `~name` by the home directory of the user `name`. The form
`{a,b}` is not expanded.

## Redirection

| Form | Meaning |
|---|---|
| `< file` | Reads standard input from the file |
| `> file`, `>\| file` | Writes standard output to the file, and overwrites it |
| `>> file` | Appends standard output to the file |
| `2> file`, `2>> file` | The same for standard error |
| `2>&1` | Redirects standard error to the current destination of standard output |
| `>&2` | Redirects standard output to the current destination of standard error |
| `<> file` | Reads standard input from the file, and creates the file if it does not exist |
| `<< word` | Reads standard input from the following lines, up to a line that contains only `word`. This is a here document |
| `<<< word` | Reads `word` as one line: `read -r first rest <<< "$line"` |

Redirections are applied from left to right. To write standard output and standard error to
the same file, use `> file 2>&1`. Only the file descriptors 0, 1 and 2 (standard input,
standard output and standard error) can be redirected. Output to `/dev/null` is discarded.

In a here document, variables and `$( )` are expanded unless any part of the word is
quoted, as in `<< 'END'`. With `<<-`, leading tabs are removed from each line.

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

`exec > file`, without a command, redirects the output of all subsequent commands.

## Shell options and traps

`set -e` sets the option `-e`, and `set +e` unsets it. Options can also be given when smsh
is started.

| Option | What it does |
|---|---|
| `-e`, `-o errexit` | Exits the shell when a command fails, except in a condition or before `&&` or `\|\|` |
| `-f`, `-o noglob` | Disables the expansion of file name patterns |
| `-u`, `-o nounset` | Treats the expansion of an unset variable as an error |
| `-x`, `-o xtrace` | Prints each command to standard error before it runs, prefixed with a `+` |
| `-o pipefail` | Returns a failure status from a pipeline if any command in it fails, not only the last. The status is that of the last command that failed |

`set -o` lists the options and their state. Many scripts begin with `set -euo pipefail`. A
command that is terminated because the next one does not read all of its output, as in
`cat file | head -n 1`, does not count as failed.

`trap 'commands' EXIT` runs the commands when the shell exits, for example to remove a
temporary file. `trap - EXIT` removes the trap. Traps for signals are accepted, but never
run.

Each subshell, nested `sh`, background command, and command of a pipeline except the last
has its own `EXIT` trap. The trap of a subshell or a nested `sh` also runs when it is
terminated by `^C`, or because its output is no longer read. So does the trap of a `:!`
command in GoVi that is terminated by `^C`. A second `^C` interrupts the trap. The trap
does not run when `^C` or another signal terminates the program `smsh` itself.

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

If several instances of a script can run at the same time, they must not use the same
temporary file. [`mktemp`](#commands-for-files) creates one with a unique name:
`tmp=$(mktemp)`.

## The commands

`help` lists the commands, and `man name` shows the manual page of one, with all its
options and exit statuses. Most commands print their valid options if an option is
invalid. Options of a single letter can be combined, as in `ls -la`. Options precede the
file names, except for `curl` and `wget`, which accept any order.

### Commands of the shell

| Command | What it does |
|---|---|
| `:`, `true`, `false` | Ignore their arguments. `:` and `true` return true, and `false` returns false |
| `. file [argument ...]`, `source` | Runs a script in the current shell, so that its changes to variables, functions and the current directory persist |
| `alias [-p] [name[='definition'] ...]` | [Creates a command that is short for another](#aliases), or lists the aliases. `-p` prints them in the form of `alias` commands |
| `break [n]`, `continue [n]` | [Terminates a loop, or starts its next iteration](#break-and-continue) |
| `cd [-LP] [directory]` | [Changes the current directory](#cd). Without an argument, changes to the home directory. `cd -` changes to the previous directory |
| `command name`, `command -v name` | Runs the command or script, ignoring an alias or function of the same name. `-v` instead prints the name, the path of the script, or the definition of the alias. For an unknown name, it prints nothing and returns 1 |
| `echo [-n] [-e] ...` | Prints the arguments. `-n` omits the trailing newline, and `-e` interprets escape sequences such as `\t` |
| `eval ...` | Runs the arguments as a command line |
| `exec` | [Redirects the output or input of all subsequent commands](#redirection). It cannot run a program |
| `exit [n]` | Exits the shell with status `n` |
| `export [-p] [name[=value] ...]` | [Exports variables](#variables) to scripts run with `sh`. Without arguments or with `-p`, lists the exported variables |
| `getopts letters name` | [Parses the options of a script](#reading-options) |
| `help` | Lists the commands with a short description of each |
| `local`, `typeset` | [Declares variables that are local to a function](#functions) |
| `printf format ...` | Prints the arguments according to a format, which can contain `%s %d %i %u %o %x %X %c %e %E %f %g %G %b %%`, with a width and a precision. For a numeric conversion, an argument that is not a number causes an error message and status 1 |
| `pwd [-LP]` | Prints the current directory, and with `-P` its path [without symbolic links](#cd) |
| `read [-r] [-p prompt] [name ...]` | Reads a line, and assigns its words to the variables. The last variable gets the rest of the line. Without a name, the line is assigned to `REPLY` |
| `readonly name[=value]` | The same as `export`. The variable can still be changed |
| `return [n]` | Terminates a function, or a script run with `.`, with status `n` |
| `set` | Sets [shell options](#shell-options-and-traps) or [positional parameters](#variables). Without arguments, lists all variables |
| `sh`, `smsh` | [Runs a script in a new shell](#sh) |
| `shift [n]` | Removes the first `n` positional parameters. The default is 1 |
| `test`, `[` | [Compares strings or numbers, or tests the attributes of a file](#tests) |
| `trap` | [Sets commands that run when the shell exits](#shell-options-and-traps). Without arguments, lists the traps |
| `type name` | Prints whether a name is an alias, a function, a builtin command, or a script |
| `umask [mask]` | Sets or prints the file creation mask, an octal number that specifies the permissions that new files do not get |
| `unalias name ...`, `unalias -a` | Removes the named aliases, or with `-a` all aliases |
| `unset [-v] [-f] name` | Removes the variable and the function with this name. `-v` removes only the variable, and `-f` only the function |
| `wait` | Waits until all background commands have finished |

### Commands for text

Except for `cfmt`, `tee` and `tr`, these commands read the named files, or standard
input if no files are named. A file named `-` is standard input.

| Command | What it does |
|---|---|
| `base64 [-w columns] [file]`, `base64 -d [file]` | Encodes a file as base64, or with `-d` (or `-D`) decodes it. The encoded text is a single line, as in macOS, or is wrapped at the width given with `-w` |
| `cat [-n]` | Writes the contents of the files to standard output, one after another. `-n` numbers the lines |
| `cfmt [-n width] [-d delimiter]` | Reformats the comment (`//`, `#` or `-- `) at the start of standard input to 80 columns, or to `width`, and writes the remaining text verbatim. Directives such as `//go:generate` and an initial `#!` line are not changed |
| `comm [-123] file1 file2` | Compares two sorted files, and prints three columns: the lines only in the first file, the lines only in the second file, and the lines in both. `-1`, `-2` and `-3` suppress a column, so `-12` prints the lines in both |
| `cut -f list [-d character]`, `cut -c list` | Prints selected fields or characters of each line. A list is, for example, `1,3-5,7-`. Fields are separated by tabs, or by the character given with `-d` |
| `expand [-i] [-t list]` | Replaces tabs with spaces. Tab stops are every 8 columns, every 4 with `-t 4` or `-4`, and at these columns with `-t 4,8,20`. `-i` converts only the tabs at the start of each line |
| `fmt` | Reformats paragraphs. `fmt -72` sets the maximum line length to 72, and `fmt -h` lists the options |
| `fold [-bs] [-w width]` | Breaks lines longer than 80 columns, or than `width`. `-s` breaks them after a blank if possible, and `-b` counts bytes instead of columns |
| `grep [-cEFhHilnoqrRvw] [-A n] [-B n] [-C n] pattern [file ...]`, `grep -e pattern ... [file ...]` | [Prints the lines that match a pattern](#grep). `-c` prints only the number of lines, `-F` searches for a fixed string, `-i` ignores case, `-l` prints only the names of the files, `-n` prefixes line numbers, `-o` prints only the matching parts, `-q` prints nothing, `-r` searches directories, `-v` selects the lines that do not match, and `-w` matches only whole words |
| `head [-n lines]` | Prints the first 10 lines, or as many as given |
| `more` | Shows text [one screen at a time](#more) |
| `paste [-s] [-d list]` | Joins the corresponding lines of the files, separated by tabs, or by the characters in the list in rotation. The list can contain `\n`, `\t`, `\\` and `\0` (no delimiter). `-s` joins all lines of each file into one. Each `-` takes the next line of standard input, so `ls \| paste - - -` prints three columns |
| `rev` | Reverses the characters of each line |
| `sed [-nE] script`, `sed [-nE] -e script ...` | [Edits the lines with a script](#sed) and prints them. `-n` prints only what the script prints, and `-E` (or `-r`) uses extended regular expressions |
| `sha256sum` | Prints the SHA-256 checksum and the name of each file |
| `sort [-bfnru] [-t character] [-k key ...]` | Sorts the lines. `-n` compares numbers, `-f` ignores case, `-b` ignores leading blanks, `-r` reverses the order, and `-u` prints only the first of several lines that compare equal. `-k` sorts [by a part of the line](#sort) |
| `tail [-n lines]`, `tail -n +number` | Prints the last 10 lines, or as many as given. With a `+`, prints from the line with this number to the end: `tail -n +2` omits the first line |
| `tee [-a] [file ...]` | Copies standard input to standard output and to the files. `-a` appends to the files |
| `tr [-cs] set1 set2`, `tr [-c] -d set1`, `tr [-c] -s set1`, `tr [-c] -ds set1 set2` | [Replaces the characters in one set](#tr) with those in another in standard input. `-d` deletes the characters in `set1`, `-s` squeezes each run of a character in the last set to one, and `-c` (or `-C`) selects all characters that are not in `set1` |
| `unexpand [-a] [-t list]` | Converts leading spaces to tabs. With `-a` or `-t`, also converts runs of two or more spaces in the rest of the line that reach a tab stop. The list is that of `expand` |
| `uniq [-cdu]` | Reduces each run of identical lines to one. `-c` prefixes each line with the number of times it occurred, `-d` prints only repeated lines, and `-u` prints only lines that are not repeated |
| `wc [-clmw]` | Counts lines, words and bytes. `-l`, `-w` and `-c` select one of them, and `-m` counts characters, where each byte that is not valid UTF-8 counts as one |

The patterns of `grep` are [regular expressions in the syntax of
Go](https://pkg.go.dev/regexp/syntax), which are similar to those of `grep -E`: `a|b` and
`(ab)+` are written without backslashes.

### Commands for files

| Command | What it does |
|---|---|
| `addfolder [name]`, `addfolder -l`, `addfolder -r folder ...` | On an iPad or iPhone, [gives access to another folder](#addfolder), lists the added folders, or releases them |
| `basename path [suffix]` | Prints the last component of the path, without the suffix |
| `chmod mode file ...` | Sets the permissions. The mode is an octal number, such as 644 |
| `cp [-fr] file ... target` | Copies files, or with `-r` (or `-R`) directories. `-r` copies symbolic links as links. Pipes, sockets and devices are not copied, and cause an error message |
| `diff [-iqruw] [-U lines] file1 file2` | Prints the lines that differ, in a format that `patch` can read. `-u` prints a unified diff with 3 lines of context, and `-U` one with the given number of lines. `-i` ignores case, `-w` ignores blanks, and `-q` reports only whether the files differ. For two directories, compares the files with the same names, and with `-r` also the subdirectories. For a file and a directory, uses the file of the same name in the directory. One of the files can be `-`, which is standard input. The status is 0 if the files are the same, 1 if they differ, and 2 after an error |
| `dirname path` | Prints the path without its last component |
| `du [-hks] [path ...]` | Prints the disk usage of each directory and its contents, in units of 1024 bytes. `-h` prints sizes such as `1.5K` and `12M`, `-s` prints only a total for each path, and `-k` is the default. A file with several hard links is counted once |
| `find [path ...] [expression]` | [Searches directories](#find) for all files, or for those that match an expression |
| `ln [-fs] file name` | Creates a hard link, or with `-s` a symbolic link. `-f` replaces an existing file, but not a directory |
| `ls [-1adFhlRrSt] [file ...]` | [Lists files and the contents of directories](#ls), one name on each line |
| `mkdir [-p] directory ...` | Creates directories. `-p` also creates missing parent directories, and ignores directories that exist |
| `mktemp [-d] [-t prefix \| template]` | Creates an empty temporary file, or with `-d` a directory, that only its owner can access, and prints its path. It is created in `$TMPDIR`, or in `/tmp` if that is not set. `-t` sets the start of the name. In a template such as `work.XXXXXX`, which is a path, three or more final `X` are replaced by random characters |
| `mv [-f] file ... target` | Renames a file, or moves files into a directory. An existing file is replaced without confirmation. To move a file to another volume, `mv` copies it with its permissions and modification time, and removes the original when the copy is complete. A symbolic link is moved itself, even if written as `link/` |
| `readlink [-fn] path ...` | Prints the target of a symbolic link, and fails if the file is not one. `-f` prints the absolute path without symbolic links, like `realpath`, but the last component does not need to exist. `-n` omits the trailing newline |
| `realpath [path ...]` | Prints the absolute path of an existing file, without symbolic links, `.` or `..` |
| `rm [-fr] file ...` | Removes files without confirmation, and with `-r` (or `-R`) also directories and their contents. `-f` ignores files that do not exist |
| `rmdir directory ...` | Removes empty directories. It does not remove a symbolic link, nor, for `link/`, the directory that the link points to |
| `touch [-c] file ...` | Sets the modification time to the current time, and creates files that do not exist, except with `-c` |

### Other commands

| Command | What it does |
|---|---|
| `cookies [-v] [-f file] [site [name]]`, `cookies -d ... site [name]`, `cookies -x ...` | [Lists or deletes the cookies in a file](#cookies) |
| `curl [option ...] url ...` | [Transfers data to or from a URL](#curl) |
| `date [-u] [+format]` | Prints the date and time, with `-u` in UTC. The format can contain `%Y %y %m %d %e %H %M %S %a %A %b %h %B %T %D %F %Z %j %s %N %n %t %%` |
| `env [name=value ...] [command]` | Runs a builtin command or a script with these variables, or prints the exported variables |
| `ftp [-ainpvV] [-P port] [[user@]host [port]]`, `ftp [-o file] ftp://host/file` | [Transfers files to and from an FTP server](#ftp) |
| `man [-w columns] name ...` | [Shows the manual page of a command](#man) |
| `open file-or-url ...` | On an iPad or iPhone, [opens files and URLs in the app](#open) |
| `pbcopy`, `pbpaste` | On an iPad or iPhone, [copies standard input to the clipboard, or prints the text on it](#pbcopy-and-pbpaste) |
| `seq [first [step]] last` | Prints the integers from `first` to `last`. The default for `first` and `step` is 1 |
| `sleep seconds` | Waits for this number of seconds, which can have a fraction |
| `telnet host [port]` | [Connects to a port of another computer](#telnet). The default port is 23 |
| `wget [option ...] url ...` | [Downloads files](#wget) |
| `which name ...` | Prints the path of each script, the name of each function or builtin command, and the definition of each alias |
| `xargs [-0rt] [-n number] [-I string] [command [argument ...]]` | Runs a builtin command or a script, but not a function, with the words in standard input as additional arguments. The details follow this table |

`xargs` runs the command as often as necessary for all words, each time in a subshell and
without input. The default command is `echo`. If there are no words, the command does not
run, with or without `-r`. In the input, quotation marks and `\` preserve blanks within a
word. The status is 123 if a command failed.

| Option of `xargs` | What it does |
|---|---|
| `-0` | Separates words only at null characters, for the output of `find -print0`. Quotation marks and `\` are ordinary characters |
| `-n number` | Passes at most this many words to each command |
| `-I string` | Runs the command once for each input line, and replaces the string in its arguments with the line |
| `-t` | Prints each command to standard error before it runs |

### curl

`curl` transfers data to or from a server with HTTP, HTTPS or FTP, and writes the data
received to standard output or to a file. If a URL has no scheme, `curl` uses `ftp` if the
host name starts with `ftp.`, and otherwise `http`. Some apps do not have the commands
`curl`, `cookies`, `ftp`, `telnet` and `wget`.

    $ curl -O https://example.com/notes.txt
    $ curl -s https://api.example.com/items | grep name
    $ curl --json '{"name": "x"}' -u me https://api.example.com/items
    $ curl -T notes.txt ftp://me:secret@ftp.example.com/docs/

Options can also follow the URL. These options have the same meaning as in curl on other
systems. `man curl` describes a few more. All others, such as `-J` and `-K`, are not
supported.

| Option | What it does |
|---|---|
| `-o file`, `-O` | Writes to this file, or to a file with the last component of the URL as its name. The first `-o` or `-O` applies to the first URL, and so on. `--remote-name-all` applies `-O` to all URLs |
| `--output-dir dir`, `--create-dirs` | `--output-dir` creates the files in this directory, which must exist unless `--create-dirs` is also given |
| `-C offset`, `-C -` | Resumes the transfer at this byte offset, or at the end of the existing file |
| `-R` | Sets the modification time of the file to that of the remote file |
| `-L` | Follows redirects, at most 50 or the number given with `--max-redirs` |
| `-f` | Fails with status 22 on an HTTP error, such as 404. Without it, `curl` prints the error page and returns 0. `--fail-with-body` prints the page and fails |
| `-s`, `-S` | `-s` suppresses the progress meter and error messages. With `-S`, error messages are still printed |
| `-i`, `-I`, `-D file` | Includes the response headers in the output, requests only the headers, or writes the headers of all responses to a file |
| `-v` | Prints the request and response headers |
| `-w format` | Prints information after each transfer. The format can contain `\n`, `\t`, and variables such as `%{http_code}` |
| `-d data` | Sends form data with POST. `@file` sends the contents of a file without its newlines, and `@-` those of standard input. `--data-binary` preserves newlines, `--data-raw` treats `@` as an ordinary character, and `--data-urlencode name=text` encodes the text |
| `--json data` | Sends JSON with POST |
| `-F name=value` | Sends a multipart form. The value can be `@file` to upload a file, or `<file` to use its contents as text, followed by `;type=` and `;filename=`. `--form-string` uses the value literally |
| `-G` | Appends the data of `-d` to the URL |
| `-T file` | Uploads a file with PUT or FTP. `-T -` uploads standard input. With FTP, `-a` appends to the remote file |
| `-X method`, `-H 'Name: value'`, `-A agent`, `-e url` | Sets the method, a header, the `User-Agent` header, or the `Referer` header. `-H 'Name:'` removes a header |
| `-b 'name=value'`, `-b file`, `-c file`, `-j` | Sends a cookie, sends [the cookies in a file](#cookies), writes all cookies to a file at the end, or ignores the session cookies in the file of `-b` |
| `-u user:password`, `-n` | Sets the user name and password, or reads them from `~/.netrc`. Without a password, `-u` prompts for it |
| `-r first-last` | Requests only these bytes |
| `-l` | Lists only the names in an FTP directory. A URL that ends with a `/` is a directory |
| `-m seconds`, `--connect-timeout seconds` | Sets the maximum time for the transfer, or for connecting |
| `--retry number` | Retries after a timeout or a temporary server error. `--retry-delay` sets the time between attempts, and `--retry-connrefused` and `--retry-all-errors` also retry after other errors |
| `-x url`, `--noproxy list` | Uses this proxy, or uses no proxy for these hosts |
| `-k`, `--cacert file` | Does not verify the certificate of the server, or verifies it with the certificates in a file |
| `-4`, `-6`, `--http1.1`, `--compressed`, `--proto =https` | Uses only IPv4, uses only IPv6, does not use HTTP/2, requests a compressed response, or allows only these protocols |

The variables of `-w` are `http_code`, `content_type`, `errormsg`, `exitcode`,
`filename_effective`, `http_version`, `method`, `num_redirects`, `redirect_url`,
`remote_ip`, `remote_port`, `response_code`, `scheme`, `size_download`, `size_header`,
`size_upload`, `speed_download`, `time_appconnect`, `time_connect`, `time_namelookup`,
`time_starttransfer`, `time_total`, `url` and `url_effective`.

The exit status has the same meaning as in curl on other systems: 6 if the host name could
not be resolved, 7 if the connection failed, 22 for an HTTP error with `-f`, 28 after a
timeout, and 60 if the certificate could not be verified.

These things differ from curl on other systems:

*  Response headers are printed in alphabetical order, not in the order in which the
   server sent them, and end with a newline without a `\r`. `%{size_header}` counts them in
   this form.
*  The patterns `{a,b}` and `[1-9]` in a URL are not expanded, as with `-g`.
*  The file `~/.curlrc` is not read, and only HTTP Basic authentication is supported.
*  If the file of `-b` does not exist, `curl` prints a warning, unless it is also the file
   of `-c`. If the file cannot be read, or is not a cookie file, `curl` fails, so that `-c`
   does not overwrite it.
*  After a redirect to another scheme, host, or port, the cookies of `-b 'name=value'` are
   not sent.
*  With `--retry`, only the last response is printed. `-D` writes the headers of all
   responses.
*  `-T -` cannot send standard input again for a retry, a redirect, or a second URL. `curl`
   then fails with status 65, and does not send an empty file. With `-F` and `@-`, the same
   input is sent to all URLs.
*  The progress meter is a single line, and is shown only in a [terminal](#more).

smsh cannot run a downloaded program, but it can run a script: `curl -fsSL url | sh`.
Review the script first.

### wget

`wget` downloads files, and saves each under the last component of its URL. An existing
file is not overwritten: the new file is called `name.1`, `name.2` and so on. `wget`
follows redirects. If a connection is lost, it retries and resumes the download. It does
not retry if the host is not found or refuses the connection.

    $ wget https://example.com/big.zip
    $ wget -c https://example.com/big.zip
    $ wget -qO- https://example.com/notes.txt | head

| Option | What it does |
|---|---|
| `-O file` | Writes all downloads to this one file, and overwrites it. `-O -` writes to standard output |
| `-P dir` | Saves the files in this directory |
| `-c` | Resumes a partial download |
| `-nc` | Skips files that exist |
| `-N` | Downloads a file only if the remote file is newer, has a different size, or has no modification time. Overwrites the existing file |
| `-i file` | Reads URLs from this file, one on each line. `-i -` reads standard input |
| `-q`, `-nv` | Prints no messages, or only one line for each file |
| `-S` | Prints the response headers |
| `--spider` | Checks that the remote file exists, without downloading it |
| `-t number`, `-T seconds` | Sets the maximum number of attempts (20), or the time without data after which an attempt ends (900) |
| `-w seconds` | Waits this long between downloads |
| `--header line`, `-U agent`, `--referer url` | Adds a request header, or sets the `User-Agent` or `Referer` header |
| `--post-data data`, `--post-file file` | Sends this data, or the contents of the file, with POST. For another method, use `--method` with `--body-data` or `--body-file` |
| `--user name`, `--password password` | Sets the user name and password. Without them, `wget` looks for the host in `~/.netrc` |
| `--load-cookies file`, `--save-cookies file` | Sends [the cookies in a file](#cookies), or writes all cookies to a file at the end, and overwrites it. `--keep-session-cookies` also writes session cookies |
| `--max-redirect number` | Sets the maximum number of redirects (20) |
| `--no-check-certificate`, `--no-proxy`, `-4`, `-6` | Does not verify the certificate of the server, does not use a proxy, or uses only IPv4 or IPv6 |

The status is 3 if a local file could not be read or written, 4 after a network error, 5 if
the certificate could not be verified, 6 if authentication failed, and 8 if the server
returned an error.

Recursive downloads (`-r`) are not supported.

### cookies

Some sites set cookies, for example after a login, and require them in later requests.
`curl` and `wget` store them in a file if one is named. With `curl`, `-c` writes the
file and `-b` reads it. The corresponding options of `wget` are `--save-cookies` and
`--load-cookies`.

    $ curl -c ~/.cookies -d user=me -d password=secret https://example.com/login
    $ curl -b ~/.cookies https://example.com/private

With both options, `curl` starts with the cookies in the file, and writes the updated
cookies to it at the end. **`-c` alone discards the previous contents of the file.**
Without `-b` and `-c`, `curl` ignores cookies. `curl -b ''` keeps them until it exits,
for a login that uses a redirect, and `wget` always does so. To use a cookie file
whenever `curl` runs, put this alias into `~/.smshrc`:

    alias curl='curl -b ~/.cookies -c ~/.cookies'

`cookies` lists the cookies in the file, one on each line: the domain, the path, the
name, the expiry time, and `https` if the cookie is sent only over HTTPS or to the local
host. A leading period in the domain means that the cookie is also sent to subdomains.
`session` marks a session cookie, which has no expiry time. A cookie is sent only to its
domain, and only for URLs below its path. `curl -j` ignores session cookies in the file.

    $ cookies
    .example.com      /      session  2027-03-01T10:00  https
    shop.example.org  /cart  id       session           -

| Command | What it does |
|---|---|
| `cookies [site]` | Lists all cookies, or those of this domain and its subdomains |
| `cookies -v [site]` | Also prints the values, which can be as sensitive as passwords |
| `cookies -d site [name]` | Deletes the cookies of this domain and its subdomains, or only those with this name, and prints them |
| `cookies -x` | Deletes the cookies that have expired, and prints them |
| `cookies -f file ...` | Uses this file instead of `~/.cookies`, with any of the other forms |

If no cookies of the site are found, the file is not changed, and the status is 1, or 0
with `-x`. To delete all cookies, remove the file with `rm`. Deleting a cookie does not end
the session on the server.

The file has the format `cookies.txt`, which curl and wget on other systems also use. Only
its owner can read it. If two commands write the file at the same time, the result is that
of the last one.

### ftp

`ftp host` connects to an FTP server, prompts for a user name and a password, and then
accepts commands. `help` lists them. Commands can be abbreviated to any unique prefix.

    $ ftp ftp.example.com
    Name (ftp.example.com:me): anonymous
    Password:
    ftp> cd pub
    ftp> ls
    ftp> get notes.txt
    ftp> put report.pdf
    ftp> bye

**FTP is not encrypted.** Anyone on the network path can read the files and the password.
FTPS and SFTP are not supported.

| Command | What it does |
|---|---|
| `open host [port]`, `user name`, `close`, `quit` | Connects, logs in, closes the connection, or exits `ftp`. `bye` and `exit` are the same as `quit` |
| `ls [name [file]]`, `nlist` | Lists a remote directory, or only the names in it. With a file, writes the list to that local file |
| `cd`, `cdup`, `pwd` | Changes the remote directory, changes to its parent, or prints it |
| `lcd`, `lpwd` | Changes or prints the local directory. The current directory of the shell is not affected |
| `get name [file]`, `reget` | Downloads a file, or resumes a partial download. If the local file is `-`, prints it |
| `put file [name]`, `append` | Uploads a file, or appends it to a remote file |
| `mget`, `mput`, `mdelete` | Downloads, uploads, or deletes several files. The names can contain `*`, `?` and `[ ]` |
| `delete`, `rename`, `mkdir`, `rmdir` | Deletes or renames a remote file, or creates or removes a remote directory |
| `size`, `modtime` | Prints the size of a remote file, or its modification time in UTC |
| `ascii`, `binary` | Sets the transfer mode. ASCII mode converts line endings. Binary mode, the default, does not change files |
| `prompt`, `verbose`, `status` | Toggles the confirmation prompts of `mget`, `mput` and `mdelete`, toggles the output of server responses, or prints the settings |
| `quote` | Sends an FTP protocol command |

| Option | What it does |
|---|---|
| `-a` | Logs in as `anonymous` |
| `-i` | Disables the confirmation prompts of `mget`, `mput` and `mdelete` |
| `-n` | Disables the automatic login |
| `-v`, `-V` | Shows the responses of the server, or does not show them |
| `-P port` | Connects to this port |
| `-p` | Uses passive mode, which is always used |

If `~/.netrc` contains an entry for the host, its user name and password are used:

    machine ftp.example.com login me password secret

In a script, the commands can be in a here document. There are then no prompts. Without
`-n` or an entry in `~/.netrc`, the first two lines must be the user name and the
password. If a command fails, `ftp` continues with the next one, and returns status 1 at
the end:

    ftp -n ftp.example.com <<END
    user me secret
    put report.pdf
    END

`ftp ftp://host/dir/file` downloads a single file. The path of the URL is relative to the
login directory; `ftp://host//dir` is the absolute path `/dir`. This also applies to `curl`
and `wget`.

`^C` exits `ftp`, not only the current transfer.

### Proxies

`curl` and `wget` use the proxies in the variables `http_proxy`, `https_proxy` and
`all_proxy`, except for the hosts in `no_proxy`, which are separated by commas. The
variables do not need to be exported. Uppercase names are also recognized, except
`HTTP_PROXY`. Proxies from these variables are not used for `localhost` and `127.0.0.1`.
FTP never uses a proxy, not even that of `-x`.

### pbcopy and pbpaste

`pbcopy` copies standard input to the clipboard, and `pbpaste` prints the text on the
clipboard:

    $ ls -l | pbcopy
    $ pbpaste > notes.txt
    $ pbpaste | sort | pbcopy

They are the same as in macOS, but have no options. Only some apps have these commands.

The input of `pbcopy` must be UTF-8 text of at most 16 MB. Otherwise, the clipboard is not
changed. `pbpaste` does not add a newline, and prints nothing if the clipboard does not
contain text. iOS may ask for permission to paste text that was copied in another app. If
permission is denied, `pbpaste` fails.

### open

`open` opens files and URLs in the app that smsh runs in, which shows them or passes them
to another app:

    $ open report.pdf photo.jpg
    $ open https://go.dev

The app determines which types of files can be shown. `open` does not wait until they are
closed. If one of them could not be opened, the others are still opened, and the status is
1.

An argument that is the name of an existing file is a file, even if it looks like a URL.
`file:///path` also refers to a file. The option `-a` of macOS, which selects an app, is
not supported. Only some apps have this command.

### addfolder

An app on an iPad or iPhone can open only its own files and the folders that were
selected for it. `addfolder` opens the dialog of the Files app to select a folder. It
then creates a symbolic link to that folder among the app's own files. The shell and the
app can use the folder until the access is released:

    $ addfolder
    ~/Downloads -> /private/var/mobile/Containers/Shared/AppGroup/.../Downloads
    $ ls Downloads

Only some apps have this command. In a terminal, it is not available and not needed.

| Usage | What it does |
|---|---|
| `addfolder` | Adds the selected folder under its own name, with each space replaced by a `-` |
| `addfolder name` | The same, but under this name |
| `addfolder -l`, `--list` | Lists the added folders and their paths |
| `addfolder -r folder ...`, `--release` | Releases the access to each folder, and removes its link |

The dialog opens at the location where it was last used.

`$FOLDERS` is the directory that contains the links. `ls $FOLDERS/Downloads` works in any
current directory, and if `HOME` was changed.

The argument of `-r` is the name of a folder, such as `Downloads`, independent of the
current directory. An argument that contains a `/` is the path of the link or of the folder
itself. In an app with completion, Tab completes all of these.

After `-r`, the app can no longer open the folder, so save any open files in it first. The
folder and its contents are not changed. To regain access, select the folder again.

`rm -r name` and `mv name other` act on the link and not on the folder. Do not use them to
release a folder: the app creates the link again when it next starts. Commands that use a
path through the link, such as `rm name/file`, act on the original files.

### cd

`cd` keeps symbolic links in the path of the current directory. `pwd` and `$PWD` show them,
and `cd ..` returns to the directory that contains the link:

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

All other commands resolve `..` to the actual parent directory: after `cd near`, `ls ..`
lists `far`. `cd -P` does the same, and sets `PWD` to a path without symbolic links, which
`pwd -P` also prints. `-L` selects the default behavior.

### find

`find` recursively searches the directories, or the current directory if none is named, and
prints the path of each file and directory. The entries of each directory are sorted by
name. An expression selects some of them:

| Expression | True if |
|---|---|
| `-name pattern`, `-iname pattern` | The name matches the [pattern](#file-name-patterns), in which `*` also matches a leading period. `-iname` ignores case. Quote the pattern |
| `-path pattern` | The whole path matches the pattern, in which `*` also matches a `/` |
| `-type letter` | The file is of this type: `f` regular file, `d` directory, `l` symbolic link, `p` pipe, `s` socket, `b` block device, `c` character device |
| `-size n` | The size is `n` blocks of 512 bytes, rounded up. With the suffix `c`, `k`, `M` or `G`, the size is exactly `n` bytes, KB, MB or GB |
| `-mtime n` | The file was modified `n` full days ago |
| `-newer file` | The file was modified more recently than `file` |
| `! a`, `a b`, `a -o b`, `( a )` | `a` is false; both are true; either is true; `a` is true. Quote the parentheses |

For `-size` and `-mtime`, `+n` means more than `n`, and `-n` less than `n`.

| Action | What it does |
|---|---|
| `-print`, `-print0` | Prints the path, followed by a newline or a null character. If neither is given, `find` prints the files for which the whole expression is true |
| `-prune` | Does not descend into the directory |
| `-maxdepth n`, `-mindepth n` | Ignores files more than `n`, or less than `n`, levels below the starting paths. This applies to the whole search |

`find` does not follow symbolic links. `-exec` and `-delete` are not supported; use `xargs`
to process the files.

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

`grep` prints the lines of the files, or of standard input, that match an extended regular
expression, like `grep -E` on other systems. The status is 0 if any line matches, 1 if none
does, and 2 after an error.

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
| `-e pattern` | Searches for this pattern, which can start with a `-`. If it is given several times, a line must match one of the patterns. Each line of a pattern is a separate pattern |
| `-r`, `-R` | Searches the named directories recursively, or the current directory if none is named. `-r` skips symbolic links that are not named as arguments, and `-R` follows them |
| `-w` | Matches only if there is no letter, digit, or `_` before or after the match |
| `-o` | Prints each matching part on its own line. With `-v`, and for the context lines of `-A`, `-B` and `-C`, whole lines are printed |
| `-A n`, `-B n`, `-C n` | Also prints `n` lines after each match, before it, or both. File names and line numbers are followed by a `-` instead of a colon in these lines, and groups of lines are separated by `--` |
| `-H`, `-h` | Always prints file names, or never. By default, they are printed if there are several files, or with `-r` |

With `-r`, `grep` prints only `Binary file x matches` for a file that contains a null
character, and skips pipes and devices in directories. Standard input is called
`(standard input)`.

`-o` prints the longest match at each position, unless the pattern contains a non-greedy
operator such as `*?`, which matches the shortest string.

### ls

`ls` lists one name on each line, sorted by name. If several paths are given, files are
listed first, and then the contents of each directory.

| Option | What it does |
|---|---|
| `-a` | Includes hidden files, whose names start with a period, except `.` and `..` |
| `-d` | Lists directories themselves, instead of their contents |
| `-F` | Appends a character that shows the file type: `/` directory, `@` symbolic link, `*` executable file, `\|` pipe, `=` socket |
| `-h` | With `-l`, prints sizes with a unit, such as `1.5K` and `12M` |
| `-l` | Also prints the permissions, the size, the modification time, and the target of a symbolic link. The year replaces the time of day if the time is more than six months ago or in the future |
| `-R` | Lists subdirectories recursively, each after a line with its path and a colon. Symbolic links are not followed, and hidden directories are skipped without `-a` |
| `-r` | Reverses the sort order |
| `-S` | Sorts by size, largest first |
| `-t` | Sorts by modification time, newest first |
| `-1` | Prints one name on each line, which is the default |

The last of `-S` and `-t` takes effect. Files with the same size or time are sorted by name.

For a symbolic link to a directory, `ls` lists the contents of the directory, but with `-d`,
`-F` or `-l` the link itself. `ls -l link/` lists the contents of the directory.

On an iPad, iPhone or Mac, a cloud after a name, as in `notes.txt ☁`, marks a file or
directory in iCloud Drive that is not downloaded. Some apps show the icon of the Files app
instead. `ls` does not download the file, but a command that reads it does, and waits for
the download. The cloud is shown only on the screen, not in output to a pipe, a file, or
`$(ls)`.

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

`man name` shows the manual page of the command `name`, one screen at a time like
[`more`](#more). Lines are broken at the width of the screen, or at 80 columns if that is
unknown. `-w 60` sets the width to 60 columns.

Every command of smsh has a page, which describes its options, examples and exit statuses.
Statements such as `if` and `for` have pages too. The source of the pages is in
[`shell/man`](shell/man) and [`shell/netcmd/man`](shell/netcmd/man).
[`man man`](shell/man/man.md) describes how pages are found and written. An app can add its
own pages. If a name has no page, `man` returns status 1.

### more

`more` shows files, or the output of a pipeline, one screen at a time. Text that fits on the
screen is printed without waiting. Otherwise, `more` waits for a key after each screen:

| Key | What it does |
|---|---|
| Space, `f`, Page Down, `^F` | Moves forward one screen |
| `b`, Page Up, `^B` | Moves back one screen |
| `d`, `^D` | Moves forward half a screen |
| `u`, `^U` | Moves back half a screen |
| Return, `j`, Down | Moves forward one line |
| `k`, Up | Moves back one line |
| `g`, Home | Moves to the start |
| `G`, End | Moves to the end |
| `/pattern`, `?pattern` | Searches forward, or backward |
| `n`, `N` | Repeats the last search, in the same or in the opposite direction |
| `h` | Lists the keys |
| `q` | Quits |

At the end of the text, `more` shows `(END)`, and the keys that move forward quit.

The pattern is a regular expression, as in [`grep`](#grep). All matches are shown in
reverse video, and the line found moves to the top of the screen. Without a pattern, `/`
and Return searches forward for the last pattern again, and `?` and Return backward.

Several files are shown as one text, each preceded by its name. Control characters are
shown as in `^[`, and bytes that are not valid UTF-8 as in `<80>`. For moving back, `more`
keeps at most the last 64 MB of the text, and less if the lines are short.

`more` requires a terminal. If its output is a file or a pipe, if it runs in the background,
or if the app does not provide a terminal, it copies its input to standard output, as `cat`
does.

### sed

`sed` applies its script to each line, and then prints the line, unless `-n` is given or
the script starts with the characters `#n`. The commands are separated by a `;` or a
newline:

| Command | What it does |
|---|---|
| `s/pattern/replacement/flags` | Replaces the first match. The flag `g` replaces all matches, a number only the match with this number (with `g`, also all later ones), `i` or `I` ignores case, and `p` prints the line if a replacement was made |
| `y/abc/xyz/` | Replaces each character in the first list with the corresponding one in the second |
| `p`, `d` | Prints the line, or deletes it and starts the next one |
| `=` | Prints the line number |
| `q` | Quits after the current line, which is printed unless `-n` is given |
| `{ ... }` | Groups commands |
| `# ...` | Starts a comment, which ends at the newline |

A command applies to every line, or to the lines selected by an address that precedes it.
An address is a line number, `$` for the last line, `/pattern/`, `/pattern/I` to ignore
case, or two of these separated by a comma for a range. A `!` after the address selects all
other lines. Line numbers continue from one file to the next.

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

Any character can replace the `/` as the delimiter in `s` and `y`, as in
`s|/usr/bin|/bin|`. In an address, a backslash must precede the first one, as in `\|/usr|d`.
In the replacement, `&` is the matched text, and `\1` to `\9` are the matched groups. `\n`
is a newline, `\t` a tab and `\r` a carriage return, in patterns and in the replacement:
`s/\r$//` removes the carriage returns of a Windows text file. An empty pattern is the last
pattern used.

Unlike in `grep`, patterns are basic regular expressions, in which the operators `\(ab\)`,
`a\{2\}`, `a\+`, `a\?` and `a\|b` require the backslash. Without it, these characters are
ordinary. With `-E`, patterns are extended regular expressions, in which the reverse is
true.

`-i` is not supported. To edit a file in place, write to another file and rename it:
`sed s/a/b/ f >f.new && mv f.new f`. The other commands of sed (`a b c D G g H h i l N n P r
t w x`), the option `-f`, back-references such as `\1` in a pattern, and escapes such as
`\w`, `\b` and `\U` are not supported either. Each causes an error.

### sort

`sort` compares lines byte by byte, so uppercase letters sort before lowercase letters. `-n`
compares the numbers at the start of the lines, such as `-12.50`, which can have any number
of digits. A line without a number counts as 0. A number cannot have a plus sign, and ends
at a comma, so `1,000` counts as 1.

`-k start,end` compares only the fields from `start` to `end`, or to the end of the line if
`end` is omitted. Each additional `-k` is compared if all previous keys are equal. Lines
with equal keys are ordered by comparing the entire lines, or with `-u` only the first is
printed.

*  A field includes the blanks before it, unless `-t` sets a delimiter, as in `-t ,`. Write
   a tab as `-t $'\t'`.
*  The letters `n`, `f`, `r` and `b` after a key have the same meaning as the options, but
   apply only to this key. They replace the options `-b`, `-f`, `-n` and `-r` for the key.
*  `2.3` is the third character of field 2, so `-k 1.2,1.4` compares characters 2 to 4 of
   the first field.

`-k 2` is everything from field 2 to the end of the line, and `-k 2,2` is field 2 only. This
example sorts by the second field, largest number first, and then by name:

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
    sh [-efux] [-o name] [-s [argument ...]]

`sh` runs a script in a new shell. The new shell inherits the exported variables and the
current directory, but no functions or aliases, and does not affect the shell that started
it. smsh always runs the script itself, whatever its `#!` line specifies, and the line is
not required. `sh` does not search `PATH` for the script.

The last form reads the script from standard input. The commands in such a script have no
input, so `read` fails.

### telnet

`telnet` opens a TCP connection to a port of another computer, sends the input to it, and
prints the data received:

    $ telnet router
    $ telnet 192.168.1.20 2323
    $ telnet mail.example.org smtp

The connection is not encrypted, so anyone on the network path can read the data, including
passwords. Some apps do not have this command.

On port 23, `telnet` starts by negotiating TELNET options. On any other port, it opens a
plain TCP connection, and negotiates only if the server does. It can therefore connect to
any server for a text protocol. Each line can be edited, as at the prompt of the shell, and
is sent when Return is pressed, terminated by a carriage return and a newline.

Most TELNET servers request character mode. Each key is then sent immediately, including
`^C` and `^D`, and the server echoes the text. The server can also request the type and
the size of the terminal. If a server only disables echo, for a password, the text is
not shown.

`^]` shows the prompt `telnet>`, which accepts these commands:

| Command | What it does |
|---|---|
| `quit`, `close`, `^D` | Closes the connection |
| `send brk` | Sends a break, for a serial console |
| `send ayt`, `send ip` | Sends "are you there", or an interrupt |
| `send escape` | Sends a `^]` |
| Return | Returns to the connection |

While lines are edited locally, `^C` exits `telnet`, and `^D` signals the end of the input
to the server.

The input can also be a file or a pipe:

    $ printf 'HEAD / HTTP/1.0\n\n' | telnet example.com 80

After the end of such input, `telnet` waits until no data was received for a second, signals
the end to the server, and prints the data received until the server closes the connection.
A carriage return is inserted before each newline that does not have one, so a binary file
can be changed by the transfer.

The status is 0 if the connection was closed by either side, and 1 if it could not be opened
or was lost.

There are no options. `telnet` does not send the user name, or any environment variable
except `TERM`.

### tr

A set of `tr` is a list of characters, such as `abc`, in which these notations have a special
meaning:

| Notation | Characters |
|---|---|
| `a-z` | A range. A `-` at the start or the end of the set is an ordinary character |
| `[:alpha:]` | All letters. The other classes are `[:alnum:]`, `[:blank:]`, `[:cntrl:]`, `[:digit:]`, `[:graph:]`, `[:lower:]`, `[:print:]`, `[:punct:]`, `[:space:]`, `[:upper:]` and `[:xdigit:]` |
| `\n`, `\t`, `\\`, `\-` | Newline, tab, backslash, hyphen |
| `\101`, `\x41` | The byte with this octal or hexadecimal value |

Each character in `set1` is replaced by the character at the same position in `set2`. If
`set2` is shorter, its last character is repeated. With `-c`, all selected characters are
replaced by the last character of `set2`.

To convert case, use `[:lower:]` and `[:upper:]` at the same position in the two sets. Other
classes are allowed in `set2` only with `-ds`. If a class in `set1` corresponds to several
characters, as in `tr '[:upper:]' a-z`, only its ASCII characters are replaced.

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

Characters are UTF-8. A byte of 128 or more, such as `\377`, represents a byte that is not
part of a valid character, but a sequence such as `\303\251` represents the character `é`. A
character is also in a set if the set contains all of its bytes: `tr -d '\200-\377'` leaves
only ASCII. The notations `[=x=]`, and `[x*n]` in `set2`, are not supported and cause an
error.

### Reading options

`getopts` parses the options of a script, one on each call. A colon after a letter means
that the option requires a value, which is stored in `OPTARG`. `OPTIND` is the index of the
next argument to parse.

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

These features of ksh are not supported:

| ksh | In smsh |
|---|---|
| External programs: `awk`, `git`, `vi` ... | An error: "command not found", status 127, or "not a shell script", status 126, if the program is in a directory in `PATH` |
| `[[ a = b ]]` | `[ a = b ]`, or `case` to match a pattern |
| `((n++))`, `let` | `n=$((n + 1))` |
| `for ((i = 0; i < 3; i++))` | `for i in $(seq 0 2)` |
| `x+=text` | `x=${x}text` |
| Arrays | None |
| `{a,b}`, `<( )`, `&>`, `\|&` | None |
| `2 ** 3`, fractions | None |
| `select`, `print`, `time`, `jobs` | None. Use `echo` or `printf` for `print` |
| `;&` in `case` | None |
| `set -o name` | Only `errexit`, `manview`, `noglob`, `nounset`, `pipefail` and `xtrace` |

`(( ))` is parsed as two nested subshells. `((n++))` therefore reports that the command
`n++` is not found, and does not change `n`. A `>` in the expression is a redirection, which
can create or overwrite a file.

These features behave differently:

*  `readonly` does not prevent changes to a variable.
*  `typeset` ignores its options, and can be used only in a function.
*  A script cannot use an alias for an incomplete statement that it defines itself, as
   described under [Aliases](#aliases).
*  `echo` interprets escape sequences such as `\t` only with `-e`.
*  A [script run by name](#scripts-as-commands) runs in the current shell, so its variables
   persist. ksh runs it in a separate process.
*  `.` looks for its file in the current directory, and does not search `PATH`.
*  Background commands run in the same process as the shell. `$!` is therefore always 0,
   `kill`, `fg` and `^Z` do not exist, and the commands are terminated when smsh exits.
*  Pipes have no buffer: a write waits until the reader has read all of the data. Therefore
   `{ echo a; echo b >f; } | true` never creates `f`, which ksh often does.
*  The `umask` applies to the whole process. A mask set in `( )` remains in effect afterward,
   and is shared by all shells in the same app.
*  `^C` does not interrupt a command that is waiting to open a file, such as a FIFO without
   a writer.
