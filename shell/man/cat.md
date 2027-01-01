# cat - concatenate files

`cat` prints files, one after another.

```
cat [-n] [file ...]
```

Without a file, or for a file named `-`, `cat` reads standard input.

## Options

| Option | What it does |
|---|---|
| `-n` | Prints the number of each line before it. The numbers go on from one file to the next |

## Examples

```
cat notes.txt
cat part1 part2 >whole
cat -n script.sh
```

Put a line before a text that comes from a pipe:

```
date | cat - notes.txt >dated.txt
```

> Do not write to a file that `cat` also reads. In `cat a b >a`, the shell empties `a` before `cat` starts. With `>>a`, `cat` reads what it has just written, and goes on until the disk is full.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was printed |
| 1 | A file could not be read, and the others were printed; or the output could not be written |
| 2 | The options were wrong |

## See Also

- [more](help:more), which shows a screen at a time
- [head](help:head) and [tail](help:tail), for the first and last lines
