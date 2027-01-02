# source - run a script in the current shell

`source` runs the commands in a file as if they had been typed into the current shell. Changes that the file makes to variables, functions, aliases, options, and the current directory persist.

```
source file [argument ...]
. file [argument ...]
```

The command `.` is the same as `source`, and is more portable. Error messages begin with `.` for both.

The file does not need a `#!` line. `source` does not search `PATH` for it.

Arguments replace the positional parameters while the file runs. Without arguments, the file uses those of the current shell, and can change them with `set` or `shift`.

`return` terminates the file. `exit` terminates the shell that runs it.

## Examples

Read the startup file again after changing it:

```
. ~/.smshrc
```

Share functions between scripts:

```
cat >lib.sh <<'END'
say() { echo "== $*"; }
END
. ./lib.sh
say hello
```

## Other Ways to Run a Script

| Command | Where the script runs |
|---|---|
| `. ./tidy.sh` | In the current shell, with its aliases and options |
| `tidy` | In the current shell, but with its own aliases, options, and `EXIT` trap. `exit` terminates only the script. The file must start with a `#!` line that names a shell, and is found along `PATH` |
| `sh tidy.sh` | In a new shell, which cannot affect the current one |

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The file contains no commands |
| 1 | No file was named, or it could not be read or contains a syntax error. No command was run |
| other | The status of the last command, or the one given to `return` |

## See Also

- [sh](help:sh), which runs a script in a new shell
- [return](help:return), which terminates the file
