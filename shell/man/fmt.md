# fmt - fill paragraphs of text

`fmt` joins the short lines and breaks the long ones of each paragraph, so that they all have about the same length.

```
fmt [option ...] [goal [maximum]] [file ...]
fmt [option ...] -w width [file ...]
```

Without a file, or for a file named `-`, `fmt` reads standard input. The lines get close to the goal, and not longer than the maximum, unless a word is. Without numbers, the goal is 65 and the maximum 75. With a goal only, the maximum is ten more.

Empty lines stay, and separate paragraphs. So does a change of the indentation, which also stays. Lines that start with a full stop, as in the source of old manual pages, are left alone.

## Options

| Option | What it does |
|---|---|
| `-w width` | Sets the goal and the maximum to this. `-72` is a short form of `-w 72` |
| `-s` | Makes the spaces between two words one, or two after the end of a sentence |
| `-p` | Lets the first line of a paragraph have an indentation of its own |
| `-m` | Keeps the lines at the start of a mail, such as `Subject:`, apart |
| `-n` | Fills lines that start with a full stop too |
| `-c` | Centers each line in the width of the goal, and does nothing else |
| `-l number` | Writes each so many spaces at the start of a line as a tab. Without it the number is 8; 0 leaves the spaces |
| `-t number` | Takes tab stops in the input to be this far apart, instead of 8 columns |
| `-d characters` | Takes these for the ends of sentences, instead of the full stop, `?` and `!`. Where two lines are joined after one, `fmt` puts two spaces |
| `-h` | Prints the list of options, on standard error |

A number after the options is a goal or a maximum. For a file with such a name, write `./2024`.

## Examples

```
fmt letter.txt
fmt 60 72 letter.txt
fmt -w 72 <letter.txt >filled.txt
```

In vi, `!}fmt` fills a paragraph.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | The output could not be written |
| 64 | The options or the numbers were wrong |
| 66 | A file could not be read |

## See Also

- [cfmt](help:cfmt), for the comments of a program
- [fold](help:fold), which only breaks lines
