# comm - compare two sorted files line by line

`comm` compares two sorted files and prints three columns: the lines only in the first file, the lines only in the second file, and the lines in both.

```
comm [-123] file1 file2
```

One of the files can be `-`, which is standard input. The columns are separated by tabs.

## Options

| Option | What it does |
|---|---|
| `-1` | Suppresses the lines only in the first file |
| `-2` | Suppresses the lines only in the second file |
| `-3` | Suppresses the lines in both files |

## Examples

Print the lines that two files have in common:

```
sort old.txt >old.sorted
sort new.txt | comm -12 old.sorted -
```

Print the lines that were added:

```
sort new.txt | comm -13 old.sorted -
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The files were compared, whether or not they differ |
| 1 | A file could not be read, or is not sorted in the order that `sort` uses |
| 2 | An option was invalid, or there were not exactly two files |

## See Also

- [sort](help:sort), which sorts files
- [diff](help:diff), which compares files that are not sorted
