# seq - print a sequence of numbers

`seq` prints whole numbers, one on each line.

```
seq last
seq first last
seq first step last
```

Without the first number, it starts at 1. Without a step, it counts up by 1. If the last number is already passed at the start, it prints nothing: `seq 5 1` does not count down, as it does on macOS, but `seq 5 -1 1` does.

Numbers can be negative, but cannot have a fraction. There are no options: for numbers with zeros before them, use `printf`.

## Examples

```
seq 5
seq 10 20
seq 10 -2 0
```

Do something ten times:

```
for i in $(seq 10); do echo "round $i"; done
```

Write numbers of three digits:

```
printf '%03d\n' $(seq 8 11)
```

## Exit Status

It is 0, and 1 if an argument is not a whole number, the step is 0, there are none or more than three, or the numbers cannot be written.

## See Also

- [printf](help:printf), which prints by a format
