# exec - apply redirections to the shell (no external exec)

`exec`, with redirections and no command, changes where all further commands of the shell read and write.

```
exec redirection ...
```

In other shells, `exec` can also replace the shell by a program. smsh starts no programs: `exec name` fails, even if the name is that of a smsh command, and the script goes on.

A redirection made in a subshell, in `( )`, ends with it. That of a script run by its name ends with the script.

Only standard input, output and error can be redirected, which are 0, 1 and 2.

## Examples

Write everything that a script prints to a file, errors too:

```
exec >log.txt 2>&1
```

Do so only for a part of it:

```
(
    exec >list.txt
    date
    ls
)
```

At the prompt, `exec >file` sends all that later commands print, except error messages, to the file, until you leave the shell or, in a terminal, type `exec >/dev/tty`. Use the second form there. `exec 2>file` hides the prompt too, and `exec <file` runs the commands in the file and then ends the shell.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The redirections are in place |
| 1 | A file could not be opened, or what was redirected is not 0, 1 or 2 |
| 127 | There was the name of a command, which is not run |

## See Also

- [eval](help:eval), which runs a text as a command
