# tr - translate or delete characters

`tr` copies standard input to standard output, replacing or deleting selected characters.

```
tr [-Ccs] set1 set2
tr -d [-Cc] set1
tr -s [-Cc] set1
tr -ds [-Cc] set1 set2
```

Each character in `set1` is replaced by the character at the same position in `set2`. If `set2` is shorter, its last character is repeated. `tr` does not accept file names; redirect its input.

## Options

| Option | What it does |
|---|---|
| `-d` | Deletes the characters in `set1` |
| `-s` | Squeezes each run of the same character to one, for the characters in the last set given. This is done after replacing or deleting |
| `-c`, `-C` | Complements `set1`: selects all characters that are not in it. When replacing, they all become the last character of `set2` |

## Sets

| Notation | Characters |
|---|---|
| `abc` | The characters listed |
| `a-z` | A range |
| `[:alpha:]`, `[:digit:]`, `[:alnum:]` | Letters, digits, or both |
| `[:upper:]`, `[:lower:]` | Uppercase or lowercase letters |
| `[:space:]`, `[:blank:]` | Whitespace including newlines, or only spaces and tabs |
| `[:punct:]` | Punctuation |
| `[:cntrl:]` | Control characters |
| `[:print:]`, `[:graph:]` | Printable characters, with or without the space |
| `[:xdigit:]` | Hexadecimal digits |
| `\n`, `\r`, `\t`, `\\`, `\-` | Newline, carriage return, tab, backslash, hyphen |
| `\101`, `\x41` | The byte with this octal or hexadecimal value |

Enclose the sets in single quotation marks. To convert case, use `[:lower:]` and `[:upper:]` in both sets, as in the first example. Unlike `a-z`, they include letters such as `é`. Other classes are not allowed in `set2`, except with `-ds`. The notations `[=e=]` and `[x*]` are not supported.

## Examples

```
tr '[:lower:]' '[:upper:]' <notes.txt
tr -d '\r' <dos.txt >unix.txt
tr -s ' ' <table.txt
```

Print each word on its own line:

```
tr -cs '[:alnum:]' '\n' <notes.txt
```

List the directories in `PATH`:

```
echo "$PATH" | tr : '\n'
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A set was invalid, the number of sets was wrong, or the input could not be read |
| 2 | An option was invalid |

## See Also

- [sed](help:sed), which replaces strings and patterns
