# pbcopy - copy standard input to the clipboard

`pbcopy` copies standard input to the clipboard, replacing its contents.

```
pbcopy
```

The input must be UTF-8 text of at most 16 MB. Otherwise, the clipboard is not changed. There are no arguments: redirect the input from a file, as in the first example.

## Examples

```
pbcopy <letter.txt
pwd | pbcopy
```

Copy text without the trailing newline:

```
printf %s "$(pwd)" | pbcopy
```

Sort the lines on the clipboard:

```
pbpaste | sort | pbcopy
```

If a command before `pbcopy` in the pipeline fails without output, the clipboard is cleared.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The input is not valid text, is too long, or could not be read, or the app did not allow the copy |
| 2 | An argument was given |
| 130 | Interrupted by `^C` |

## Availability

Only some apps have this command. `help` lists it if it is available. The program `smsh`, which runs in a terminal, does not have it.

## See Also

- [pbpaste](help:pbpaste), which prints the clipboard
