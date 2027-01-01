# : - null command

`:` does nothing, and succeeds.

```
: [argument ...]
```

The shell expands the arguments before `:` ignores them, and that is mostly what it is used for. Redirections take place too.

## Examples

Repeat something until `^C` stops it:

```
while :; do date; sleep 1; done
```

Give a variable a value, unless it has one that is not empty:

```
: ${EDITOR:=vi}
```

Create an empty file, or empty one that is there:

```
: >notes.txt
```

Do nothing where the shell wants a command:

```
if grep -q milk list; then :; else echo milk >>list; fi
```

## Exit Status

It is 0. If a redirection fails, `:` does not run, and the status is 1. If the expansion of an argument fails, as `: ${1:?no file}` does without an argument, a script ends with status 1.

## See Also

- [true](help:true), which does the same
