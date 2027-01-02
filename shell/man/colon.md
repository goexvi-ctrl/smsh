# : - null command

`:` ignores its arguments and returns true, which is a status of 0.

```
: [argument ...]
```

The shell still expands the arguments and performs any redirections. `:` is mostly used for these side effects.

## Examples

Loop until interrupted by `^C`:

```
while :; do date; sleep 1; done
```

Set a variable to a default value if it is unset or empty:

```
: ${EDITOR:=vi}
```

Create an empty file, or truncate an existing one:

```
: >notes.txt
```

Provide a command where the syntax requires one:

```
if grep -q milk list; then :; else echo milk >>list; fi
```

## Exit Status

The exit status is 0, or 1 if a redirection fails.

## See Also

- [true](help:true), which does the same
