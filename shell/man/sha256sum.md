# sha256sum - print SHA-256 checksums

`sha256sum` prints a number of 64 hexadecimal digits for each file, and the name of the file. Two files with the same number have the same content.

```
sha256sum [file ...]
```

Without a file, or for a file named `-`, `sha256sum` reads standard input.

There are no options. To check files against a list, compare two lists as in the second example, as there is no `-c`.

## Examples

Check a file that you have downloaded against the number that its site gives:

```
sha256sum app.zip
```

Find out which files have changed since the list was made:

```
sha256sum *.txt >sums
sha256sum *.txt | diff sums -
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were; or the output could not be written |
| 2 | There was an option |
