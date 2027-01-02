# help - list builtin commands

`help` lists the builtin commands, with a short description of each.

```
help
```

The list depends on the app that smsh runs in, which can add or omit commands. Functions, aliases, and scripts are not listed. Neither are the reserved words `case`, `for`, `function`, `if`, `until` and `while`, which also have manual pages.

For the full description of a command, use `man`. Most commands also print a list of their options if given an invalid one, as in `ls --options`.

## Examples

Show the list a screen at a time:

```
help | more
```

Find the commands that work with directories:

```
help | grep director
```

## Exit Status

The exit status is always 0.

## See Also

- [man](help:man), which shows manual pages
- [type](help:type), which shows how a name is interpreted
