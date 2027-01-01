# shift - shift positional parameters

`shift` drops the first arguments of the script or function: `$2` becomes `$1`, `$3` becomes `$2`, and so on.

```
shift [n]
```

Without a number it drops one. `$#`, the number of arguments, gets smaller by as many.

## Examples

Go through the arguments one at a time:

```
while [ $# -gt 0 ]; do
    echo "next: $1"
    shift
done
```

Drop the options that `getopts` has read:

```
shift $((OPTIND - 1))
```

## Exit Status

It is 0. If there are fewer arguments than `n`, or `n` is not a number from 0 on, `shift` prints an error, drops nothing, and the status is 1.

## See Also

- [getopts](help:getopts), which reads options
- [set](help:set), which replaces the arguments
