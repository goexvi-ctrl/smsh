# touch - create files / update timestamps

`touch` creates an empty file, or sets the time of a file that exists to now.

```
touch [-c] file ...
```

What is in a file stays as it is. Of a symbolic link, the file that it leads to gets the time.

## Options

| Option | What it does |
|---|---|
| `-c` | Creates no files |

No other time than now can be given.

## Examples

```
touch todo.txt
```

Remember a time, to find out later what has changed since:

```
touch stamp
echo hello >new.txt
find . -newer stamp
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be created or changed, and the others were |
| 2 | The options were wrong |
