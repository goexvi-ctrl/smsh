# tail - output the last lines of input

`tail` prints the last 10 lines of each named file, or of standard input if no files are named.

```
tail [-n lines] [file ...]
```

A file named `-` is standard input. With several files, each is preceded by a header with its name, such as `==> notes.txt <==`.

## Options

| Option | What it does |
|---|---|
| `-n lines` | Prints this many lines, instead of 10 |
| `-n +number` | Prints from this line to the end. The first line is 1 |

The options `-c` and `-f`, and the obsolete form `-5`, are not supported. Use `-n 5`.

## Examples

```
tail -n 20 log.txt
```

Skip the header line of a CSV file:

```
tail -n +2 people.csv | sort
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read. The others are still printed |
| 2 | An option was invalid |

## See Also

- [head](help:head), which prints the first lines
