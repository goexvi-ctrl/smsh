# unexpand - change spaces to tabs

`unexpand` reads the named files, or standard input if no files are named, and writes their contents to standard output, with the leading spaces of each line converted to tabs.

```
unexpand [-a] [-t list] [file ...]
```

A file named `-` is standard input.

## Options

| Option | What it does |
|---|---|
| `-a` | Converts spaces in the whole line, not only leading ones. A single space is not converted |
| `-t width` | Sets a tab stop every `width` columns, and implies `-a`. The default is 8 |
| `-t list` | Sets tab stops at these columns, such as `-t 5,10,20`, and implies `-a` |

Because `-t` implies `-a`, it also converts spaces within strings in source code. The short form `-4` of `expand` is not supported.

## Examples

```
unexpand notes.txt >tabs.txt
unexpand -t 4 list.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still converted |
| 2 | An option or a tab stop was invalid |

## See Also

- [expand](help:expand), which converts tabs to spaces
