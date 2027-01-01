# readlink - print where a symbolic link leads

`readlink` prints the target of a symbolic link, as it is stored in the link.

```
readlink [-fn] file ...
```

## Options

| Option | What it does |
|---|---|
| `-f` | Follows all links, and prints the absolute name of the file at the end. The file need not be a link, and its last part need not exist |
| `-n` | Leaves out the new line at the end |

## Examples

```
ln -s notes.txt link
readlink link
readlink -f link
```

Tell a link from a file:

```
if readlink notes.txt >/dev/null; then echo "it is a link"; fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All were printed |
| 1 | Without `-f`, a file is not a symbolic link or does not exist, for which there is no message. With `-f`, its directory does not exist, or links lead round in a circle. The others were printed. Also if no file was given |
| 2 | The options were wrong |

## See Also

- [realpath](help:realpath), which prints the name without any links
- [ln](help:ln), which creates links
