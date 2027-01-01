# basename - strip directory (and suffix) from a path

`basename` prints the last part of a path.

```
basename path [suffix]
```

If the last part ends in the suffix, it is printed without that, unless it would be empty then. The file does not have to exist.

## Examples

```
basename /home/ann/notes.txt
basename /home/ann/notes.txt .txt
```

prints `notes.txt` and then `notes`.

Copy each file to the current directory, with another ending:

```
for f in ~/texts/*.txt; do
    cp "$f" "$(basename "$f" .txt).bak"
done
```

The shell can do the same by itself: `${f##*/}` is the last part of `$f`, and `${f%.txt}` is `$f` without the suffix.

## Exit Status

It is 0, and 1 if there is no path or the output could not be written. There are no options, but a `--` before the path is skipped. `basename` ignores what follows the suffix.

## See Also

- [dirname](help:dirname), which prints the rest of the path
