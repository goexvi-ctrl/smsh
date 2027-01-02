# cat - concatenate files

`cat` reads the named files, one after another, or standard input if no files are named, and writes the contents to standard output.

```
cat [-n] [file ...]
```

A file named `-` is standard input.

## Options

| Option | What it does |
|---|---|
| `-n` | Numbers the output lines. The numbering continues from one file to the next |

## Examples

```
cat notes.txt
cat part1 part2 >whole
cat -n script.sh
```

Insert the output of a command before a file:

```
date | cat - notes.txt >dated.txt
```

> Do not redirect the output to one of the input files. In `cat a b >a`, the shell truncates `a` before `cat` reads it. With `>>a`, `cat` reads its own output and continues until the disk is full.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still written |
| 2 | An option was invalid |

## See Also

- [more](help:more), which shows text a screen at a time
- [head](help:head) and [tail](help:tail), which print the first and last lines
