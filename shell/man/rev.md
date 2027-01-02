# rev - reverse the characters of each line

`rev` reads the named files, or standard input if no files are named, and writes each line to standard output with its characters in reverse order.

```
rev [file ...]
```

A file named `-` is standard input. There are no options.

## Examples

```
echo stressed | rev
```

prints `desserts`.

Print the last field of each line:

```
rev paths.txt | cut -d / -f 1 | rev
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still written |
| 2 | An option was given; there are none |
