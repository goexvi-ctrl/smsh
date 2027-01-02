# find - search directories for files

`find` recursively searches directories, and prints the path of each file that matches an expression.

```
find [path ...] [expression]
```

Without a path, `find` searches the current directory. Without an expression, it prints all files and directories, including hidden ones. The entries of each directory are sorted by name. Symbolic links are not followed. To search the directory that a link points to, add a slash, as in `find link/`.

## Tests

A file must satisfy all tests, unless they are combined with the operators below.

| Test | True if |
|---|---|
| `-name pattern` | The name of the file matches the pattern, such as `'*.txt'`. Quote the pattern, so that the shell does not expand it |
| `-iname pattern` | The same, ignoring case |
| `-path pattern` | The whole path matches the pattern. In it, `*` also matches a `/`. For `find .`, paths start with `./` |
| `-type letter` | The file is of this type: `f` regular file, `d` directory, `l` symbolic link, `p` pipe, `s` socket, `b` block device, `c` character device |
| `-size n` | The size is `n` blocks of 512 bytes, rounded up. With the suffix `c`, `k`, `M`, or `G`, the size is exactly `n` bytes, KB, MB, or GB |
| `-mtime n` | The file was modified `n` full days ago |
| `-newer file` | The file was modified more recently than `file` |

For `-size` and `-mtime`, `+n` means more than `n`, and `-n` less than `n`.

| Operator | True if |
|---|---|
| `! test`, `-not test` | The test is false |
| `test -a test`, `-and` | Both tests are true. This is the default between two tests |
| `test -o test`, `-or` | Either test is true |
| `\( expression \)` | The expression is true |

## Actions and Limits

| Action | What it does |
|---|---|
| `-print` | Prints the path, followed by a newline. This is the default if there is no `-print` or `-print0` |
| `-print0` | Prints the path, followed by a null character, for `xargs -0` |
| `-prune` | Does not descend into the directory |
| `-maxdepth n` | Descends at most `n` levels below the starting paths |
| `-mindepth n` | Ignores files at levels less than `n`. The starting paths are at level 0 |

`-maxdepth` and `-mindepth` apply to the whole search, wherever they appear in the expression.

There is no `-exec` or `-delete`; use [xargs](help:xargs) to process the files. The tests `-empty` and `-perm` and the option `-L` are not supported either.

## Examples

```
find . -name '*.txt'
find ~/work -type f -mtime -7
find . -type f -size +1M
find . \( -name '*.jpg' -o -name '*.png' \) -print
```

Exclude a directory:

```
find . -name .git -prune -o -type f -print
```

Without the `-print`, the output would include `.git` itself.

Remove all files that match:

```
find . -name '*.tmp' -print0 | xargs -0 rm -f
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success, whether or not any file matched |
| 1 | The expression is invalid, and nothing was searched; or a file or directory could not be read, and the rest was still searched |

## See Also

- [grep](help:grep), which searches the contents of files
- [ls](help:ls), which lists one directory
- [xargs](help:xargs), which runs a command on the files found
