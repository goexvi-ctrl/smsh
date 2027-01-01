# paste - join the lines of files side by side

`paste` prints the first lines of all files as one line, with a tab between them, then the second lines, and so on.

```
paste [-s] [-d list] [file ...]
```

Without a file, or for a file named `-`, `paste` reads standard input. If a file has fewer lines than the others, its place is empty for the rest.

With `-` several times, each of them takes the next line in turn, which puts the input into columns.

## Options

| Option | What it does |
|---|---|
| `-d list` | Uses these characters, one after another and then from the start, instead of a tab. `\n` is a new line, `\t` a tab, `\\` a backslash and `\0` nothing |
| `-s` | Joins the lines of each file into one, a file after the other |

## Examples

```
paste names.txt ages.txt
paste -d , names.txt ages.txt >people.csv
```

Write a list in three columns:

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
| 0 | All went well |
| 1 | A file could not be read. Without `-s`, nothing is printed if one cannot even be opened |
| 2 | The options or the list were wrong |

## See Also

- [cut](help:cut), which takes columns out of lines
