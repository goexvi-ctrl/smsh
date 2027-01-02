# grep - search input for a pattern

`grep` searches the named files, or standard input if no files are named, and prints each line that matches a pattern. It exits with status 0 if any line matches, and 1 if none does.

```
grep [-cEFHhilnoqRrvw] [-A n] [-B n] [-C n] pattern [file ...]
grep [-cEFHhilnoqRrvw] [-A n] [-B n] [-C n] -e pattern ... [file ...]
```

A file named `-` is standard input. With `-r` and no file, `grep` searches the current directory. With several files or `-r`, each line is prefixed with the name of its file.

Enclose the pattern in single quotation marks, as many of its characters are also special to the shell.

## Options

| Option | What it does |
|---|---|
| `-i` | Ignores case |
| `-v` | Selects the lines that do not match |
| `-w` | Matches only whole words |
| `-F` | Interprets the pattern as a fixed string, not a regular expression |
| `-E` | Uses extended regular expressions, which is the default |
| `-e pattern` | Searches for this pattern. Can be given several times, and allows a pattern that starts with `-` |
| `-n` | Prefixes each line with its line number |
| `-o` | Prints only the matching parts of a line, each on its own line |
| `-c` | Prints only the number of selected lines in each file |
| `-l` | Prints only the names of files with selected lines |
| `-q` | Prints nothing, and exits at the first match |
| `-H` | Always prints file names |
| `-h` | Never prints file names |
| `-r` | Searches directories recursively. Symbolic links, pipes, and devices in them are skipped |
| `-R` | The same, but follows symbolic links |
| `-A n` | Also prints `n` lines after each match |
| `-B n` | Also prints `n` lines before each match |
| `-C n` | Also prints `n` lines before and after each match |

With `-A`, `-B`, or `-C`, groups of lines are separated by `--`. File names and line numbers are followed by a colon for matching lines, and by a `-` for context lines.

For a binary file found with `-r`, `grep` prints only that it matches.

Options must precede the pattern. Long options such as `--color`, and the options `-L` and `-x`, are not supported. Instead of `-x`, use the pattern `^(pattern)$`.

## Patterns

Patterns are regular expressions in the syntax of the Go language:

| Pattern | What it matches |
|---|---|
| `.` | Any character |
| `[abc]`, `[a-z]`, `[^0-9]` | Any character in the set or range, or any that is not |
| `^`, `$` | The start or the end of the line |
| `x*`, `x+`, `x?` | Zero or more, one or more, or zero or one `x` |
| `x{2}`, `x{2,}`, `x{2,4}` | Exactly two, two or more, or two to four `x` |
| `a\|b` | `a` or `b` |
| `(ab)+` | A group, here repeated one or more times |
| `\d`, `\w`, `\s` | A digit; a letter, digit, or underscore; a blank |
| `\b` | A word boundary |
| `\.`, `\(`, `\*` | The literal character |

These are extended regular expressions, so `(`, `)`, `{`, `}`, `|`, `+` and `?` are operators without a backslash. In the `grep` of other systems, that requires `-E`. Back-references such as `\1` are not supported. A pattern cannot start with `*`, `+` or `?`.

`\w` and `\b` recognize only ASCII letters, while `-w` recognizes all Unicode letters. `\p{L}` matches any letter.

## Examples

```
grep milk list.txt
grep -in 'to ?do' *.txt
ls | grep -v '\.txt$'
grep -e milk -e bread list.txt
```

Search a directory recursively for a word, with two lines of context:

```
grep -rw -C 2 total src
```

Extract all numbers from a file:

```
grep -o '[0-9]+' notes.txt
```

Test whether a file contains a word:

```
if grep -q milk list.txt; then echo "buy milk"; fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | A line was selected |
| 1 | No line was selected |
| 2 | An option or the pattern was invalid, or a file could not be read. With `-q`, a match still returns 0 |

## See Also

- [sed](help:sed), which edits lines that match a pattern
- [find](help:find), which searches for files by name
