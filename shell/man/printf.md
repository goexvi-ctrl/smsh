# printf - print formatted output

`printf` formats its arguments according to a format string, and writes the result to standard output.

```
printf format [argument ...]
```

The format contains ordinary characters, which are printed unchanged, escape sequences, and conversion specifications, which start with `%`. Each conversion formats the next argument. No newline is added.

If the format contains a conversion, it is reused until all arguments are printed. Missing arguments are treated as the empty string or 0.

## Conversions

| Conversion | What it prints |
|---|---|
| `%s` | The argument as a string |
| `%b` | The argument as a string, with its escape sequences interpreted |
| `%c` | The first byte of the argument |
| `%d`, `%i`, `%u` | An integer in decimal |
| `%x`, `%X`, `%o` | An integer in hexadecimal, with lowercase or uppercase digits, or in octal |
| `%f` | A floating-point number, such as `1.500000` |
| `%e`, `%E` | A floating-point number with an exponent, such as `1.500000e+00` |
| `%g`, `%G` | A floating-point number in the shorter of the two styles |
| `%%` | A percent sign |

Between the `%` and the letter, there can be, in this order:

| Part | Meaning |
|---|---|
| Flags | `-` left-justifies the output, `+` prints the sign of positive numbers, a space reserves a place for the sign, `0` pads with zeros, and `#` adds a prefix such as `0x` |
| Width | The minimum number of characters. Shorter output is padded with spaces |
| Precision | A period and a number: the digits after the decimal point for `%f` and `%e` (the default is 6), the significant digits for `%g` (the default is as many as the number needs), the minimum number of digits for an integer, or the maximum number of characters for `%s` |

`%b` and `%c` ignore the width. A `*` as the width or precision is not supported.

An integer argument can be decimal, hexadecimal (`0x1f`), or octal (`037`). If it starts with a quotation mark, as in `"'A"`, its value is the Unicode code point of the next character, here 65.

An argument that is not a valid number causes an error message, and its valid prefix, or 0, is printed: `%d` prints `1.5` as 1. An integer that is out of range also causes a message, and the nearest valid number is printed. Negative numbers are printed by `%u`, `%x`, `%X` and `%o` as unsigned 64-bit values.

## Escape Sequences

| Sequence | Meaning |
|---|---|
| `\n`, `\t`, `\r` | Newline, tab, carriage return |
| `\a`, `\b`, `\e` | Alert (bell), backspace, escape |
| `\f`, `\v` | Form feed, vertical tab |
| `\\` | Backslash |
| `\101` | The byte with this octal value. In an argument for `%b`, also `\0101` |
| `\x41` | The byte with this hexadecimal value |
| `\c` | Ends the output |

## Examples

Print each argument on its own line:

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

Print numbers with leading zeros:

```
for i in $(seq 3); do printf 'page-%03d.txt\n' $i; done
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | There was no format, an argument was not a valid number or was out of range, or the output could not be written |

There are no options, so the format can start with a `-`.

## See Also

- [echo](help:echo), which prints its arguments unformatted
