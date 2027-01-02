# rm - remove files

`rm` removes files and, with `-r`, directories and their contents.

```
rm [-fRr] file ...
```

> Files are removed permanently and without confirmation. There is no `-i`.

## Options

| Option | What it does |
|---|---|
| `-r`, `-R` | Removes directories and their contents |
| `-f` | Ignores files that do not exist. Other errors are still reported |

`rm` removes a symbolic link, not its target. It refuses to remove `.` and `..`.

## Examples

```
rm old.txt
rm -r build
rm -f *.tmp
```

Check which files a pattern matches before removing them:

```
echo *.txt
```

Remove a file whose name starts with a `-`:

```
rm -- -x
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be removed, or no file was named without `-f`. The others are still removed |
| 2 | An option was invalid |
| 130 | Interrupted by `^C` |

## See Also

- [rmdir](help:rmdir), which removes only empty directories
