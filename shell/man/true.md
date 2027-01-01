# true - return success

`true` does nothing, and succeeds.

```
true [argument ...]
```

It ignores its arguments.

## Examples

Go on although a command fails, in a script with `set -e`:

```
rm old.txt || true
```

## Exit Status

It is always 0.

## See Also

- [false](help:false), which fails
- [`:`](help:colon), which is shorter and does the same
