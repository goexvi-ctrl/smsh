# paste - join the lines of files side by side

`paste` joins the corresponding lines of the named files, separated by tabs, and writes the result to standard output. It reads standard input if no files are named.

```
paste [-s] [-d list] [file ...]
```

A file named `-` is standard input. If `-` is given several times, each takes the next line in turn, which arranges the input in columns. If a file has fewer lines than the others, its remaining fields are empty.

## Options

| Option | What it does |
|---|---|
| `-d list` | Uses the characters in the list as delimiters, in rotation, instead of a tab. `\n` is a newline, `\t` a tab, `\\` a backslash, and `\0` no delimiter |
| `-s` | Joins all lines of each file into one line |

## Examples

```
paste names.txt ages.txt
paste -d , names.txt ages.txt >people.csv
```

Arrange a list in three columns:

```
seq 6 | paste - - -
```

Join all lines with commas:

```
seq 5 | paste -s -d , -
```

prints `1,2,3,4,5`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read. Without `-s`, nothing is printed if a file cannot be opened |
| 2 | An option or the list was invalid |

## See Also

- [cut](help:cut), which selects columns
