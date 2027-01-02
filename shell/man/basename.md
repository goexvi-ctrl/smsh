# basename - strip directory (and suffix) from a path

`basename` prints the last component of a path, without the directory and, optionally, without a suffix.

```
basename path [suffix]
```

The suffix is not removed if it is the whole name. The file does not need to exist.

## Examples

```
basename /home/ann/notes.txt
basename /home/ann/notes.txt .txt
```

prints `notes.txt` and then `notes`.

Copy files to the current directory with a different suffix:

```
for f in ~/texts/*.txt; do
    cp "$f" "$(basename "$f" .txt).bak"
done
```

Parameter expansion does the same without a command: `${f##*/}` is the last component of `$f`, and `${f%.txt}` is `$f` without the suffix.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | No path was given, or the output could not be written |

## See Also

- [dirname](help:dirname), which prints the directory of a path
