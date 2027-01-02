# mv - move (rename) files

`mv` renames a file or directory, or moves one or more of them into another directory.

```
mv [-f] file target
mv [-f] file ... directory
```

If the target is a directory, the files are moved into it. Otherwise, the target is the new name.

> An existing file is replaced without confirmation.

A directory can only replace an empty directory.

## Options

| Option | What it does |
|---|---|
| `-f` | Ignored; accepted for compatibility |

## Examples

```
mv draft.txt letter.txt
mv *.jpg ~/pictures
```

Change the suffix of several files:

```
for f in *.jpeg; do mv "$f" "${f%.jpeg}.jpg"; done
```

Rename a file only if the new name is not in use:

```
[ -e new.txt ] || mv old.txt new.txt
```

## Moving to Another Volume

To move files to another volume, `mv` copies them and then removes the originals. Modification times and permissions are preserved, but not extended attributes such as Finder tags. Pipes, sockets, and devices cannot be moved to another volume, nor can a directory that contains one.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be moved. The others are still moved |
| 2 | An option was invalid |
| 130 | Interrupted by `^C` |

## See Also

- [cp](help:cp), which copies files
