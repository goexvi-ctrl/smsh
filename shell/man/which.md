# which - locate a command

`which` prints what each name stands for when it is used as a command.

```
which name ...
```

| The name is | What `which` prints |
|---|---|
| a script along `PATH` | The path of its file |
| a function or a builtin command | The name |
| an alias | The command that defines it |
| none of these | Nothing |

If a name is several of these, the alias counts first, then the function, the builtin and the script. Unlike in other systems, commands such as `ls` are in no file, and `which` prints only their names.

## Examples

Look at the script behind a command:

```
cat "$(which greet)"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All names were found |
| 1 | One of them was not |

There are no options: what starts with a `-` is a name too.

## See Also

- [type](help:type), which says it in words
- [command](help:command), of which `command -v` does the same
