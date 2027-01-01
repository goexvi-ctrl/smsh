# comm - compare two sorted files line by line

`comm` prints the lines of two sorted files in three columns: those only in the first file, those only in the second, and those in both.

```
comm [-123] file1 file2
```

One of the files can be `-`, which is standard input. The columns are separated by tabs.

## Options

| Option | What it does |
|---|---|
| `-1` | Leaves out the lines that are only in the first file |
| `-2` | Leaves out those that are only in the second |
| `-3` | Leaves out those that are in both |

## Examples

Print the lines that two lists share:

```
sort old.txt >old.sorted
sort new.txt | comm -12 old.sorted -
```

Print what was added:

```
sort new.txt | comm -13 old.sorted -
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The files were compared, whether they differ or not |
| 1 | A file could not be read, or was not in the order that `sort` uses |
| 2 | The options were wrong, or there were not two files |

## See Also

- [sort](help:sort), which puts files in order
- [diff](help:diff), for files that are not sorted
