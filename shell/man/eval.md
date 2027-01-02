# eval - evaluate arguments as a command

`eval` joins its arguments with spaces, and runs the resulting string as a command in the current shell.

```
eval [argument ...]
```

The shell parses the string again after the arguments were expanded. Variables can therefore contain any part of a command, including quotation marks, pipes, and redirections.

> Do not use `eval` with untrusted input, such as file names. Any command in it is run.

## Examples

Run a command stored in a variable:

```
cmd='ls | sort -r'
eval "$cmd"
```

Get the value of a variable whose name is in another variable:

```
name=HOME
eval "value=\$$name"
echo "$value"
```

## Exit Status

The exit status is that of the last command, 0 if there is no command, or 1 if the string contains a syntax error.

## See Also

- [source](help:source), which runs the commands in a file
- [sh](help:sh), which runs commands in a new shell
