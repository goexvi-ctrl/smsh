# source - run a script in the current shell

`source` runs the commands in a file as if they had been typed here. The variables, functions, aliases and options that the file sets, and the directory it changes to, stay.

```
source file [argument ...]
. file [argument ...]
```

The command `.` is the same, under the name that every shell has for it, and so the usual one in scripts. Error messages have that name too.

The file is the path of a text file, which needs no `#!` line. It is looked for in the current directory, and not along `PATH`.

With arguments, `$1`, `$2` and the rest are those while the file runs, and the old ones after it. Without any, the file sees the arguments of the shell, and a `set --` or `shift` in it changes them.

`return` ends the file. `exit` ends the shell that runs it, and not only the file.

## Examples

Read the startup file again after a change:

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

| Written | What happens |
|---|---|
| `. ./tidy.sh` | It runs in this shell, and sees its aliases |
| `tidy` | It runs in this shell too, but `exit` ends only the script, which has options, aliases and an `EXIT` trap of its own. The file has to start with `#!` and the name of a shell, and is looked for along `PATH` |
| `sh tidy.sh` | It runs in a new shell, and changes nothing in this one |

## Exit Status

The status is that of the last command that ran, or the one given to `return`, and 0 if the file has no commands. It is 1 if there was no name, or the file could not be read, or is not valid as a script. Then nothing in it has run.

## See Also

- [sh](help:sh), which runs a script in a new shell
- [return](help:return), which ends the file
