# expand - change tabs to spaces

`expand` prints files with spaces in the place of tabs, and the text looks the same.

```
expand [-i] [-t list] [file ...]
```

Without a file, or for a file named `-`, `expand` reads standard input.

## Options

| Option | What it does |
|---|---|
| `-t width` | Takes tab stops to be this far apart, instead of 8 columns |
| `-t list` | Takes the tab stops to be at these columns, such as `-t 5,10,20`. After the last of them, a tab becomes one space |
| `-i` | Changes only the tabs at the start of a line, before any other character than a blank |

`-4` is a short form of `-t 4`. A tab stop is a number from 1 to 10000.

## Examples

```
expand -4 main.go >main.txt
expand -i -t 4 main.go
```

> Do not write to the file that you read. Use another name, and then `mv`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were printed; or the output could not be written |
| 2 | The options or a tab stop were wrong |

## See Also

- [unexpand](help:unexpand), which does the reverse
