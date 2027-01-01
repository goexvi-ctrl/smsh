# smsh - run a shell script from stdin, -c, or a file

`smsh` is a shell in the style of ksh, all of whose commands are built in. It never starts another program.

```
smsh [-efux] [-o name] [file [argument ...]]
smsh [-efux] [-o name] -c commands [name [argument ...]]
```

Within the shell, the command `smsh` is another name of `sh`. [Its page](help:sh) has the details. The rest of this page is about the program `smsh`, which you start from another shell.

With a file, or with `-c`, it runs that and ends. Without either, it reads commands from standard input. If that is a terminal, it prints a prompt and runs each line as you type it.

## Options of the Program

| Option | What it does |
|---|---|
| `-c commands` | Runs these commands. The argument after them is `$0`, and the rest are `$1`, `$2` and so on. In one word with other options the `c` is the last letter, as in `-ec` |
| `-e`, `-f`, `-u`, `-x`, `-o name` | Turn on options of the shell, as [set](help:set) does |
| `-h`, `--help` | Prints a short help, and ends |

## At the Terminal

First it runs the commands in the file `.smshrc` in your home directory, if there is one. That is the place for `PATH`, `PS1`, functions and aliases. An `exit` in it ends only the file.

The prompt is `PS1`, which is `smsh$` and a space at first. When a line leaves something open, such as a quotation mark or an `if` without its `fi`, the prompt is `PS2` until that is closed. Both are printed as they are, so the `\w` of bash does not work in them.

`^C` stops the command that is running, or drops the line that you are typing. `exit` or `^D` ends the shell. There is no history of commands.

## Examples

```
smsh
smsh -c 'seq 3 | tail -n 1'
smsh report.sh Ann
```

## Exit Status

The status is that of the last command, or

| Status | Meaning |
|---|---|
| 1 | There is no such option, or the value of one is missing |
| 2 | The script is not valid, or there is no option with the name after `-o` |
| 127 | The file could not be read, or the last command does not exist |
| 130 | `^C` ended the script. The ksh of macOS shows 258 |

## See Also

- [help](help:help), which lists the commands
- [man](help:man), which shows the page of a command
