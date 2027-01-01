# fold - break long lines

`fold` breaks the lines that are longer than a width.

```
fold [-bs] [-w width] [file ...]
```

Without a file, or for a file named `-`, `fold` reads standard input. It adds line breaks, and never joins lines.

## Options

| Option | What it does |
|---|---|
| `-w width` | Makes the lines at most this long, instead of 80. The number is from 1 to 1000000 |
| `-s` | Breaks a line after a blank, if there is one in it, so that words stay whole |
| `-b` | Counts bytes, instead of the columns that the characters take on the screen |

The short form `-60` for the width does not exist.

## Examples

```
fold -s -w 60 letter.txt
fold -w 1 word.txt
```

The second prints each character on its own line.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were printed; or the output could not be written |
| 2 | The options or the width were wrong |

## See Also

- [fmt](help:fmt), which also joins short lines
