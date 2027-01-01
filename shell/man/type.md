# type - describe a command name

`type` says what each name would run.

```
type name ...
```

It looks in the order in which the shell does: aliases, functions, builtin commands, and then the scripts along `PATH`. Words of the language such as `if` are not found.

## Examples

```
type cd ll greet nosuch
```

If `ll` is an alias and `greet` a script in your `bin`, that prints something like

```
cd is a shell builtin
ll is an alias for 'ls -l'
greet is /home/me/bin/greet.sh
nosuch: not found
```

The last line is an error message, and goes to standard error.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All names were found |
| 1 | One of them was not |

There are no options: what starts with a `-` is a name too.

## See Also

- [which](help:which), which prints only the file or the name
- [command](help:command), which runs a builtin or a script although there is a function with its name
