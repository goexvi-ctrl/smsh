# sort - sort lines

`sort` prints the lines of all files together, in order.

```
sort [-bfnru] [-t character] [-k key ...] [file ...]
```

Without a file, or for a file named `-`, `sort` reads standard input. It compares lines by their bytes, so all capitals come before the small letters, and letters such as `é` after all of them.

## Options

| Option | What it does |
|---|---|
| `-r` | Reverses the order |
| `-n` | Compares the numbers at the start of the lines. A line without one counts as 0 |
| `-f` | Takes capitals and small letters for the same |
| `-b` | Ignores blanks at the start of a key |
| `-u` | Prints only one of several lines that are equal in the order |
| `-k key` | Compares only a part of the line. If it is given several times, each later key decides between lines that are equal so far |
| `-t character` | Separates the fields at this character, instead of at blanks. Write a tab as `$'\t'` |

A number for `-n` can have a `-` before it and a fraction, but no `+`, no exponent, and no commas between the digits.

Options come before the files. Those of other systems, such as `-o`, `-c`, `-h` and `-V`, do not exist.

## Keys

| Key | The part of the line |
|---|---|
| `-k 2` | From the second field to the end of the line |
| `-k 2,2` | The second field only |
| `-k 2.3,2.5` | The third to the fifth character of the second field |
| `-k 2,2nr` | The second field, compared as with `-n` and `-r`. The other letters are `b` and `f`. For a key that has letters, the options outside of it do not count |

Without `-t`, the blanks before a field belong to it. Write `-k 2b,2` to ignore them.

Lines that are equal in all keys are ordered as whole lines.

## Examples

```
sort names.txt
sort -u a.txt b.txt
du -k * | sort -n
```

Sort a table by its third column as numbers, and then by the first:

```
sort -t , -k 3,3n -k 1,1 people.csv
```

List the words of a text, the most frequent first:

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
| 0 | The lines were printed |
| 1 | A file could not be read, and the lines of the others were printed; or the output could not be written |
| 2 | The options, a key or the separator were wrong |

## See Also

- [uniq](help:uniq), which counts equal lines
- [comm](help:comm), which compares sorted files
