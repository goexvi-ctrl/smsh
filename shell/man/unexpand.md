# unexpand - change spaces to tabs

`unexpand` prints files with tabs in the place of spaces at the start of the lines, and the text looks the same.

```
unexpand [-a] [-t list] [file ...]
```

Without a file, or for a file named `-`, `unexpand` reads standard input.

## Options

| Option | What it does |
|---|---|
| `-a` | Changes spaces in the whole line, and not only at its start. A single space between words stays |
| `-t width` | Takes tab stops to be this far apart, instead of 8 columns |
| `-t list` | Takes the tab stops to be at these columns, such as `-t 5,10,20` |

`-t` does what `-a` does too, so it also puts tabs between words, and into the strings of a program. No option changes only the start of the lines with another width than 8. Unlike with `expand`, there is no short form such as `-4`.

## Examples

```
unexpand notes.txt >tabs.txt
unexpand -t 4 list.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were printed; or the output could not be written |
| 2 | The options or a tab stop were wrong |

## See Also

- [expand](help:expand), which does the reverse
