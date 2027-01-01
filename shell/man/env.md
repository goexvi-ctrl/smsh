# env - print exported variables or run a command with them

`env` prints the exported variables, or runs a command for which some of them are different.

```
env [name=value ...] [command [argument ...]]
```

Without a command, `env` prints a line `name=value` for each variable, sorted by name, with those of its arguments.

The command is a builtin command or a script along `PATH`, and not a function or an alias. The variables have the new values only while it runs. The command runs in this shell, so other variables that a script sets stay, and so does the directory it changes to. To keep a script from doing that, write `env name=value sh file`.

There are no options, such as the `-i` of other systems.

## Examples

```
env
env | grep '^PATH='
env GREETING=hello sh -c 'echo "$GREETING"'
```

In the shell, the word `env` is not needed for that:

```
GREETING=hello sh -c 'echo "$GREETING"'
```

## Exit Status

The status is that of the command, or

| Status | Meaning |
|---|---|
| 0 | There was no command, and the variables were printed |
| 126 | There is a file with the name, but it is not a script |
| 127 | There is no such command |

## See Also

- [export](help:export), which exports variables
- [set](help:set), which lists all variables
