# exit - exit the shell

`exit` ends the shell, or the script that it is in.

```
exit [status]
```

Without a status, that of the last command is passed on. So it is too if the argument is not a number. Of a number that is not from 0 to 255, only the last eight bits count: 256 is 0, and -1 is 255.

| Where it is | What `exit` ends |
|---|---|
| At the prompt | The shell |
| In a script run by its name or with `sh` | The script |
| In a file run with the command `.` | The shell that runs the file |
| In `.smshrc` | Only that file |
| In `( )`, `$( )` or a part of a pipe that is not the last | Only that part |

Before the shell ends, the commands of an `EXIT` trap run. An `exit` without a status among them keeps the status that the shell was ending with. Commands that are still running in the background end with the shell; write `wait` before `exit` if they are to finish.

## Examples

```
[ -f "$1" ] || { echo "no such file: $1" >&2; exit 1; }
```

## Exit Status

The status of the shell is the one given, which its caller finds in `$?`.

## See Also

- [return](help:return), which leaves only a function
- [trap](help:trap), for commands to run at the end
- [wait](help:wait), which waits for what runs in the background
