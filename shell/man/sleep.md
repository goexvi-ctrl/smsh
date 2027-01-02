# sleep - pause for a number of seconds

`sleep` waits for the given number of seconds, and then exits.

```
sleep seconds
```

The number can have a fraction, such as `0.5`. Suffixes for units, such as `5m`, are not supported.

## Examples

```
sleep 2
sleep 0.5
sleep $((5 * 60)); echo "tea is ready"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The number is missing or invalid |
| 130 | Interrupted by `^C` |

## See Also

- [wait](help:wait), which waits for background commands
