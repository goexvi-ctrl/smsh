# wc - count lines, words, and bytes

`wc` prints how many lines, words and bytes a file has, and then its name.

```
wc [-clmw] [file ...]
```

Without a file, or for a file named `-`, `wc` reads standard input. For several files, a last line has the total.

## Options

| Option | What it does |
|---|---|
| `-l` | Counts lines, which are the new line characters: a last line without one does not count |
| `-w` | Counts words, which are separated by blanks and new lines |
| `-m` | Counts characters |
| `-c` | Counts bytes. In UTF-8, a letter such as `é` is one character and two bytes |

Without an option, `wc` counts lines, words and bytes. Whatever the order of the options, the numbers come in the order lines, words, characters, bytes.

## Examples

```
wc notes.txt
ls | wc -l
```

Print only the number, without the name and the spaces before it:

```
echo $(wc -l <notes.txt)
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was counted |
| 1 | A file could not be read, and the others were counted |
| 2 | The options were wrong |
