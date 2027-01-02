# continue - continue the next loop iteration

`continue` starts the next iteration of a `for`, `while` or `until` loop, and skips the remaining commands of the current one.

```
continue [n]
```

With a number, `continue` starts the next iteration of the `n`-th enclosing loop: `continue 2` terminates the current loop and continues the one around it. If there are fewer than `n` loops, the outermost loop is continued.

Outside a loop, `continue` has no effect. In a function, it also continues a loop from which the function was called. In a subshell, it cannot continue a loop outside the subshell.

## Examples

Skip empty files:

```
for f in *; do
    [ -s "$f" ] || continue
    echo "$f is not empty"
done
```

## Exit Status

The exit status is always 0. An invalid number is treated as 1.

## See Also

- [break](help:break), which terminates a loop
- [for](help:for) and [while](help:while), which describe the loops
