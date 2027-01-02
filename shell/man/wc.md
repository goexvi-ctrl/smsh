# wc - count lines, words, and bytes

`wc` prints the number of lines, words, and bytes in each named file, or in standard input if no files are named.

```
wc [-clmw] [file ...]
```

A file named `-` is standard input. The counts are followed by the name of the file. With several files, the last line contains the totals.

## Options

| Option | What it does |
|---|---|
| `-l` | Counts newlines. A last line without a newline is not counted |
| `-w` | Counts words, which are separated by whitespace |
| `-m` | Counts characters |
| `-c` | Counts bytes. In UTF-8, a character such as `é` has several bytes |

The counts are always printed in the order lines, words, characters, bytes.

## Examples

```
wc notes.txt
ls | wc -l
```

Print only the number, without the file name and leading spaces:

```
echo $(wc -l <notes.txt)
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read. The others are still counted |
| 2 | An option was invalid |
