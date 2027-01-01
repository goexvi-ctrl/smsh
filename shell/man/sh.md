# sh - run a shell script from stdin, -c, or a file

`sh` runs a script in a new shell.

```
sh [-efux] [-o name] file [argument ...]
sh [-efux] [-o name] -c commands [name [argument ...]]
sh [-efux] [-o name] [-s [argument ...]]
```

The first form runs a file, the second the commands in its argument, and the third what it reads from standard input. `smsh` is another name for the same command.

The new shell gets the exported variables of this one, and its current directory, but no functions, aliases, options or other variables. Nothing that the script does to its own variables and its directory changes this shell. The script always runs in smsh, whatever its `#!` line says, and needs no such line. `sh` does not look for the file along `PATH`, and does not read `.smshrc`.

## Options

| Option | What it does |
|---|---|
| `-c` | Takes the commands from the next argument. The one after that is `$0`, and the rest are `$1`, `$2` and so on |
| `-s` | Takes the script from standard input although there are arguments, which are `$1`, `$2` and so on. Without arguments it is not needed |
| `-e`, `-f`, `-u`, `-x`, `-o name` | Turn on options of the shell, as [set](help:set) does |

A `-` alone is the name of a file, and not standard input. There is no `-n` to check a script without running it.

## Examples

```
sh build.sh
sh -x build.sh
sh -c 'cd /tmp && ls'
```

Run the lines that another command prints:

```
ls *.txt | sed 's/.*/cp "&" "&.bak"/' | sh
```

In vi, `!}sh` runs the lines of a paragraph, and replaces them with what they print.

## Input

The commands of a script from a file or `-c` have the standard input of `sh`. Those of a script that comes from standard input have none, so a `read` in it fails.

`sh` alone at a prompt reads commands until `^D`, and only then runs them.

## Exit Status

The status is that of the last command of the script, or

| Status | Meaning |
|---|---|
| 2 | The options were wrong, or the script is not valid, and nothing of it has run |
| 127 | The file could not be read, or the last command of the script does not exist |
| 130 | `^C` ended the script |

## See Also

- [source](help:source), which runs a script in this shell, and compares the ways to run one
- [smsh](help:smsh), for the program of that name
