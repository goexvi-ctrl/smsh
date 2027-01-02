# more - show text a screen at a time

`more` shows the named files, or standard input if no files are named, one screen at a time, and waits for a key after each.

```
more [file ...]
```

A file named `-` is standard input. Several files are shown as one text, each preceded by its name. Text that fits on the screen is printed without waiting.

If the output is not a terminal, or the command runs in the background, `more` copies its input to standard output, as [cat](help:cat) does.

## Keys

| Key | What it does |
|---|---|
| Space, `f`, Page Down, `^F` | Moves forward one screen |
| `b`, Page Up, `^B` | Moves back one screen |
| `d`, `^D` | Moves forward half a screen |
| `u`, `^U` | Moves back half a screen |
| Return, `j`, Down | Moves forward one line |
| `k`, Up | Moves back one line |
| `g`, Home | Moves to the start |
| `G`, End | Moves to the end |
| `/pattern` and Return | Searches forward |
| `?pattern` and Return | Searches backward |
| `n` | Repeats the last search |
| `N` | Repeats the last search in the opposite direction |
| `h` | Lists the keys |
| `q`, `^C` | Quits |

At the end of the text, `more` shows `(END)`, and the keys that move forward quit.

A search pattern is a regular expression, as described in [grep](help:grep#patterns). The matching line moves to the top of the screen, and all matches are highlighted. An empty pattern repeats the last one.

## Display

Control characters are shown as in `^[`, and bytes that are not valid UTF-8 as in `<80>`.

`more` keeps up to 64 MB of text for moving back. Earlier text is discarded.

## Examples

```
more notes.txt
help | more
grep -n milk *.txt | more
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success, including when `q` was pressed before the end |
| 1 | A file could not be read. The others are still shown |
| 2 | An option was invalid, or no file was named and standard input is a terminal |
| 130 | Interrupted by `^C` |
