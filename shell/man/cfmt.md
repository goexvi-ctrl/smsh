# cfmt - reformat the comment at the start of the input

`cfmt` fills the comment of a program, so that its lines have about the same length, and keeps the signs that make it a comment.

```
cfmt [-n width] [-d delimiter] <file
```

It reads standard input, and takes no files. It changes only the comment at the start, and copies the rest as it is. `cfmt` is made for the editor vi, in which `!}cfmt` runs it on a part of the text.

`cfmt` knows comments that start with `//`, with `#`, or with `--` and a space. An empty line of the comment separates paragraphs. Text that is indented further, directives of Go such as `//go:build`, and a first line with `#!` stay as they are. Where two lines are joined after a full stop, `cfmt` puts two spaces. A comment between `/*` and `*/` is not changed.

## Options

| Option | What it does |
|---|---|
| `-n width`, `--target=width` | Makes the lines at most this long, instead of 80, unless a word is longer |
| `-d delimiter`, `--delim=delimiter` | Says what each line of the comment starts with, for languages that `cfmt` does not know, such as `-d %` |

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
| 0 | All went well |
| 1 | The width leaves no room for the text, the input could not be read or the output not written, or there was an argument |
| 2 | The options were wrong |

## See Also

- [fmt](help:fmt), for plain text
