# cfmt - reformat the comment at the start of the input

`cfmt` reads and reformats one comment from standard input, and writes it to standard output. Any remaining text read is written verbatim to standard output.

```
cfmt [-n width] [-d delimiter] <file
```

`cfmt` joins and breaks the lines of the comment so that they have about the same length, and starts each with the comment delimiter. The comment must start on the first line of the input. Otherwise, the whole input is written verbatim.

`cfmt` is designed for use in the editor vi. With the cursor at the start of a comment, type `!}cfmt` and Return. That sends the text up to the next empty line to `cfmt`, and replaces it with the output. Code that directly follows the comment is sent too, and is not changed.

`cfmt` recognizes the delimiters `//`, `#`, and `--` followed by a space. Comments between `/*` and `*/` are not reformatted. Within the comment:

- An empty comment line separates paragraphs.
- Text with additional indentation, Go directives such as `//go:build`, and an initial `#!` line are not changed.
- Two spaces follow a period where lines are joined.

## Options

| Option | What it does |
|---|---|
| `-n width`, `--target=width` | Sets the maximum line length. The default is 80. A longer word is not broken |
| `-d delimiter`, `--delim=delimiter` | Sets the comment delimiter, for other languages, such as `-d %` |

## Examples

```
cat >hello.go <<'END'
// Hello says hello
// to the one whose name it gets, and returns what it has said.
func Hello(name string) string {
END
cfmt -n 40 <hello.go
```

prints

```
// Hello says hello to the one whose
// name it gets, and returns what it has
// said.
func Hello(name string) string {
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The width is too small for the comment, the input could not be read, the output could not be written, or there was an argument |
| 2 | An option was invalid |

## See Also

- [fmt](help:fmt), which reformats plain text
