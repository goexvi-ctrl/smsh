# command - run a builtin or a script, bypassing functions

`command` runs the named command or script, ignoring an alias or function of the same name.

```
command name [argument ...]
command -v name ...
```

`command` looks for a builtin command first, and then for a script in the directories in `PATH`. A name that contains a slash is the path of a script.

## Options

| Option | What it does |
|---|---|
| `-v` | Prints how the shell interprets each name, without running it: the name of a function or builtin command, the path of a script, or the definition of an alias. Prints nothing for an unknown name |

## Examples

Define a function that replaces a command and calls the original:

```
cd() { command cd "$@" && ls; }
```

Test whether a command exists, as some apps do not have `more`:

```
command -v more >/dev/null || alias more=cat
```

## Exit Status

The exit status is that of the command, or

| Status | Meaning |
|---|---|
| 1 | With `-v`, a name was not found |
| 2 | An option was invalid |
| 126 | A file with the name of the command was found, but it is not a script |
| 127 | The command was not found |

## See Also

- [type](help:type), which describes each name in words
- [which](help:which), which is the same as `command -v`
