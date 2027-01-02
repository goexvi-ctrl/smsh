# export - export variables to the environment

`export` marks variables for export to the environment of scripts run with `sh`. Other variables are visible only in the current shell.

```
export name[=value] ...
export [-p]
```

With `=value`, `export` also sets the variable. An unset variable is set to the empty string. A variable remains exported until `unset` removes it.

A script run by name runs in the current shell, and has access to all variables, exported or not.

## Options

| Option | What it does |
|---|---|
| `-p` | Prints the exported variables, in the form of `export` commands. This is also the default without arguments |

The option `-n` is not supported.

## Examples

```
export EDITOR=vi
export PATH="$HOME/tools:$PATH"
```

Export a variable to a single command:

```
LANG=C sh report.sh
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name is invalid. The other variables are still exported |
| 2 | An option was invalid |

## See Also

- [env](help:env), which prints the environment or runs a command in a changed one
- [set](help:set), which lists all variables
- [unset](help:unset), which removes variables
