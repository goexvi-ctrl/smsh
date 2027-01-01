# break - exit a for/while/until loop

`break` leaves the loop that it is in. The script goes on after the `done`.

```
break [n]
```

With a number, `break` leaves that many loops, one inside the other: `break 2` leaves the loop it is in and the one around that. A number larger than that of the loops leaves them all.

Outside a loop, `break` does nothing. In a function it then leaves the loop that the function was called in, if there is one. In a subshell, such as `( break )` or a part of a pipe that is not the last, it does not leave a loop outside of it.

## Examples

Stop at the first file that has the word:

```
for f in *.txt; do
    if grep -q milk "$f"; then
        echo "$f"
        break
    fi
done
```

Leave two loops at once:

```
for dir in */; do
    for f in "$dir"*; do
        [ -s "$f" ] || { echo "$f is empty"; break 2; }
    done
done
```

## Exit Status

It is 0. What is not a number, or is less than 1, counts as 1.

## See Also

- [continue](help:continue), which goes on to the next round
