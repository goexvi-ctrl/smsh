# if - run commands if a condition is true

`if` runs a list of commands if a condition is true, and optionally another list if it is false. The condition is itself a command: it is true if the command returns status 0.

```
if commands
then commands
[elif commands
then commands] ...
[else commands]
fi
```

If the last command after `if` returns 0, the commands after `then` run. Otherwise, each `elif` condition is evaluated in turn, and the commands after the `then` of the first true one run. If no condition is true, the commands after `else` run.

Any command can be a condition. Use `[`, which is the command [test](help:test), to compare strings or numbers, or to test files. A `!` and a space before a command negate its status.

`if`, `then`, `elif`, `else` and `fi` are reserved words and not builtin commands, so `help` does not list them. They are recognized only as the first word of a command, so `then`, `elif`, `else` and `fi` usually follow a semicolon or a newline.

A redirection or a pipe after the `fi` applies to the whole statement.

## Examples

```
if [ -f notes.txt ]; then cat notes.txt; fi
```

Test several conditions in order:

```
if grep -q bread list; then
    echo "there is bread"
elif grep -q milk list; then
    echo "there is only milk"
else
    echo "there is neither"
fi
```

Create a directory if it does not exist:

```
if ! [ -d backup ]; then mkdir backup; fi
```

## Exit Status

The exit status is that of the last command that ran after a `then` or the `else`, or 0 if none ran.

## See Also

- [test](help:test), which evaluates conditions
- [case](help:case), which compares a word with patterns
- [while](help:while), which repeats commands while a condition is true
