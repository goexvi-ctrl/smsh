# exit - exit the shell

`exit` terminates the current shell or script, and returns an exit status to its caller.

```
exit [status]
```

The default status is that of the last command. A status outside 0 to 255 is reduced to its low 8 bits: 256 becomes 0, and -1 becomes 255.

| Used in | What `exit` terminates |
|---|---|
| An interactive shell | The shell |
| A script run by name or with `sh` | The script |
| A file run with `.` or `source` | The shell or script that runs the file |
| `.smshrc` | Only the processing of that file |
| A subshell: `( )`, `$( )`, or any command of a pipeline except the last | Only the subshell |

Before the shell exits, it runs the commands of the `EXIT` trap. When the program `smsh` exits, its background commands are terminated. Use `wait` first to let them finish.

## Examples

```
[ -f "$1" ] || { echo "no such file: $1" >&2; exit 1; }
```

## Exit Status

`exit` does not return. The caller finds the status in `$?`.

## See Also

- [return](help:return), which returns from a function
- [trap](help:trap), which sets commands to run at exit
- [wait](help:wait), which waits for background commands
