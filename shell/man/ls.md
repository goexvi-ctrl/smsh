# ls - list directory contents

`ls` prints the names of the files in a directory, one on each line, sorted by their bytes.

```
ls [-1adFhlRrSt] [path ...]
```

Without a path, `ls` lists the current directory. For a path that is a file, it prints that. Of several paths, it prints the files first, and then lists each directory under a line with its name and a colon.

## Options

| Option | What it does |
|---|---|
| `-a` | Lists hidden files too, whose names start with a full stop, but not `.` and `..` |
| `-l` | Prints the permissions, the size in bytes, the time of the last change, the name, and where a symbolic link leads. If the time is more than six months ago or in the future, the year is there instead of the time of day |
| `-h` | Prints the sizes of `-l` with a unit, such as `1.5K` |
| `-F` | Prints a sign after the name: `/` for a directory, `*` for a file that can be executed, `@` for a symbolic link, `\|` for a pipe, `=` for a socket |
| `-d` | Prints directories themselves, and not what is in them |
| `-R` | Lists the directories in directories too, each under a line with its name and a colon |
| `-t` | Sorts by time, the newest first |
| `-S` | Sorts by size, the largest first. Of `-S` and `-t`, the last one counts |
| `-r` | Reverses the order |
| `-1` | Changes nothing, as there is one name on a line in any case |

Unlike the `ls` of other systems, `-l` prints no owner and no number of links.

## Examples

```
ls
ls -lt ~/work
ls -d */
ls -a | wc -l
```

Show the ten largest files:

```
ls -lhS | head
```

## Symbolic Links

`ls link` lists the directory that a link leads to. With `-l`, `-d` or `-F`, it prints the link itself. With a slash after the name, `ls -l link/` and `ls -F link/` list the directory.

## Files in iCloud

On a terminal, `ls` marks a file that is in iCloud and has not been downloaded to this device with a cloud, `☁`. To read the file downloads it.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was listed |
| 1 | A file does not exist, or a directory could not be read; the others were listed |
| 2 | The options were wrong |
| 130 | `^C` ended it |

## See Also

- [find](help:find), which looks for files in all directories below one
- [du](help:du), which adds up the size of directories
