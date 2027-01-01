# diff - compare files or directories line by line

`diff` prints the lines in which two files differ. It prints nothing if they are the same.

```
diff [-iqruw] [-U lines] old new
```

One of the two can be `-`, which is standard input, if the other is a file. If one is a directory, `diff` takes the file in it that has the name of the other.

If both are directories, `diff` compares the files with the same names, and says which are only in one of them. Of a directory that is in both it says only that, and does not look into it, unless you give `-r`. So the status can be 0 although files further down differ.

## Options

| Option | What it does |
|---|---|
| `-u` | Prints the changes with three lines around each, in the form that is used for patches |
| `-U lines` | Does the same, with this many lines around each |
| `-q` | Says only that the files differ |
| `-r` | Compares the directories in directories too |
| `-i` | Takes capitals and small letters for the same |
| `-w` | Ignores all blanks within lines |

Options come before the names. There is no `-b`; `-w` is the nearest.

## Output

Without `-u`, a line such as `3c3` says what is different: line 3 of the old file was changed to line 3 of the new one. `a` stands for lines that were added, `d` for lines that were deleted, and `2,4` for a range. The lines after it start with `<` if they are from the old file, and with `>` if they are from the new one. A line `---` separates the two.

With `-u`, the names of the files come first. Then a line such as `@@ -2,3 +2,4 @@` says which lines follow: 3 from line 2 of the old file, and 4 from line 2 of the new one. A line that was deleted starts with a `-`, one that was added with a `+`, and one that is the same with a space.

A line `\ No newline at end of file` is about the one before it.

Of files that are not text, `diff` says only that they differ.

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
| 0 | No difference was found |
| 1 | There are differences |
| 2 | The options were wrong, or something could not be read or is too large |

## See Also

- [comm](help:comm), for sorted lists
