# printf - formatted output

`printf` prints its arguments in a format.

```
printf format [argument ...]
```

Text in the format is printed as it is, without a new line at the end unless the format has one. Each conversion, which starts with a `%`, takes the next argument.

If there are more arguments than the format takes, it is used again for the rest. If there are fewer, the missing ones are empty, or 0.

## Conversions

| Conversion | What it prints |
|---|---|
| `%s` | The argument, as text |
| `%b` | The same, with the escapes of the format in it replaced |
| `%d`, `%i`, `%u` | A whole number |
| `%x`, `%X`, `%o` | A whole number in hexadecimal, with small letters or capitals, or in octal |
| `%f`, `%e`, `%E`, `%g`, `%G` | A number with a fraction; without an exponent, with one, or whichever is shorter |
| `%c` | The first byte of the argument |
| `%%` | A `%` |

Between the `%` and the letter there can be, in this order:

| Part | What it does |
|---|---|
| `-`, `+`, `0`, `#` or a space | Puts the text at the left of its width, prints the sign of a positive number, fills with zeros, adds `0x` or `0`, or leaves a place for the sign |
| a number | Is the width, in characters: what is shorter is filled with spaces |
| a full stop and a number | Is the number of digits after the point; for `%g` of all digits, for a whole number the fewest digits, and for `%s` the most characters to print |

Without a number of digits, `%f` and `%e` print 6 after the point, and `%g` prints all that the number has. `%b` and `%c` ignore the width. `*` cannot stand for a width.

An argument for a whole number can also be hexadecimal, such as `0x1f`, or octal, with a 0 at its start. One that starts with a quotation mark, such as `"'A"`, is the number of the character after it in Unicode, here 65.

An argument that is not a number gives a message, and `printf` takes the part at its start that is one, or 0: `%d` prints `1.5` as 1, and `08` as 0, as 8 is no octal digit. Of a number that is too large it prints the largest possible one, also with a message. The rest is printed all the same.

`%u`, `%x`, `%X` and `%o` print a negative number as the unsigned one with the same 64 bits.

## Escapes

The format can have `\n` for a new line, `\t` for a tab, `\\` for a backslash, `\a`, `\b`, `\e`, `\f`, `\r` and `\v`, `\x41` for the byte with this hexadecimal number, and `\101` for that with this octal number. `\c` ends the output. In an argument for `%b`, the octal number can also have a 0 before it, such as `\0101`.

## Examples

Print one argument on each line:

```
printf '%s\n' "$@"
```

Print a table:

```
printf '%-8s %6.2f\n' pears 1.5 figs 12
```

prints

```
pears      1.50
figs      12.00
```

Write numbers with zeros before them:

```
for i in $(seq 3); do printf 'page-%03d.txt\n' $i; done
```

## Exit Status

It is 0, and 1 if there is no format, an argument was not a number or was too large, or the output could not be written. There are no options, so a format can start with a `-`. A `--` before the format is skipped.

## See Also

- [echo](help:echo), for plain text
