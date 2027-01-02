# touch - create files / update timestamps

`touch` sets the modification time of each file to the current time, and creates files that do not exist.

```
touch [-c] file ...
```

The contents of existing files are not changed. For a symbolic link, the time of its target is set.

## Options

| Option | What it does |
|---|---|
| `-c` | Does not create files |

There is no option to set another time.

## Examples

```
touch todo.txt
```

Record a time, and later find the files that changed since:

```
touch stamp
echo hello >new.txt
find . -newer stamp
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be created or changed. The others are still processed |
| 2 | An option was invalid |
