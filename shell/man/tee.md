# tee - copy input to files and standard output

`tee` copies what it reads from standard input to all the files, and prints it too.

```
tee [-a] [file ...]
```

Files that exist are overwritten.

## Options

| Option | What it does |
|---|---|
| `-a` | Adds to the end of the files instead |

## Examples

Keep what a command prints, and see it:

```
ls -l | tee files.txt
```

Keep it in the middle of a pipe:

```
sort names.txt | tee sorted.txt | wc -l
```

If the command after `tee` stops before the end, as `head` does, `tee` stops too, and the files lack the rest.

Keep the error messages too:

```
sh build.sh 2>&1 | tee -a build.log
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be written; the other files and the output still get everything |
| 2 | The options were wrong |
