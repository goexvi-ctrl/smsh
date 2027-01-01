# eval - evaluate arguments as a command

`eval` joins its arguments with a space between them, and runs the result as a command line, in this shell.

```
eval [argument ...]
```

The text is read by the shell twice: once as the arguments of `eval`, and then as commands. So variables in it can hold any part of a command, also its quotation marks, pipes and redirections.

> Do not use `eval` on a text from someone else, such as the name of a file. Whatever commands are in it will run.

## Examples

Run a command that is in a variable:

```
cmd='ls | sort -r'
eval "$cmd"
```

Get the value of a variable whose name is in another:

```
name=HOME
eval "value=\$$name"
echo "$value"
```

## Exit Status

The status is that of the last command, 0 if there is nothing to run, and 1 if the text has a syntax error.

## See Also

- [source](help:source), which runs the commands in a file
- [sh](help:sh), which runs them in a new shell
