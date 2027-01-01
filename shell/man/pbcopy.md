# pbcopy - put standard input on the clipboard

`pbcopy` copies what it reads from standard input to the clipboard, and you can paste it in any app.

```
pbcopy
```

What was on the clipboard before is gone. The input has to be text in UTF-8, of at most 16 MB. If it is not, or the command before it in the pipe is interrupted, the clipboard stays as it was. But if that command fails and prints nothing, the clipboard is empty afterwards.

`pbcopy` takes no arguments: for a file, use `<`.

## Examples

```
pbcopy <letter.txt
pwd | pbcopy
```

Copy without the new line at the end:

```
printf %s "$(pwd)" | pbcopy
```

Sort the lines that are on the clipboard:

```
pbpaste | sort | pbcopy
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The text is on the clipboard |
| 1 | It is not: the input was not text, was too long or could not be read, or the app refused it |
| 2 | There was an argument |
| 130 | `^C` ended it |

The program `smsh`, which runs in a terminal, does not have this command. In an app, `help` lists it if it is there.

## See Also

- [pbpaste](help:pbpaste), which prints the clipboard
