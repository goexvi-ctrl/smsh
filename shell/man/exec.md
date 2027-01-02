# exec - apply redirections to the shell (no external exec)

`exec` applies redirections to the current shell. They remain in effect for all subsequent commands.

```
exec redirection ...
```

Redirections made in a subshell end with the subshell, and those made in a script run by name end with the script. Only standard input (0), standard output (1), and standard error (2) can be redirected.

In other shells, `exec command` replaces the shell with a program. smsh does not run programs, so `exec command` fails, and the script continues.

## Examples

Write all output of a script, including errors, to a file:

```
exec >log.txt 2>&1
```

Redirect only part of a script:

```
(
    exec >list.txt
    date
    ls
)
```

In an interactive shell, `exec >file` redirects the output of all subsequent commands. In a terminal, `exec >/dev/tty` restores it. `exec 2>file` also redirects the prompt. `exec <file` runs the commands in the file and then exits the shell.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be opened, or the file descriptor is not 0, 1, or 2 |
| 127 | A command was given |

## See Also

- [eval](help:eval), which runs a string as a command
