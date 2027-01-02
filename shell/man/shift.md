# shift - shift positional parameters

`shift` removes the first positional parameter and renumbers the others: `$2` becomes `$1`, `$3` becomes `$2`, and so on.

```
shift [n]
```

With a number, `shift` removes the first `n` parameters. `$#` decreases by the same number.

## Examples

Process the arguments one at a time:

```
while [ $# -gt 0 ]; do
    echo "next: $1"
    shift
done
```

Remove the options that `getopts` has parsed:

```
shift $((OPTIND - 1))
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | `n` is invalid or greater than `$#`. No parameters are removed |

## See Also

- [getopts](help:getopts), which parses options
- [set](help:set), which replaces the positional parameters
