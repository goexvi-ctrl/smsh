# realpath - print the absolute path without symbolic links

`realpath` prints the absolute path of each file, with all symbolic links resolved.

```
realpath [file ...]
```

Without a file, `realpath` prints the path of the current directory. Each file must exist. There are no options.

## Examples

```
realpath notes.txt
realpath ../work
```

To test whether two paths refer to the same file, use `[ a -ef b ]`, described in [test](help:test).

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file does not exist or is not accessible. The others are still printed |
| 2 | An option was given; there are none |

## See Also

- [readlink](help:readlink), which prints the target of a symbolic link
- [pwd](help:pwd), which prints the current directory
