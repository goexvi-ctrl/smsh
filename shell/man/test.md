# test - evaluate a conditional expression

`test` evaluates an expression that compares strings or numbers, or tests the attributes of a file. It exits with status 0 if the expression is true, and 1 if it is not.

```
test expression
[ expression ]
```

`[` is the same command, and requires a `]` as its last argument. Each operator and operand, and the `]`, is a separate argument, so there must be blanks between them. The `[[ ]]` of ksh is not supported.

## Strings

| Expression | True if |
|---|---|
| `-n s`, or `s` alone | The string `s` is not empty |
| `-z s` | The string `s` is empty |
| `a = b`, `a == b` | The strings are equal |
| `a != b` | The strings are not equal |
| `a \< b`, `a \> b` | `a` sorts before or after `b`, compared byte by byte. The backslash prevents a redirection |

The `=` operator does not match patterns. Use [case](help:case) for that.

## Numbers

| Expression | True if |
|---|---|
| `m -eq n`, `m -ne n` | The numbers are equal, or not equal |
| `m -lt n`, `m -le n` | `m` is less than, or less than or equal to, `n` |
| `m -gt n`, `m -ge n` | `m` is greater than, or greater than or equal to, `n` |

The operands must be decimal integers.

## Files

| Expression | True if |
|---|---|
| `-e file` | The file exists |
| `-f file` | It is a regular file |
| `-d file` | It is a directory |
| `-s file` | It is not empty |
| `-L file`, `-h file` | It is a symbolic link |
| `-r file`, `-w file`, `-x file` | Its mode grants read, write, or execute permission to anyone, not necessarily to the current user |
| `-p`, `-S`, `-b`, `-c` | It is a pipe, a socket, a block device, or a character device |
| `a -nt b` | File `a` is newer than `b`, or only `a` exists |
| `a -ot b` | File `a` is older than `b`, or only `b` exists |
| `a -ef b` | Both paths refer to the same file |

All of these except `-L` and `-h` follow symbolic links. `-t` is always false. `-G`, `-k`, `-O` and `-u` are not supported.

## Operators

| Expression | True if |
|---|---|
| `! x` | `x` is false |
| `x -a y` | Both `x` and `y` are true |
| `x -o y` | Either `x` or `y` is true. `-a` has higher precedence |
| `\( x \)` | `x` is true. Used for grouping |

Prefer `[ x ] && [ y ]` to `-a`, and `||` to `-o`. They are not ambiguous if an operand looks like an operator.

## Examples

```
if [ -f notes.txt ]; then cat notes.txt; fi
[ "$#" -ge 1 ] || echo "usage: greet name"
[ "$answer" = yes ] && echo "fine"
```

Quote variables. If `answer` is empty, `[ $answer = yes ]` becomes `[ = yes ]`, which is an error.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The expression is true |
| 1 | The expression is false, missing, or incomplete, an operand is not an integer, or the `]` is missing |
| 2 | There are additional arguments after the expression |

## See Also

- [if](help:if) and [while](help:while), which use a condition
- [case](help:case), which compares a word with patterns
- [grep](help:grep), which searches text for a pattern
