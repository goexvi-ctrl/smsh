# umask - set the file creation mask

`umask` says which permissions new files and directories do not get.

```
umask [mask]
```

Without a mask, it prints the one that is set, such as `0022`.

The mask is an octal number with a digit each for the owner, the group and all others. In each digit, 4 is for reading, 2 for writing and 1 for executing. A new file gets the permissions 666 without those of the mask, and a new directory 777 without them. Files that exist are left alone.

| Mask | Who can use new files |
|---|---|
| `022` | You can read and write them, and all others only read them |
| `077` | Only you can use them |

Forms such as `u=rwx`, and the option `-S`, do not exist here.

> The mask belongs to the whole process. One that is set in `( )` or in a script stays after it, and an app that has several shells has one mask for all of them.

## Examples

Create a file that only you can read:

```
old=$(umask)
umask 077
echo 'my secret' >secret.txt
umask $old
```

## Exit Status

It is 0, and 1 if the mask is not an octal number.

## See Also

- [chmod](help:chmod), which changes files that exist
