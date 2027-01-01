# rmdir - remove empty directories

`rmdir` removes directories that have nothing in them.

```
rmdir directory ...
```

There are no options. If something is in a directory, `rmdir` fails and leaves it. Hidden files count: `ls -a` shows them.

## Examples

```
rmdir old
```

Remove all empty directories below this one, the inner ones first:

```
find . -mindepth 1 -type d | sort -r | while IFS= read -r d; do
    rmdir "$d" 2>/dev/null
done
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The directories were removed |
| 1 | One was not empty or did not exist, and the others were removed |
| 2 | There was an option |

## See Also

- [rm](help:rm), of which `rm -r` removes a directory with everything in it
