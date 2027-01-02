# tee - copy input to files and standard output

`tee` copies standard input to standard output and to each named file.

```
tee [-a] [file ...]
```

Existing files are overwritten.

## Options

| Option | What it does |
|---|---|
| `-a` | Appends to the files instead of overwriting them |

## Examples

Show the output of a command and save it:

```
ls -l | tee files.txt
```

Save an intermediate result of a pipeline:

```
sort names.txt | tee sorted.txt | wc -l
```

If the next command in the pipeline exits early, as `head` does, `tee` exits too, and the files are incomplete.

Append all output of a script, including errors, to a log file:

```
sh build.sh 2>&1 | tee -a build.log
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be written. The other files and standard output are still written |
| 2 | An option was invalid |
