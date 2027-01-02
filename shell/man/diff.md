# diff - compare files or directories line by line

`diff` compares two files and prints the lines that differ. It exits with status 0 if the files are the same, and 1 if they differ.

```
diff [-iqruw] [-U lines] old new
```

One of the files can be `-`, which is standard input. If one argument is a directory, `diff` uses the file in it that has the same name as the other argument.

If both arguments are directories, `diff` compares the files with the same names, and lists the files that are only in one directory. Common subdirectories are listed, but only compared with `-r`. Without it, differences in them do not affect the exit status.

## Options

| Option | What it does |
|---|---|
| `-u` | Prints a unified diff with three lines of context |
| `-U lines` | Prints a unified diff with this many lines of context |
| `-q` | Reports only whether the files differ |
| `-r` | Compares subdirectories recursively |
| `-i` | Ignores case |
| `-w` | Ignores all blanks within lines |

Options must precede the files.

## Output

By default, each difference starts with a line such as `3c3` or `5,7d4`: the line numbers in the old file, a letter, and the line numbers in the new file. The letter is `a` for added, `c` for changed, or `d` for deleted lines. Lines of the old file are prefixed with `<`, and lines of the new file with `>`.

A unified diff starts with the names of the files. Each group of changes starts with a line such as `@@ -2,3 +2,4 @@`: 3 lines from line 2 of the old file, and 4 lines from line 2 of the new file. Deleted lines are prefixed with `-`, added lines with `+`, and unchanged lines with a space.

For binary files, `diff` reports only that they differ.

## Examples

```
diff old.txt new.txt
diff -u old.txt new.txt >changes.patch
diff -rq work backup
```

Compare the output of a command with a file:

```
ls | diff files.txt -
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | No differences were found |
| 1 | Differences were found |
| 2 | An option was invalid, or a file could not be read or is too large |

## See Also

- [comm](help:comm), which compares sorted files
