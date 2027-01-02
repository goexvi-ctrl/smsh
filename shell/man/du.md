# du - show disk usage

`du` prints the disk usage of each directory and its contents, in kilobytes.

```
du [-hks] [path ...]
```

Without a path, `du` starts at the current directory. Subdirectories are listed before the directory that contains them, so the last line is the total. For a path that is a file, `du` prints the disk usage of the file.

Symbolic links are not followed. To measure the directory that a link points to, add a slash, as in `du -sh link/`.

## Options

| Option | What it does |
|---|---|
| `-s` | Prints only a total for each path |
| `-h` | Prints sizes with a unit, such as `1.5M` |
| `-k` | Prints sizes in kilobytes, which is the default. `-h` overrides `-k` |

A kilobyte is 1024 bytes. Sizes are the disk space allocated, which usually differs from the length of the files. A file with several hard links is counted once.

## Examples

```
du -sh ~/Documents
```

List the largest files and directories in the current directory:

```
du -sk * | sort -rn | head
```

List the largest directories at any depth, including hidden ones:

```
du | sort -rn | head
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file or directory could not be read. The rest is still counted |
| 2 | An option was invalid |
| 130 | Interrupted by `^C` |

## See Also

- [ls](help:ls), which prints the length of files with `-l`
