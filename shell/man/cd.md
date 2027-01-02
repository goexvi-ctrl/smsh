# cd - change the working directory

`cd` changes the current directory.

```
cd [-LP] [directory]
```

Without a directory, `cd` changes to the home directory, `$HOME`. `cd -` changes to the previous directory, `$OLDPWD`, and prints its name.

## Options

| Option | What it does |
|---|---|
| `-L` | Resolves `..` logically: a symbolic link that was followed counts as a directory. This is the default |
| `-P` | Resolves `..` physically, and sets `PWD` to a path without symbolic links. `-P` overrides `-L` |

## Examples

```
cd ~/work
cd ..
cd -
cd "My Notes"
```

Change the directory for a few commands only:

```
(cd /tmp && ls)
```

## Symbolic Links

If `near` is a symbolic link to `far/away`, then after `cd near` the current directory is shown as `near`, and `cd ..` returns to the directory that contains the link.

Other commands resolve `..` physically: in the same place, `ls ..` lists `far`.

## Variables

| Variable | Value |
|---|---|
| `HOME` | The home directory |
| `PWD` | The current directory, set by `cd` |
| `OLDPWD` | The previous directory, set by `cd` |

`CDPATH` is not supported.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The directory does not exist or cannot be entered, or `HOME` or `OLDPWD` is required and not set. The current directory is not changed |
| 2 | An option was invalid |

Additional arguments are ignored, so `cd My Notes` without quotation marks changes to a directory `My`.

## See Also

- [pwd](help:pwd), which prints the current directory
- [realpath](help:realpath), which resolves symbolic links
