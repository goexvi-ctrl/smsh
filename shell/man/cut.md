# cut - select fields or characters from lines

`cut` prints selected fields or characters of each line of the named files, or of standard input if no files are named.

```
cut -f list [-d character] [file ...]
cut -c list [file ...]
```

A file named `-` is standard input. Exactly one of `-f` and `-c` is required.

## Options

| Option | What it does |
|---|---|
| `-f list` | Prints these fields, separated by the delimiter. A line without a delimiter is printed unchanged |
| `-d character` | Sets the field delimiter, which is a tab by default. Only the first byte is used, so a character such as `é` does not work |
| `-c list` | Prints the characters at these positions |

A list consists of numbers and ranges separated by commas, such as `1,3-5`. `3-` is the third to the last, and `-3` the first to the third. Fields and characters are always printed in input order, so `-f 3,1` is the same as `-f 1,3`.

Adjacent delimiters enclose an empty field. To split at runs of spaces, filter the input with `tr -s ' '` first.

The options `-b` and `-s` are not supported.

## Examples

```
cut -d : -f 1,3 accounts
cut -c 1-20 notes.txt
```

Print the second column of a CSV file, without duplicates:

```
cut -d , -f 2 people.csv | sort -u
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | `-f` and `-c` were both given or both missing, the list is invalid, or a file could not be read |
| 2 | An option was invalid |

## See Also

- [paste](help:paste), which joins lines of files as columns
- [sed](help:sed), which edits lines with patterns
