# realpath - print the absolute name without symbolic links

`realpath` prints where a file really is: a name that starts with `/`, and goes through no symbolic link.

```
realpath [file ...]
```

Without a file, it prints that of the current directory. The files have to exist. There are no options.

## Examples

```
realpath notes.txt
realpath ../work
```

To find out if two names are of the same file, use `[ a -ef b ]`, which is described with [test](help:test).

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All names were printed |
| 1 | A file does not exist or cannot be reached, and the others were printed |
| 2 | There was an option |

## See Also

- [readlink](help:readlink), which prints what is in a link
- [pwd](help:pwd), of which `pwd -P` does so for the current directory
