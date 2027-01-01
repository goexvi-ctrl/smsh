# more - show text a screen at a time

`more` shows files, or what a pipe brings, and waits for a key after each screen.

```
more [file ...]
```

If all of it fits on the screen, `more` prints it and ends. Several files are shown as one text, with the name of each before it. A file named `-` is standard input.

## Keys

| Key | What it does |
|---|---|
| Space, `f`, Page Down, `^F` | Goes on by a screen |
| `b`, Page Up, `^B` | Goes back by a screen |
| `d`, `^D` | Goes on by half a screen |
| `u`, `^U` | Goes back by half a screen |
| Return, `j`, Down | Goes on by a line |
| `k`, Up | Goes back by a line |
| `g`, Home | Goes to the start |
| `G`, End | Goes to the end |
| `/pattern` and Return | Searches forward |
| `?pattern` and Return | Searches backward |
| `n` | Searches again in the same direction |
| `N` | Searches again in the other direction |
| `h` | Lists the keys |
| `q`, `^C` | Quits |

At the end of the text, `more` prints `(END)`. The keys that go forward then quit.

## Searching

A pattern is a regular expression like those of [grep](help:grep). The line that is found moves to the top, and all matches are shown in reverse video. `/` and Return, without a pattern, searches for the last one again.

## Examples

```
more notes.txt
help | more
grep -n milk *.txt | more
```

## What Is Shown

Control characters look like `^[`, and bytes that are not UTF-8 like `<80>`. Of a very long text, `more` keeps only the last part for going back: at most 64 MB, and less if the lines are short.

## Without a Terminal

If the output goes to a file or a pipe, or the command runs in the background, `more` copies its input as [cat](help:cat) does, without waiting for keys.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The text was shown, also if you quit before its end |
| 1 | A file could not be read, and the others were shown |
| 2 | The options were wrong, or there was neither a file nor a pipe to read |
| 130 | `^C` ended it |
