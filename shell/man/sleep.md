# sleep - pause for a number of seconds

`sleep` waits for some time, and does nothing.

```
sleep seconds
```

The number can have a fraction, such as `0.5`. Units, such as the `5m` of other systems, do not work. What follows the number is ignored.

`^C` ends the waiting.

## Examples

```
sleep 2
sleep 0.5
sleep $((5 * 60)); echo "tea is ready"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The time is over |
| 1 | There was no number, or it is not valid |
| 130 | `^C` ended the waiting |

## See Also

- [wait](help:wait), which waits for commands in the background
