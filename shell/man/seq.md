# seq - print a sequence of numbers

`seq` prints a sequence of integers, one on each line.

```
seq last
seq first last
seq first step last
```

The default for `first` and `step` is 1. The sequence ends before a number that would pass `last`. To count down, give a negative step: unlike in macOS, `seq 5 1` prints nothing.

Fractions and options are not supported. Use `printf` to format the numbers.

## Examples

```
seq 5
seq 10 20
seq 10 -2 0
```

Repeat a command ten times:

```
for i in $(seq 10); do echo "iteration $i"; done
```

Print numbers with leading zeros:

```
printf '%03d\n' $(seq 8 11)
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | An argument is not an integer, the step is 0, the number of arguments is wrong, or the output could not be written |

## See Also

- [for](help:for), which runs commands for each word
- [printf](help:printf), which prints formatted output
