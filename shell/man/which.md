# which - locate a command

`which` prints the path of each named script, or the name or definition of each other kind of command.

```
which name ...
```

| The name is | What `which` prints |
|---|---|
| A script in the directories in `PATH` | The path of the script |
| A function or a builtin command | The name |
| An alias | The command that defines it |
| None of these | Nothing |

If several apply, the order of precedence is alias, function, builtin command, script. Commands such as `ls` are builtin and have no path. There are no options.

## Examples

Show the contents of a script:

```
cat "$(which greet)"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name was not found |

## See Also

- [type](help:type), which describes each name in words
- [command](help:command), which does the same with `-v`
