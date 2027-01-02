# chmod - change file modes (octal)

`chmod` sets the read, write, and execute permissions of files and directories.

```
chmod mode file ...
```

The mode is an octal number with one digit each for the owner, the group, and others. Each digit is the sum of 4 (read), 2 (write), and 1 (execute). For a directory, execute permission is permission to enter it.

| Mode | Permissions |
|---|---|
| `644` | The owner can read and write; the group and others can read |
| `600` | Only the owner can read and write |
| `755` | The owner has all permissions; the group and others can read and execute |
| `700` | Only the owner has permissions, and has all of them |

Symbolic modes such as `u+x` and the option `-R` are not supported. The set-user-ID, set-group-ID, and sticky bits cannot be set: the first digit of a mode such as `4755` is ignored.

smsh runs a script even if it does not have execute permission.

## Examples

```
chmod 600 secret.txt
```

Set the permissions of all files below a directory:

```
find work -type f -print0 | xargs -0 chmod 644
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The mode is invalid, or the permissions of a file could not be changed. The other files are still changed |
| 2 | An option was given; there are none |

## See Also

- [umask](help:umask), which sets the permissions of new files
- [ls](help:ls), which prints permissions with `-l`
