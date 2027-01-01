# find - list the files below a directory that pass some tests

`find` goes through directories and all that is below them, and prints the paths of the files that pass the tests.

```
find [path ...] [test ...]
```

Without a path, `find` starts at the current directory. Without a test, it prints everything, hidden files too. The names in each directory are sorted. It does not follow symbolic links.

## Tests

A file has to pass all tests that follow each other.

| Test | True if |
|---|---|
| `-name pattern` | The name matches the pattern, which is one like `*.txt`. Quote it, or the shell expands it |
| `-iname pattern` | It does, with capitals and small letters the same |
| `-path pattern` | The whole path matches, which begins with `./` for `find .`; here `*` matches a `/` too |
| `-type letter` | It is of this type: `f` a file, `d` a directory, `l` a symbolic link, `p` a pipe, `s` a socket, `b` or `c` a device |
| `-size number` | It has that many blocks of 512 bytes, rounded up; with `c`, `k`, `M` or `G` after the number, exactly that many bytes, KB, MB or GB |
| `-mtime days` | It was changed that many days ago, in full days |
| `-newer file` | It was changed later than that file |

Before the number of `-size` and `-mtime`, a `+` means more than it, and a `-` less.

| Joined | True if |
|---|---|
| `! test`, `-not test` | The test is not |
| `test -o test`, `-or` | One of them is |
| `test -a test`, `-and` | Both are. The `-a` can be left out |
| `\( ... \)` | What is in the parentheses is |

## What to Do With a File

| Action | What it does |
|---|---|
| `-print` | Prints the path. Without `-print` and `-print0`, `find` prints every file that passes the tests |
| `-print0` | Prints it with a null character after it, and not a new line, for `xargs -0` |
| `-prune` | Does not go into this directory |
| `-maxdepth n` | Goes at most this many levels down. The path itself is level 0 |
| `-mindepth n` | Leaves out what is above this level |

`-maxdepth` and `-mindepth` hold for the whole command, wherever they are.

There is no `-exec` and no `-delete`. Use [xargs](help:xargs) for both. Tests such as `-empty` and `-perm`, and the option `-L`, do not exist either.

## Examples

```
find . -name '*.txt'
find ~/work -type f -mtime -7
find . -type f -size +1M
find . \( -name '*.jpg' -o -name '*.png' \) -print
```

Leave out a directory:

```
find . -name .git -prune -o -type f -print
```

Without the `-print`, it would print `.git` too.

Run a command with all files that were found:

```
find . -name '*.tmp' -print0 | xargs -0 rm -f
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well, whether something was found or not |
| 1 | A test was wrong, and nothing was printed; or something could not be read, and the rest was printed |

## See Also

- [grep](help:grep), of which `grep -r` looks for a text in files
- [ls](help:ls), which lists one directory
