# mv - move (rename) files

`mv` gives a file or a directory another name, or moves it to another directory.

```
mv [-f] file target
mv [-f] file ... directory
```

If the target is a directory, the files go into it. Otherwise the target is the new name.

> A file that has the new name already is replaced, without a question.

## Options

| Option | What it does |
|---|---|
| `-f` | Changes nothing. It is there for scripts that use it |

## Examples

```
mv draft.txt letter.txt
mv *.jpg ~/pictures
```

Rename many files:

```
for f in *.jpeg; do mv "$f" "${f%.jpeg}.jpg"; done
```

Move a file only if there is none with the new name:

```
[ -e new.txt ] || mv old.txt new.txt
```

A directory cannot replace one that has something in it. To another disk or volume, `mv` copies the files, with their times and permissions, and then removes the originals. Other attributes, such as the tags of the Finder, are lost. Pipes, sockets and devices cannot be moved there, and neither can a directory with one in it.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was moved |
| 1 | Something could not be moved, and the rest was |
| 2 | The options were wrong |
| 130 | `^C` ended it |

## See Also

- [cp](help:cp), which leaves the original
