# rm - remove files

`rm` removes files, and with `-r` directories with everything in them.

```
rm [-fRr] file ...
```

> What is removed is gone: there is no trash, and `rm` does not ask. It has no option `-i` to do so.

## Options

| Option | What it does |
|---|---|
| `-r`, `-R` | Removes directories too, and all that is in them |
| `-f` | Prints no message and does not fail if a file does not exist |

All other failures are errors with `-f` too, for instance if you may not remove a file, or if it is a directory and there is no `-r`.

Of a symbolic link, `rm` removes the link, and not the file that it leads to. It refuses to remove the directories `.` and `..` themselves.

## Examples

```
rm old.txt
rm -r build
rm -f *.tmp
```

Look first at what a pattern means:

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
| 0 | Everything was removed; with `-f`, also if a file did not exist |
| 1 | Something could not be removed, and the rest was; or no file was given, without `-f` |
| 2 | The options were wrong |
| 130 | `^C` ended it |

## See Also

- [rmdir](help:rmdir), which removes only directories that are empty
