# head - output the first lines of input

`head` prints the first 10 lines of each named file, or of standard input if no files are named.

```
head [-n lines] [file ...]
```

A file named `-` is standard input. With several files, each is preceded by a header with its name, such as `==> notes.txt <==`.

## Options

| Option | What it does |
|---|---|
| `-n lines` | Prints this many lines, instead of 10 |

The option `-c` and the obsolete form `-5` are not supported. Use `-n 5`.

## Examples

```
head notes.txt
head -n 1 *.csv
```

List the three largest files:

```
ls -S | head -n 3
```

Print lines 11 to 15:

```
head -n 15 notes.txt | tail -n 5
```

In a pipeline, `head` exits once it has printed its lines. The command before it is terminated when it next writes.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read. The others are still printed |
| 2 | An option or the number of lines was invalid |

## See Also

- [tail](help:tail), which prints the last lines
- [sed](help:sed), which can print any range of lines
