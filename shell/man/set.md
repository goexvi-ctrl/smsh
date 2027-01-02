# set - set shell options or positional parameters

`set` sets or unsets shell options, and replaces the positional parameters `$1`, `$2`, and so on. Without arguments, it lists all variables and their values.

```
set [-efux] [+efux] [-o name] [+o name] [argument ...]
set -- [argument ...]
set
```

Arguments after the options become the positional parameters. Use `--` if the first one could start with a `-`. `set --` alone removes all positional parameters.

## Options

A `-` sets an option, and a `+` unsets it.

| Option | What it does |
|---|---|
| `-e`, `-o errexit` | Exits the shell when a command fails, except in a condition or before `&&` or `\|\|` |
| `-f`, `-o noglob` | Disables the expansion of file name patterns |
| `-u`, `-o nounset` | Treats the expansion of an unset variable as an error |
| `-x`, `-o xtrace` | Prints each command to standard error before it runs, prefixed with a `+` |
| `-o manview` | Makes [man](man.md) ask the terminal to show each page itself |
| `-o pipefail` | Returns a failure status from a pipeline if any command in it fails, not only the last |
| `-o` alone | Lists the options and their state |
| `+o` alone | Prints commands that restore the current options |

The variable `$-` contains the letters of the options that are set. An app can start its shell with options set, as iPadSSH can with `manview`. A script run by name or with `sh` starts with all options unset, and its changes do not affect the calling shell. A file run with [source](source.md) shares the options of the shell.

At the prompt, `set -e` exits the interactive shell when a command fails.

## Examples

Exit a script at the first error:

```
set -euo pipefail
```

Trace a few commands:

```
set -x
ls *.txt | wc -l
set +x
```

Split a string into words:

```
line='Ann 31 Rome'
set -- $line
echo "$3"
```

## Exit Status

The exit status is 0, or 1 if an option is invalid.

## See Also

- [shift](shift.md), which removes positional parameters
- [unset](unset.md), which removes variables
- [export](export.md), which exports variables
- [sh](sh.md), which accepts the same options
