# sort - sort lines

`sort` sorts the lines of all named files together, or of standard input if no files are named, and writes the result to standard output.

```
sort [-bfnru] [-t character] [-k key ...] [file ...]
```

A file named `-` is standard input. Lines are compared byte by byte, so uppercase letters sort before lowercase letters, and non-ASCII letters such as `é` after both.

## Options

| Option | What it does |
|---|---|
| `-r` | Reverses the order |
| `-n` | Compares by the number at the start of the line or key. Text without a number counts as 0 |
| `-f` | Ignores the case of ASCII letters |
| `-b` | Ignores leading blanks in the line or key |
| `-u` | Prints only one of several lines that compare equal |
| `-k key` | Sorts by this key. Each additional key is compared if all previous keys are equal |
| `-t character` | Sets the field delimiter. By default, a field starts with the blanks that precede it. Write a tab as `$'\t'` |

A number can have a minus sign and a fraction, but not a plus sign, an exponent, or thousands separators.

Options must precede the files. Other options, such as `-c`, `-h`, `-o` and `-V`, are not supported.

## Keys

A key is a range of fields, `start[,end]`, optionally with character positions and options:

| Key | Part of the line |
|---|---|
| `-k 2` | From field 2 to the end of the line |
| `-k 2,2` | Field 2 only |
| `-k 2.3,2.5` | Characters 3 to 5 of field 2 |
| `-k 2,2nr` | Field 2, compared with `-n` and `-r`. The letters `b` and `f` are also valid. They replace the global options for this key |

Without `-t`, a field includes the blanks before it. Use `-k 2b,2` to ignore them.

Lines with equal keys are ordered by comparing the entire lines.

## Examples

```
sort names.txt
sort -u a.txt b.txt
du -k * | sort -n
```

Sort a CSV file by the third column numerically, and then by the first:

```
sort -t , -k 3,3n -k 1,1 people.csv
```

List the words of a text by frequency:

```
tr -cs '[:alnum:]' '\n' <notes.txt | sort | uniq -c | sort -rn
```

Sort a file in place:

```
sort list.txt >tmp && mv tmp list.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The lines of the other files are still printed |
| 2 | An option, a key, or the delimiter was invalid |

## See Also

- [uniq](help:uniq), which filters duplicate lines
- [comm](help:comm), which compares sorted files
