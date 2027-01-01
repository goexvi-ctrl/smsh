# tail - output the last lines of input

`tail` prints the last lines of each file, or of standard input.

```
tail [-n lines] [file ...]
```

Without a file, or for a file named `-`, `tail` reads standard input. If there are several files, a line with the name, such as `==> notes.txt <==`, comes before the lines of each.

## Options

| Option | What it does |
|---|---|
| `-n lines` | Prints that many lines, instead of 10 |
| `-n +number` | Prints everything from the line with this number on. The first line is 1 |

There is no `-f`, which in other systems waits for a file to grow, and no `-c` for bytes. The old form `-5` does not work: write `-n 5`.

## Examples

```
tail -n 20 log.txt
```

Leave out the header of a table:

```
tail -n +2 people.csv | sort
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The lines were printed |
| 1 | A file could not be read, and the others were printed |
| 2 | The options were wrong |

## See Also

- [head](help:head), which prints the first lines
