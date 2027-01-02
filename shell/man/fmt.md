# fmt - reformat paragraphs of text

`fmt` reads the named files, or standard input if no files are named, reformats each paragraph, and writes the result to standard output. Short lines are joined and long ones broken, so that they all have about the same length.

```
fmt [option ...] [goal [maximum]] [file ...]
fmt [option ...] -w width [file ...]
```

A file named `-` is standard input. Lines are filled to about the goal length, and do not exceed the maximum unless a single word does. The default goal is 65 and the default maximum is 75. If only a goal is given, the maximum is 10 more.

Empty lines and changes of indentation separate paragraphs, and are preserved. Lines that start with a period, as in roff source, are not changed.

## Options

| Option | What it does |
|---|---|
| `-w width` | Sets both the goal and the maximum. `-72` is a short form of `-w 72` |
| `-s` | Collapses multiple spaces between words to one, or to two after the end of a sentence |
| `-p` | Allows the first line of a paragraph to have a different indentation |
| `-m` | Preserves mail header lines, such as `Subject:` |
| `-n` | Also reformats lines that start with a period |
| `-c` | Centers each line within the goal width, instead of filling paragraphs |
| `-l number` | Replaces each run of this many leading spaces with a tab. The default is 8, and 0 keeps the spaces |
| `-t number` | Sets the width of tabs in the input. The default is 8 |
| `-d characters` | Sets the characters that end a sentence. The default is a period, `?`, and `!`. Two spaces follow them where lines are joined |
| `-h` | Prints a list of the options to standard error |

Without `-w`, a number after the options is the goal or the maximum. To name a file such as `2024`, write `./2024`.

## Examples

```
fmt letter.txt
fmt 60 72 letter.txt
fmt -w 72 <letter.txt >formatted.txt
```

In the editor vi, `!}fmt` and Return, typed at the start of a paragraph, reformats it.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The output could not be written |
| 64 | An option or a number was invalid |
| 66 | A file could not be read |

## See Also

- [cfmt](help:cfmt), which reformats comments in source code
- [fold](help:fold), which only breaks long lines
