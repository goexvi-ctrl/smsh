# type - describe a command name

`type` prints how the shell interprets each name when it is used as a command.

```
type name ...
```

Names are looked up in the order that the shell uses: aliases, functions, builtin commands, and then scripts in the directories in `PATH`. Reserved words such as `if` are not found. There are no options.

## Examples

```
type cd ll greet nosuch
```

If `ll` is an alias and `greet` is a script in `~/bin`, this prints

```
cd is a shell builtin
ll is an alias for 'ls -l'
greet is /home/me/bin/greet.sh
nosuch: not found
```

The last line is an error message, and is written to standard error.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name was not found |

## See Also

- [which](help:which), which prints only the path or the name
- [command](help:command), which runs a command, ignoring aliases and functions
