# rmdir - remove empty directories

`rmdir` removes the named directories, which must be empty.

```
rmdir directory ...
```

A directory that contains only hidden files is not empty; list them with `ls -a`. There are no options.

## Examples

```
rmdir old
```

Remove all empty directories below the current one, deepest first:

```
find . -mindepth 1 -type d | sort -r | while IFS= read -r d; do
    rmdir "$d" 2>/dev/null
done
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A directory is not empty or does not exist. The others are still removed |
| 2 | An option was given; there are none |

## See Also

- [rm](help:rm), which removes directories and their contents with `-r`
