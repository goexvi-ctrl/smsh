# smsh - run a shell script from stdin, -c, or a file

`smsh` is a command interpreter similar to ksh, in which all commands are builtin. It runs a script from a file, the argument of `-c`, or standard input, or reads commands interactively from a terminal. It does not run external programs.

```
smsh [-efux] [-o name] [file [argument ...]]
smsh [-efux] [-o name] -c commands [name [argument ...]]
```

This page describes the program `smsh`, which is started from another shell. Within smsh, `smsh` is another name for the command [sh](help:sh).

## Options

| Option | What it does |
|---|---|
| `-c commands` | Runs the commands in this argument. The next argument is `$0`, and the rest are the positional parameters. If combined with other options, `c` must be the last letter, as in `-ec` |
| `-e`, `-f`, `-u`, `-x`, `-o name` | Set shell options, as described in [set](help:set) |
| `-h`, `--help` | Prints a summary of the usage |

## Interactive Use

An interactive shell first runs the commands in `.smshrc` in the home directory, if that file exists. Use it to set `PATH` and `PS1`, and to define functions and aliases. An `exit` in it terminates only the processing of the file.

| Variable | Meaning |
|---|---|
| `PS1` | The prompt. The default is `smsh$` and a space |
| `PS2` | The prompt for the continuation of an incomplete command |

Prompts are printed literally: the escapes of bash, such as `\w`, are not supported.

`^C` interrupts the current command or discards the current line. `exit` or `^D` exits the shell. There is no command history.

## Examples

```
smsh
smsh -c 'seq 3 | tail -n 1'
smsh report.sh Ann
```

## Exit Status

The exit status is that of the last command, or

| Status | Meaning |
|---|---|
| 1 | An option was invalid, or its value is missing |
| 2 | The script contains a syntax error, or the name after `-o` is unknown |
| 127 | The file could not be read, or the last command was not found |
| 130 | Interrupted by `^C` |

## See Also

- [help](help:help), which lists the commands
- [man](help:man), which shows manual pages
