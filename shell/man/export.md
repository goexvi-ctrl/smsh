# export - export variables to the environment

`export` passes variables on to the scripts that are run with `sh`. A variable that is not exported is known only to this shell.

```
export name[=value] ...
export [-p]
```

With a `=`, the variable gets this value too. A name that has no value gets an empty one. A variable stays exported when its value changes later, until `unset` removes it.

A script run by its name, without `sh`, runs in this shell, and sees all variables, exported or not.

## Options

| Option | What it does |
|---|---|
| `-p` | Lists the exported variables, as commands that would set them again. `export` alone does the same. Names after it are ignored |

There is no `-n` to take the mark away again.

## Examples

```
export EDITOR=vi
export PATH="$HOME/tools:$PATH"
```

Pass a variable on to one command only:

```
LANG=C sh report.sh
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A name is not valid; the others were exported |
| 2 | The options were wrong |

## See Also

- [env](help:env), which lists them without the `export`
- [set](help:set), which lists all variables
- [unset](help:unset), which removes one
