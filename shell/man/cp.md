# cp - copy files

`cp` copies a file, or several into a directory.

```
cp [-fRr] file target
cp [-fRr] file ... directory
```

If the target is a directory, the copies go into it, with the same names. Otherwise the target is the name of the copy. A file that is there with that name is overwritten without a question.

## Options

| Option | What it does |
|---|---|
| `-r`, `-R` | Copies directories, with everything in them except pipes, sockets and devices |
| `-f` | Changes nothing. It is there for scripts that use it |

There is no `-p`: the copy gets the time at which it was made. It has the permissions of the original if it is a new file, without those that `umask` takes away, and keeps its own if it was there before.

## Examples

```
cp notes.txt notes.bak
cp *.txt ~/texts
cp -r project backup
```

The last one makes a directory `backup` with the same content. If `backup` exists, the copy is `backup/project`, also if you write `project/`. To copy only what is in `project`, write `cp -r project/. backup`.

With `-r`, `cp` also creates the directories above the copy of a directory if they are missing.

## Symbolic Links

Without `-r`, `cp` copies the file that a symbolic link leads to. With `-r`, it copies links as links, both those in a directory and those that you name. With a slash after the name, as in `cp -r link/ copy`, it copies the directory that the link leads to.

If the target is a link to a file, `cp` overwrites that file, and the link stays.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was copied |
| 1 | Something could not be copied, for instance a directory without `-r`, a pipe with `-r`, or a file onto itself; the rest was copied |
| 2 | The options were wrong |
| 130 | `^C` ended it, and the file that was being copied is incomplete |

## See Also

- [mv](help:mv), which moves a file instead
- [ln](help:ln), which gives a file a second name
