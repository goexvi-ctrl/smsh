# false - return failure

`false` does nothing, and fails.

```
false [argument ...]
```

It ignores its arguments.

## Examples

Keep in a variable whether something was found. The value is the name of a command, which `if` runs:

```
found=false
for f in *.txt; do
    grep -q milk "$f" && found=true
done
if $found; then echo "there is milk"; fi
```

## Exit Status

It is always 1.

## See Also

- [true](help:true), which succeeds
