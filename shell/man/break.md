# break - exit a for/while/until loop

`break` terminates a `for`, `while` or `until` loop. Execution continues after the `done`.

```
break [n]
```

With a number, `break` terminates the `n` innermost enclosing loops: `break 2` terminates the current loop and the one around it. If there are fewer than `n` loops, all of them are terminated.

Outside a loop, `break` has no effect. In a function, it also terminates a loop from which the function was called. In a subshell, it cannot terminate a loop outside the subshell.

## Examples

Stop at the first file that contains a word:

```
for f in *.txt; do
    if grep -q milk "$f"; then
        echo "$f"
        break
    fi
done
```

Terminate two nested loops:

```
for dir in */; do
    for f in "$dir"*; do
        [ -s "$f" ] || { echo "$f is empty"; break 2; }
    done
done
```

## Exit Status

The exit status is always 0. An invalid number is treated as 1.

## See Also

- [continue](help:continue), which starts the next iteration
- [for](help:for) and [while](help:while), which describe the loops
