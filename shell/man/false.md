# false - return failure

`false` ignores its arguments and returns false, which is a status of 1.

```
false [argument ...]
```

## Examples

Use a variable as a flag. Its value is the name of a command, which `if` runs:

```
found=false
for f in *.txt; do
    grep -q milk "$f" && found=true
done
if $found; then echo "there is milk"; fi
```

## Exit Status

The exit status is always 1.

## See Also

- [true](help:true), which returns true
