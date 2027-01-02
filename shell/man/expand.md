# expand - change tabs to spaces

`expand` reads the named files, or standard input if no files are named, and writes their contents to standard output, with each tab replaced by spaces up to the next tab stop.

```
expand [-i] [-t list] [file ...]
```

A file named `-` is standard input.

## Options

| Option | What it does |
|---|---|
| `-t width` | Sets a tab stop every `width` columns. The default is 8 |
| `-t list` | Sets tab stops at these columns, such as `-t 5,10,20`. A tab after the last tab stop is replaced by one space |
| `-i` | Converts only the tabs at the start of each line |

`-4` is a short form of `-t 4`. A tab stop is a number from 1 to 10000.

## Examples

```
expand -4 main.go >main.txt
expand -i -t 4 main.go
```

> Do not redirect the output to the input file, which the shell truncates first. Write to another file, and then rename it with `mv`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still converted |
| 2 | An option or a tab stop was invalid |

## See Also

- [unexpand](help:unexpand), which converts spaces to tabs
