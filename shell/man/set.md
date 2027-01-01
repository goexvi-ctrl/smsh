# set - set shell options or positional parameters

`set` turns options of the shell on and off, and replaces the arguments `$1`, `$2` and so on.

```
set [-efux] [+efux] [-o name] [+o name] [argument ...]
set -- [argument ...]
set
```

Without anything after it, `set` lists all variables with their values.

If there are arguments after the options, they become `$1`, `$2` and the rest. The argument `--` ends the options, so that an argument can start with a `-`. `set --` alone leaves no arguments.

## Options

A `-` turns an option on, and a `+` turns it off.

| Option | What it does |
|---|---|
| `-e`, `-o errexit` | Ends the script when a command fails, except in a condition or before `&&` or `\|\|` |
| `-f`, `-o noglob` | Does not replace patterns such as `*` by the names of files |
| `-u`, `-o nounset` | Treats the use of a variable that is not set as an error |
| `-x`, `-o xtrace` | Prints each command before it runs, after a `+`, to standard error |
| `-o pipefail` | Makes a pipe fail if any command in it does, and not only the last |
| `-o` alone | Lists the options, with `on` or `off` |
| `+o` alone | Prints the commands that would set the options as they are now |

`$-` has the letters of the options that are on. A script run by its name starts with all of them off, and when it ends yours are as before.

`set -e` at the prompt ends the shell itself when a command fails.

## Examples

Begin a script that stops at the first error:

```
set -euo pipefail
```

See what a few lines do:

```
set -x
ls *.txt | wc -l
set +x
```

Split a text into words:

```
line='Ann 31 Rome'
set -- $line
echo "$3"
```

## Exit Status

It is 0, and 1 if there is no such option.

## See Also

- [shift](help:shift), which drops the first arguments
- [export](help:export), which passes variables on
- [sh](help:sh), which takes the same options
