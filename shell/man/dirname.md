# dirname - strip the last path component

`dirname` prints the directory of a path, which is all but its last part.

```
dirname path
```

If the path has no `/`, it prints a full stop, which stands for the current directory. The file does not have to exist.

## Examples

```
dirname /home/ann/notes.txt
dirname notes.txt
```

prints `/home/ann`, and then a full stop.

Go to the directory of a script from within it, if it was run with `sh`:

```
cd "$(dirname "$0")"
```

## Exit Status

It is 0, and 1 if there is no path or the output could not be written. There are no options, but a `--` before the path is skipped. `dirname` ignores what follows the path.

## See Also

- [basename](help:basename), which prints the last part
