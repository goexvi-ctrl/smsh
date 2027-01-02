# ls - list directory contents

`ls` lists the files in each named directory, or in the current directory if none is named, one on each line and sorted by name.

```
ls [-1adFhlRrSt] [path ...]
```

A path that is a file is listed itself. With several paths, files are listed first, and then the contents of each directory, preceded by its name.

## Options

| Option | What it does |
|---|---|
| `-a` | Includes hidden files, whose names start with a period, except `.` and `..` |
| `-l` | Uses the long format: permissions, size in bytes, modification time, name, and the target of a symbolic link. The year replaces the time of day if the time is more than six months ago or in the future |
| `-h` | With `-l`, prints sizes with a unit, such as `1.5K` |
| `-F` | Appends a character that shows the file type: `/` directory, `*` executable file, `@` symbolic link, `\|` pipe, `=` socket |
| `-d` | Lists directories themselves, instead of their contents |
| `-R` | Lists subdirectories recursively |
| `-t` | Sorts by modification time, newest first |
| `-S` | Sorts by size, largest first. The last of `-S` and `-t` takes effect |
| `-r` | Reverses the sort order |
| `-1` | Prints one name on each line, which is the default |

Names are compared byte by byte, so uppercase letters sort before lowercase letters. Unlike in other systems, `-l` does not show the owner, the group, or the number of links.

## Examples

```
ls
ls -lt ~/work
ls -d */
ls -a | wc -l
```

List the ten largest files:

```
ls -lhS | head
```

## Symbolic Links

`ls link` lists the directory that a symbolic link points to. With `-l`, `-d`, or `-F`, `ls` lists the link itself. Add a slash to list the directory, as in `ls -l link/`.

## Files in iCloud

In a terminal, `ls` marks files that are stored in iCloud and not downloaded to the device with a cloud, `☁`. Reading such a file downloads it.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file does not exist, or a directory could not be read. The others are still listed |
| 2 | An option was invalid |
| 130 | Interrupted by `^C` |

## See Also

- [find](help:find), which searches directories recursively
- [du](help:du), which shows disk usage
