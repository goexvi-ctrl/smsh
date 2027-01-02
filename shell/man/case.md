# case - run the commands for the first matching pattern

`case` compares a word with a list of patterns, and runs the commands of the first pattern that matches.

```
case word in
pattern [| pattern] ...) commands ;;
...
esac
```

Patterns separated by `|` are alternatives. If no pattern matches, no commands run. The last `;;` is optional, and a `(` can precede the first pattern of each list, as in `(*.go)`.

`case` is a reserved word and not a builtin command, so `help` does not list it.

A redirection or a pipe after the `esac` applies to all commands in the statement.

## Patterns

| Pattern | What it matches |
|---|---|
| `*` | Any string, including the empty string |
| `?` | Any single character |
| `[abc]`, `[a-z]` | Any one of the characters, or any character in the range |
| `[!abc]` | Any character that is not listed |
| anything else | Itself |

A pattern must match the entire word, and matching is case-sensitive. Unlike in a file name pattern, `*` and `?` also match a `/` and a leading period.

Quoted characters match literally: `"*"` matches only an asterisk. The value of an unquoted variable is used as a pattern, and the value of a quoted variable literally. The word does not need to be quoted, even if it contains blanks.

The `;&` operator and the extended patterns of ksh, such as `@(a|b)`, are not supported.

## Examples

```
for f in *; do
    case $f in
    *.go)         echo "$f: Go" ;;
    *.txt | *.md) echo "$f: text" ;;
    [A-Z]*)       echo "$f: starts with an uppercase letter" ;;
    *)            echo "$f: something else" ;;
    esac
done
```

The final `*` is the default: it matches any word that no earlier pattern matched.

## Exit Status

The exit status is that of the last command that ran, or 0 if none ran.

## See Also

- [if](help:if), which runs commands if a condition is true
- [test](help:test), which compares strings and numbers
