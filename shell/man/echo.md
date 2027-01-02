# echo - write arguments to standard output

`echo` writes its arguments to standard output, separated by spaces and followed by a newline.

```
echo [-n] [-e] [-E] [argument ...]
```

## Options

| Option | What it does |
|---|---|
| `-n` | Omits the trailing newline |
| `-e` | Interprets the escape sequences below |
| `-E` | Does not interpret escape sequences, which is the default |

`-n` and `-e` can be combined, as `-ne` or `-en`. Any other argument, such as `--`, is printed.

| Sequence | Meaning |
|---|---|
| `\n`, `\t`, `\r` | Newline, tab, carriage return |
| `\a`, `\b`, `\e` | Alert (bell), backspace, escape |
| `\f`, `\v` | Form feed, vertical tab |
| `\\` | Backslash |
| `\0101` | The byte with this octal value, of up to three digits after the 0 |
| `\x41` | The byte with this hexadecimal value, of one or two digits |
| `\c` | Ends the output, without a newline |

## Examples

```
echo Hello, world
echo -n 'no newline'
echo -e 'name\tage'
echo "$file"
```

Quote variables, as in the last example. Otherwise, the shell splits the value into words and expands patterns in it.

To print a string that could be an option, such as `-n`, use `printf '%s\n' "$text"`.

## Exit Status

The exit status is 0, or 1 if the output could not be written.

## See Also

- [printf](help:printf), which prints formatted output
