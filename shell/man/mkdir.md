# mkdir - create directories

`mkdir` creates the named directories.

```
mkdir [-p] directory ...
```

## Options

| Option | What it does |
|---|---|
| `-p` | Also creates missing parent directories, and ignores directories that exist |

There is no `-m`. New directories have the permissions that the `umask` allows; use `chmod` to change them.

## Examples

```
mkdir notes
mkdir -p work/2027/january
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A directory could not be created, for example because it exists. The others are still created |
| 2 | An option was invalid |

## See Also

- [rmdir](help:rmdir), which removes empty directories
- [umask](help:umask), which sets the permissions of new files and directories
