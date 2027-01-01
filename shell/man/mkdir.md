# mkdir - create directories

`mkdir` creates directories.

```
mkdir [-p] directory ...
```

## Options

| Option | What it does |
|---|---|
| `-p` | Creates the directories above it too if they are missing, and does not fail if it exists |

There is no `-m`. Use `chmod` for other permissions than those that `umask` leaves.

## Examples

```
mkdir notes
mkdir -p work/2027/january
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The directories were created |
| 1 | One could not be created, for instance because it exists, and the others were |
| 2 | The options were wrong |

## See Also

- [rmdir](help:rmdir), which removes them
- [cd](help:cd), which goes into one
