# readlink - print the target of a symbolic link

`readlink` prints the target of each symbolic link, as stored in the link.

```
readlink [-fn] file ...
```

## Options

| Option | What it does |
|---|---|
| `-f` | Resolves all symbolic links in the path, and prints the absolute path of the result. The file does not need to be a link, and its last component does not need to exist |
| `-n` | Omits the trailing newline |

## Examples

```
ln -s notes.txt link
readlink link
readlink -f link
```

Test whether a file is a symbolic link:

```
if [ -L notes.txt ]; then echo "it is a link"; fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file is not a symbolic link or does not exist, or, with `-f`, the path could not be resolved. Without `-f`, no message is printed. The others are still processed |
| 2 | An option was invalid |

## See Also

- [realpath](help:realpath), which prints the absolute path of an existing file
- [ln](help:ln), which creates links
