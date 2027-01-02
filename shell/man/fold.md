# fold - break long lines

`fold` reads the named files, or standard input if no files are named, and writes the contents to standard output, with lines longer than a maximum width broken into several. It does not join short lines.

```
fold [-bs] [-w width] [file ...]
```

A file named `-` is standard input.

## Options

| Option | What it does |
|---|---|
| `-w width` | Sets the maximum width, from 1 to 1000000. The default is 80 |
| `-s` | Breaks lines after the last blank within the width, if there is one, instead of within a word |
| `-b` | Counts bytes instead of display columns |

The short form `-60` of other systems is not supported.

## Examples

```
fold -s -w 60 letter.txt
```

Print each character on its own line:

```
fold -w 1 word.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still written |
| 2 | An option or the width was invalid |

## See Also

- [fmt](help:fmt), which also joins short lines
