# dirname - strip the last path component

`dirname` prints the directory of a path, which is the path without its last component.

```
dirname path
```

If the path does not contain a `/`, `dirname` prints `.`, the current directory. The file does not need to exist.

## Examples

```
dirname /home/ann/notes.txt
```

prints `/home/ann`.

Change to the directory of a script that is run with `sh`:

```
cd "$(dirname "$0")"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | No path was given, or the output could not be written |

## See Also

- [basename](help:basename), which prints the last component of a path
