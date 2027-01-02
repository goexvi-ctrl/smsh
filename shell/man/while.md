# while - repeat commands while a condition is true

`while` repeats a list of commands as long as a condition is true. `until` repeats it as long as the condition is false. The condition is itself a command: it is true if the command returns status 0.

```
while commands
do commands
done
until commands
do commands
done
```

The condition is evaluated before each iteration, so the body may not run at all. If the condition consists of several commands, the status of the last one is used.

`while`, `until`, `do` and `done` are reserved words and not builtin commands, so `help` does not list them. They are recognized only as the first word of a command, so `do` and `done` usually follow a semicolon or a newline.

A redirection or a pipe after the `done` applies to the whole loop, including the condition.

## Examples

Count down:

```
n=3
while [ "$n" -gt 0 ]; do
    echo "$n"
    n=$((n - 1))
done
```

The arithmetic command `((n--))` of ksh is not supported.

Read a file line by line:

```
while read -r name age; do
    echo "$name is $age"
done <ages.txt
```

Wait until a file exists:

```
until [ -e ready.txt ]; do sleep 1; done
```

## Exit Status

The exit status is that of the last command that ran in the body, or 0 if the body did not run.

## See Also

- [for](help:for), which runs commands once for each word
- [test](help:test), which evaluates conditions
- [read](help:read), which reads a line
- [break](help:break), which terminates a loop
- [continue](help:continue), which starts the next iteration
