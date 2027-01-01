# cd - change the working directory

`cd` changes the current directory, in which commands look for files whose names do not start with a `/`.

```
cd [-LP] [directory]
```

Without a directory, `cd` goes to your home directory, which is the value of `HOME`. `cd -` goes back to where you were before the last `cd`, and prints the name of that directory.

## Options

| Option | What it does |
|---|---|
| `-P` | Takes `..` for the directory that is really above, and gives the new directory its name without symbolic links |
| `-L` | Takes `..` for the way back through a symbolic link, as `cd` does without an option; if both are given, `-P` counts |

## Examples

```
cd ~/work
cd ..
cd -
cd "My Notes"
```

Go somewhere for a few commands only:

```
(cd /tmp && ls)
```

## Symbolic Links

`cd` remembers the symbolic links that it went through. If `near` is a link to `far/away`, then after `cd near` the name of the directory ends in `near`, and `cd ..` goes to the directory that has the link in it.

Other commands do not know of that, and take `..` for the directory that is really above: there, `ls ..` lists `far`.

## Variables

| Variable | Value |
|---|---|
| `HOME` | Where `cd` goes without a directory |
| `PWD` | The current directory, set by `cd` |
| `OLDPWD` | The one before, set by `cd` and used by `cd -` |

`CDPATH`, which other shells have, means nothing here.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The directory was changed |
| 1 | There is no such directory, or it cannot be entered, or `HOME` or `OLDPWD` is needed and not set; the directory stays as it was |
| 2 | The options were wrong |

`cd` ignores what follows the directory. So `cd My Notes`, without quotes, looks for a directory `My`.

## See Also

- [pwd](help:pwd), which prints the current directory
- [realpath](help:realpath), which prints a name without symbolic links
