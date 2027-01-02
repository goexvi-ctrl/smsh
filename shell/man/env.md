# env - print exported variables or run a command with them

`env` prints the exported variables, or runs a command with additional or changed variables.

```
env [name=value ...] [command [argument ...]]
```

Without a command, `env` prints the exported variables and those in its arguments, one `name=value` on each line, sorted by name.

The command is a builtin command or a script in the directories in `PATH`. Functions and aliases are ignored. The variables have the given values only while the command runs.

The command runs in the current shell, so a script can change other variables and the current directory. To prevent that, use `env name=value sh file`.

There are no options; `-i` is not supported.

## Examples

```
env
env | grep '^PATH='
env GREETING=hello sh -c 'echo "$GREETING"'
```

The shell can set variables for a command without `env`:

```
GREETING=hello sh -c 'echo "$GREETING"'
```

## Exit Status

The exit status is that of the command, or

| Status | Meaning |
|---|---|
| 0 | No command was given |
| 126 | A file with the name of the command was found, but it is not a script |
| 127 | The command was not found |

## See Also

- [export](help:export), which exports variables
- [set](help:set), which lists all variables
