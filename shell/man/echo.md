# echo - write arguments to standard output

`echo` prints its arguments with a space between them, and a new line at the end.

```
echo [-n] [-e] [-E] [argument ...]
```

## Options

| Option | What it does |
|---|---|
| `-n` | Leaves out the new line at the end |
| `-e` | Replaces the escapes in the table below |
| `-E` | Leaves them as they are, which is what `echo` does without an option |

`-ne` and `-en` stand for both. What looks like an option but is none of these is printed, and so is `--`.

| Escape | What it becomes |
|---|---|
| `\n`, `\t`, `\r` | A new line, a tab, a carriage return |
| `\a`, `\b`, `\e` | A bell, a backspace, an escape character |
| `\f`, `\v` | A form feed, a vertical tab |
| `\\` | A backslash |
| `\0101` | The byte with this octal number, of up to three digits after the 0 |
| `\x41` | The byte with this hexadecimal number, of one or two digits |
| `\c` | Nothing, and ends the output there, without a new line |

## Examples

```
echo Hello, world
echo -n 'no new line here'
echo -e 'name\tage'
echo "$file"
```

Quote a variable, as in the last line. Without the quotation marks the shell splits its value at blanks and expands a `*` in it.

To print a text that could be `-n` or another option, use `printf '%s\n' "$text"`.

## Exit Status

It is 0, and 1 if the output could not be written.

## See Also

- [printf](help:printf), which prints by a format
