# du - show the disk use of directories

`du` prints how much room each directory takes, with all that is in it.

```
du [-hks] [path ...]
```

Without a path, `du` starts at the current directory. Each line has a size in KB and the name of a directory, the inner ones first, so that the last line is the whole. Of a path that is a file, it prints the size of that.

`du` does not follow symbolic links, not even one that you name. With a slash after the name, as in `du -sh link/`, it counts the directory that the link leads to.

## Options

| Option | What it does |
|---|---|
| `-s` | Prints only one line for each path |
| `-h` | Prints sizes with a unit, such as `1.5M` |
| `-k` | Changes nothing, as sizes are in KB in any case |

A KB is 1024 bytes. Sizes are the room on the disk, which is mostly a little more than the length of the files. A file with several names counts once, and gets no second line if you give two of them.

## Examples

```
du -sh ~/Documents
```

Find out what takes the most room here:

```
du -sk * | sort -rn | head
```

The `*` leaves out hidden files and directories. `du | sort -rn | head` shows the largest directories at all levels, the hidden ones too.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | Something could not be read, and the rest was counted |
| 2 | The options were wrong |
| 130 | `^C` ended it |

## See Also

- [ls](help:ls), of which `ls -l` prints the length of each file
