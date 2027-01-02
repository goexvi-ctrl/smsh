# cp - copy files

`cp` copies a file to another file, or copies one or more files into a directory.

```
cp [-fRr] file target
cp [-fRr] file ... directory
```

If the target is a directory, the copies are created in it with the same names. Otherwise, the target is the name of the copy.

> An existing file is overwritten without confirmation.

## Options

| Option | What it does |
|---|---|
| `-r`, `-R` | Copies directories and their contents, except pipes, sockets, and devices |
| `-f` | Ignored; accepted for compatibility |

There is no `-p`. The modification time of a copy is the time at which it was made. A new file gets the permissions of the original, restricted by the `umask`. An existing file keeps its permissions.

## Examples

```
cp notes.txt notes.bak
cp *.txt ~/texts
cp -r project backup
```

If `backup` does not exist, the last command creates it as a copy of `project`. If it does, the copy is `backup/project`, even if the argument is `project/`. To copy only the contents of `project`, use `cp -r project/. backup`.

## Symbolic Links

Without `-r`, `cp` copies the target of a symbolic link. With `-r`, it copies the links themselves. `cp -r link/ copy`, with a slash after the name, copies the directory that the link points to.

If the target is a symbolic link to a file, `cp` overwrites the file and keeps the link.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be copied, such as a directory without `-r`. The others are still copied |
| 2 | An option was invalid |
| 130 | Interrupted by `^C`. The file that was being copied is incomplete |

## See Also

- [mv](help:mv), which moves files
- [ln](help:ln), which creates links
