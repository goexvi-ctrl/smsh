# grep - search input for a pattern

`grep` prints the lines in which it finds a pattern.

```
grep [-cEFHhilnoqRrvw] [-A n] [-B n] [-C n] pattern [file ...]
grep [-cEFHhilnoqRrvw] [-A n] [-B n] [-C n] -e pattern ... [file ...]
```

Without a file, or for a file named `-`, `grep` reads standard input. With `-r` and no file, it searches the current directory. If there are several files, or `-r` is given, the name of the file comes before each line.

Put the pattern in single quotation marks, as most of its special characters also mean something to the shell.

## Options

| Option | What it does |
|---|---|
| `-i` | Takes capitals and small letters for the same |
| `-v` | Prints the lines that do not match |
| `-w` | Finds the pattern only where it is a whole word |
| `-F` | Takes the pattern for plain text, in which nothing is special |
| `-E` | Changes nothing: patterns are extended ones in any case |
| `-e pattern` | Searches for this pattern. It can be given several times, and can start with a `-` |
| `-n` | Prints the number of each line |
| `-o` | Prints only the parts that match, each on a line |
| `-c` | Prints only the number of lines that match, for each file |
| `-l` | Prints only the names of files with a match |
| `-q` | Prints nothing, and stops at the first match |
| `-H` | Prints the name of the file always |
| `-h` | Prints it never |
| `-r` | Searches all files in and below a directory, but no symbolic links, pipes and devices in it. Of a file that is not text, it prints only that it matches |
| `-R` | Does the same, and follows symbolic links |
| `-A n` | Prints also the `n` lines after each match |
| `-B n` | Prints also the `n` lines before it |
| `-C n` | Prints also the `n` lines before and after it |

With `-A`, `-B` and `-C`, a line `--` separates groups of lines that are not next to each other. After a name or a number there is a colon if the line matched, and a `-` if it did not.

Options have to come before the pattern. There are no long ones such as `--color`, and others such as `-x` and `-L` do not exist either. For `-x`, write `^(pattern)$`.

## Patterns

| Pattern | What it matches |
|---|---|
| `.` | Any character |
| `[abc]`, `[a-z]`, `[^0-9]` | One of these characters, one of a range, or one that is not in it |
| `^`, `$` | The start and the end of the line |
| `x*`, `x+`, `x?` | `x` any number of times, at least once, or at most once |
| `x{2}`, `x{2,}`, `x{2,4}` | `x` two times, at least two, or two to four |
| `a\|b` | `a` or `b` |
| `(ab)+` | A group, here one that is there at least once |
| `\d`, `\w`, `\s` | A digit; a letter, digit or underscore; a blank |
| `\b` | The start or the end of a word |
| `\.`, `\(`, `\*` | The character itself, without its meaning |

These are the regular expressions of the language Go, and [more](help:more) uses them too. A parenthesis, a brace, a bar, `+` or `?` is special without a backslash, and plain with one. In the `grep` of other systems it is the other way round, unless there is `-E`. `\1` for a repeated group does not work, and a pattern that begins with `*`, `+` or `?` is an error.

`\w` and `\b` know only the letters `a` to `z` and `A` to `Z`, while `-w` knows those of all languages, such as `é`. `\p{L}` is any letter.

## Examples

```
grep milk list.txt
grep -in 'to ?do' *.txt
ls | grep -v '\.txt$'
grep -e milk -e bread list.txt
```

Find a word in all files below a directory, with two lines around each:

```
grep -rw -C 2 total src
```

Print all numbers in a text:

```
grep -o '[0-9]+' notes.txt
```

Do something if a file has a word:

```
if grep -q milk list.txt; then echo "buy milk"; fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | A line matched |
| 1 | None did |
| 2 | The options or the pattern were wrong, or a file could not be read. With `-q`, a match still gives 0 |

## See Also

- [sed](help:sed), which changes what it finds
- [find](help:find), which looks for the names of files
