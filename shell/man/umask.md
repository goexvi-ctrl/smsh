# umask - set the file creation mask

`umask` sets or prints the file creation mask, which specifies the permissions that new files and directories do not get.

```
umask [mask]
```

Without an argument, `umask` prints the current mask, such as `0022`.

The mask is an octal number with one digit each for the owner, the group, and others. Each digit is the sum of 4 (read), 2 (write), and 1 (execute). These permissions are removed from the default mode, which is 666 for a file and 777 for a directory. Existing files are not affected.

| Mask | Permissions of a new file |
|---|---|
| `022` | The owner can read and write; the group and others can read |
| `077` | Only the owner can read and write |

Symbolic masks such as `u=rwx`, and the option `-S`, are not supported.

> The mask applies to the whole process. A mask set in a subshell or a script remains in effect afterward, and is shared by all shells in the same app.

## Examples

Create a file that only its owner can read:

```
old=$(umask)
umask 077
echo 'my secret' >secret.txt
umask $old
```

## Exit Status

The exit status is 0, or 1 if the mask is not an octal number.

## See Also

- [chmod](help:chmod), which changes the permissions of existing files
