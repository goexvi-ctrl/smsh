# chmod - change file modes (octal)

`chmod` sets who can read, write and execute a file.

```
chmod mode file ...
```

The mode is an octal number with a digit each for the owner, the group and all others. Each digit is a sum: 4 for reading, 2 for writing, and 1 for executing, which for a directory is the right to enter it.

| Mode | Who can do what |
|---|---|
| `644` | You can read and write, and all others only read |
| `600` | Only you can read and write |
| `755` | You can do everything, and all others read and execute |
| `700` | Only you can do everything |

Forms such as `u+x` do not work, and neither does `-R`. A fourth digit at the start, as in `4755`, is accepted, but has no effect.

smsh runs a script without the permission to execute it, so none needs a `chmod` for that.

## Examples

```
chmod 600 secret.txt
```

Change all files below a directory:

```
find work -type f -print0 | xargs -0 chmod 644
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The modes were changed |
| 1 | The mode is not valid, or a file could not be changed, and the others were |
| 2 | There was an option |

## See Also

- [umask](help:umask), for the permissions of new files
- [ls](help:ls), of which `ls -l` shows the permissions
