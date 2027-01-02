# mktemp - create a temporary file or directory

`mktemp` creates an empty temporary file with a unique name, and prints its path.

```
mktemp [-d] [-t prefix | template]
```

The file is created in `$TMPDIR`, or in `/tmp` if that is not set. Only the owner can read and write it. It is not removed automatically.

A template is a path that ends in three or more `X` characters, which are replaced by random ones. `mktemp draft.XXXXXX` creates a file in the current directory.

## Options

| Option | What it does |
|---|---|
| `-d` | Creates a directory instead of a file |
| `-t prefix` | Creates a name from the prefix, a period, and ten random characters. If the prefix ends in three or more `X`, they are replaced instead |

The options `-p`, `-q` and `-u` are not supported.

## Examples

Use a temporary file in a script, and remove it at exit:

```
tmp=$(mktemp) || exit
trap 'rm -f "$tmp"' EXIT
sort names.txt >"$tmp"
```

Use a temporary directory:

```
dir=$(mktemp -d) || exit
trap 'rm -rf "$dir"' EXIT
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The file could not be created, the template is invalid, or there was more than one template |
| 2 | An option was invalid |

## See Also

- [trap](help:trap), which runs commands at exit
