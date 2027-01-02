# ln - create links

`ln` creates a hard link to a file, or, with `-s`, a symbolic link to a file or directory.

```
ln [-f] file name
ln -s [-f] target name
```

If `name` is a directory, or a symbolic link to one, the link is created in it, with the name of the file.

## Options

| Option | What it does |
|---|---|
| `-s` | Creates a symbolic link |
| `-f` | Replaces an existing file, but not a directory |

## Link Types

| Link | Description |
|---|---|
| Hard | Another name for the same file, equivalent to the first. The file exists until all its names are removed. Hard links cannot refer to directories or to files on another volume |
| Symbolic | A file that contains the path of its target. The target can be a directory, be on another volume, or not exist. If the target is moved or removed, the link is broken |

The target of a symbolic link is stored as given. A relative target is resolved from the directory of the link, not from the current directory: `ln -s a.txt sub/b` points to `sub/a.txt`.

## Examples

```
ln -s ~/Documents/work work
ln letter.txt same-letter.txt
```

Change a symbolic link to a directory. `ln -sf` would create the new link inside the directory instead:

```
rm current
ln -s version2 current
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The link could not be created, for example because the name exists, or there were not exactly two arguments |
| 2 | An option was invalid |

## See Also

- [readlink](help:readlink), which prints the target of a symbolic link
- [cp](help:cp), which creates an independent copy
