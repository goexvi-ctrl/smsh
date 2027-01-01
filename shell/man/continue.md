# continue - continue the next loop iteration

`continue` skips the rest of this round of a loop, and begins the next.

```
continue [n]
```

With a number, `continue` ends the loops inside the `n`-th one, counted from the inside, and goes on with that: `continue 2` begins the next round of the loop around this one. A number larger than that of the loops means the outermost.

Outside a loop, `continue` does nothing. In a function it then goes on with the loop that the function was called in, if there is one. In a subshell, such as `( continue )` or a part of a pipe that is not the last, it has no effect on a loop outside of it.

## Examples

Leave out the empty files:

```
for f in *; do
    [ -s "$f" ] || continue
    echo "$f has something in it"
done
```

## Exit Status

It is 0. What is not a number, or is less than 1, counts as 1.

## See Also

- [break](help:break), which leaves the loop
