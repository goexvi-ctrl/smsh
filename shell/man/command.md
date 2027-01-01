# command - run a builtin or a script, bypassing functions

`command` runs a command even if there is a function with its name.

```
command name [argument ...]
command -v name ...
```

It looks for a builtin command first, and then for a script along `PATH`. A function or an alias does not count.

## Options

| Option | What it does |
|---|---|
| `-v` | Runs nothing, and prints what each name stands for: the name itself for a function or a builtin, the file for a script, and for an alias the command that defines it. For a name that is nothing it prints nothing |

## Examples

Write a function that has the name of a command, and uses it:

```
cd() { command cd "$@" && ls; }
```

Find out whether there is a command, as not every app has `more`:

```
command -v more >/dev/null || alias more=cat
```

## Exit Status

The status is that of the command, or

| Status | Meaning |
|---|---|
| 1 | With `-v`, one of the names is nothing that can be run |
| 2 | The options were wrong |
| 126 | There is a file with the name, but it is not a script |
| 127 | There is no such command |

Without a name, `command` does nothing, and the status is 0.

## See Also

- [type](help:type), which says it in words
- [which](help:which), which does the same as `command -v`
