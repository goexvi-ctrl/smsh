# head - output the first lines of input

`head` prints the first lines of each file, or of standard input.

```
head [-n lines] [file ...]
```

Without a file, or for a file named `-`, `head` reads standard input. If there are several files, a line with the name, such as `==> notes.txt <==`, comes before the lines of each.

## Options

| Option | What it does |
|---|---|
| `-n lines` | Prints that many lines, instead of 10 |

There is no `-c` for bytes, and the old form `-5` does not work: write `-n 5`.

## Examples

```
head notes.txt
head -n 1 *.csv
```

Show the three largest files:

```
ls -S | head -n 3
```

Print the lines 11 to 15:

```
head -n 15 notes.txt | tail -n 5
```

When `head` has its lines, it stops reading, and the command before it in the pipe ends as soon as it writes more.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The lines were printed |
| 1 | A file could not be read, and the others were printed |
| 2 | The options were wrong, or the number was negative |

## See Also

- [tail](help:tail), which prints the last lines
- [sed](help:sed), which can print any lines
