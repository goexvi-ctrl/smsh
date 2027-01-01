# test - evaluate a conditional expression

`test` compares strings, numbers and files. It prints nothing: its status says whether the expression is true.

```
test expression
[ expression ]
```

`[` is the same command, which needs a `]` as its last argument. Each part of the expression is an argument of its own, so there are blanks between all of them, also after the `[` and before the `]`. The `[[ ]]` of ksh does not exist in smsh.

## Strings

| Expression | True if |
|---|---|
| `-n s`, or `s` alone | The string is not empty |
| `-z s` | It is empty |
| `a = b`, `a == b` | They are the same |
| `a != b` | They differ |
| `a \< b`, `a \> b` | The first sorts before the second, or after it, by bytes. Without the backslash it would be a redirection |

The sign `=` compares text and not patterns. For those there is the statement `case`.

## Numbers

| Expression | True if |
|---|---|
| `m -eq n`, `m -ne n` | They are equal, or not |
| `m -lt n`, `m -le n` | The first is less, or less or equal |
| `m -gt n`, `m -ge n` | The first is greater, or greater or equal |

They have to be whole numbers, in decimal: `010` is 10.

## Files

| Expression | True if |
|---|---|
| `-e file` | It exists |
| `-f file` | It is a regular file |
| `-d file` | It is a directory |
| `-s file` | It is not empty |
| `-L file`, `-h file` | It is a symbolic link |
| `-r file`, `-w file`, `-x file` | Someone has the permission to read, write or execute it, who need not be you |
| `-p`, `-S`, `-b`, `-c` | It is a pipe, a socket, a block device or a character device |
| `a -nt b` | The first is newer, or only the first exists |
| `a -ot b` | The first is older, or only the second exists |
| `a -ef b` | Both names are of the same file |

All but `-L` and `-h` look at the file that a symbolic link leads to. `-t` exists, but is always false. `-G`, `-k`, `-O` and `-u` do not exist.

## Joining Expressions

| Expression | True if |
|---|---|
| `! x` | The expression is false |
| `x -a y` | Both are true |
| `x -o y` | One of them is; `-a` goes before `-o` |
| `\( x \)` | The expression is true. The parentheses need the backslash |

`[ x ] && [ y ]` says the same as `-a`. It is easier to read, and right for any string, also one such as `=` that looks like a part of the expression.

## Examples

```
if [ -f notes.txt ]; then cat notes.txt; fi
[ "$#" -ge 1 ] || echo "usage: greet name"
[ "$answer" = yes ] && echo "fine"
```

Put quotation marks around variables. If `answer` is empty, `[ $answer = yes ]` is `[ = yes ]`, which is an error.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The expression is true |
| 1 | It is false, or there is none, or a part of it or the `]` is missing, or something is not a number, which gives a message |
| 2 | There is something after the end of the expression |

## See Also

- [grep](help:grep), to look for a pattern in a text
