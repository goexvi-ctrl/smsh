# cut - select fields or characters from lines

`cut` prints parts of each line: characters, or the fields between separators.

```
cut -f list [-d character] [file ...]
cut -c list [file ...]
```

Without a file, or for a file named `-`, `cut` reads standard input. There has to be one of `-f` and `-c`, and not both.

## Options

| Option | What it does |
|---|---|
| `-f list` | Prints these fields, with the separator between them |
| `-d character` | Separates the fields at this character, instead of at a tab. Only the first byte of it counts, so it cannot be a letter such as `é` |
| `-c list` | Prints these characters of the line |

A list has numbers and ranges, with commas between them, such as `1,3-5`. The range `3-` is all from the third on, and `-3` the first three. The parts are always printed in the order of the line, so `-f 3,1` is the same as `-f 1,3`.

A line without the separator is printed whole. Two separators in a row have an empty field between them. For columns with several spaces, use `tr -s ' '` before.

There is no `-b` for bytes, and no `-s` to leave out the lines without a separator.

## Examples

```
cut -d : -f 1,3 accounts
cut -c 1-20 notes.txt
```

Print the names from a table with commas:

```
cut -d , -f 2 people.csv | sort -u
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | There was not exactly one of `-f` and `-c`, or the list was wrong, or a file could not be read |
| 2 | The options were wrong |

## See Also

- [paste](help:paste), which joins columns
- [sed](help:sed), for fields that a pattern describes
