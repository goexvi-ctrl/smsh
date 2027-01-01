# tr - translate or delete characters

`tr` copies standard input to standard output, and replaces or deletes characters.

```
tr [-Ccs] set1 set2
tr -d [-Cc] set1
tr -s [-Cc] set1
tr -ds [-Cc] set1 set2
```

Each character that is in the first set becomes the one at the same place in the second. If the second set is shorter, its last character stands for the rest. `tr` takes no files: redirect its input, as in the examples.

## Options

| Option | What it does |
|---|---|
| `-d` | Deletes the characters of the first set |
| `-s` | Leaves one of several equal characters in a row, if they are in the last set given. It does so after the other changes |
| `-c`, `-C` | Takes all characters that are not in the first set, instead of those that are |

If `-c` is used to replace characters, all of them become the last one of the second set, also new lines that are not in the first set.

## Sets

| Written | Characters |
|---|---|
| `abc` | These |
| `a-z` | A range |
| `[:alpha:]`, `[:digit:]`, `[:alnum:]` | Letters, digits, or both |
| `[:upper:]`, `[:lower:]` | Capitals, small letters |
| `[:space:]`, `[:blank:]` | Blanks and new lines, or only spaces and tabs |
| `[:punct:]` | Punctuation |
| `\n`, `\r`, `\t`, `\\`, `\-` | A new line, a carriage return, a tab, a backslash, a dash |
| `\101`, `\x41` | The byte with this octal or hexadecimal number |

`[:cntrl:]`, `[:graph:]`, `[:print:]` and `[:xdigit:]` exist too: control characters, characters that can be seen, those and the space, and hexadecimal digits. The forms `[=e=]` and, in the second set, `[x*]` of other systems do not work.

Put the sets in single quotation marks. To change the case of all letters, also of those like `é`, use the classes in both sets, as in the first example. In the second set there can be no other classes, except with `-ds`.

## Examples

```
tr '[:lower:]' '[:upper:]' <notes.txt
tr -d '\r' <dos.txt >unix.txt
tr -s ' ' <table.txt
```

Print each word on a line of its own:

```
tr -cs '[:alnum:]' '\n' <notes.txt
```

Show the directories in `PATH`:

```
echo "$PATH" | tr : '\n'
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | There were too few or too many sets, or a set was wrong, or the input could not be read |
| 2 | The options were wrong |

## See Also

- [sed](help:sed), which replaces words and patterns
