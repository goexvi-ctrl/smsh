# mktemp - create a temporary file or directory

`mktemp` creates an empty file with a name that no other file has, and prints the name.

```
mktemp [-d] [-t prefix | template]
```

Only you can read and write the file. It is in the directory that the variable `TMPDIR` names, or in `/tmp`. Nothing removes it for you.

## Options

| Option | What it does |
|---|---|
| `-d` | Creates a directory |
| `-t prefix` | Starts the name with this, before a full stop and ten random characters. If it ends in three capital X or more, those are replaced instead |

A template is the name of the file, with at least three capital X at its end, which `mktemp` replaces. It is a path, so `mktemp draft.XXXXXX` creates the file in the current directory.

The options `-p`, `-q` and `-u` of other systems do not exist.

## Examples

Use a file in a script, and remove it at the end:

```
tmp=$(mktemp) || exit
trap 'rm -f "$tmp"' EXIT
sort names.txt >"$tmp"
```

The same with a directory:

```
dir=$(mktemp -d) || exit
trap 'rm -rf "$dir"' EXIT
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | It was created |
| 1 | It could not be created, or the template is not valid; or there was more than one template, or one together with `-t` |
| 2 | The options were wrong |

## See Also

- [trap](help:trap), which runs a command at the end
