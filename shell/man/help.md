# help - list builtin commands

`help` prints the names of all commands, with a line about each.

```
help
```

The list has the commands that smsh has here: an app can add some, and leave others out. Your functions, aliases and scripts are not in it. `help` ignores its arguments.

To learn more about a command, read its page with `man`. Most commands also print a list of their options if you give them one that they do not have, as in `ls --options`.

## Examples

Show the list a screen at a time:

```
help | more
```

Find the commands that have to do with directories:

```
help | grep director
```

## Exit Status

It is always 0.

## See Also

- [man](help:man), which shows the page of a command
- [type](help:type), which says what a name would run
