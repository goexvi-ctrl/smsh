# true - return success

`true` ignores its arguments and returns true, which is a status of 0.

```
true [argument ...]
```

## Examples

Ignore the failure of a command in a script that uses `set -e`:

```
rm old.txt || true
```

## Exit Status

The exit status is always 0.

## See Also

- [false](help:false), which returns false
- [`:`](help:colon), which does the same
