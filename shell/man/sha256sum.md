# sha256sum - print SHA-256 checksums

`sha256sum` prints the SHA-256 checksum and the name of each named file, or the checksum of standard input, with the name `-`, if no files are named.

```
sha256sum [file ...]
```

A file named `-` is standard input. The checksum has 64 hexadecimal digits. Files with the same checksum have the same contents.

There are no options. There is no `-c` to verify a list of checksums; see the second example.

## Examples

Print the checksum of a downloaded file, to compare it with the published one:

```
sha256sum app.zip
```

Find the files that changed since a list was made:

```
sha256sum *.txt >sums
sha256sum *.txt | diff sums -
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read, or the output could not be written. The other files are still processed |
| 2 | An option was given; there are none |
