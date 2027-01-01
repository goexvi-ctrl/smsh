# pbpaste - print the text on the clipboard

`pbpaste` prints the text that is on the clipboard, as it is. It adds no new line at the end.

```
pbpaste
```

It takes no arguments. If there is no text on the clipboard, for instance because a picture is there, it prints nothing.

The system may ask you whether the app is allowed to paste what another app has copied. If you say no, `pbpaste` fails.

## Examples

```
pbpaste
pbpaste >note.txt
pbpaste | wc -w
```

Run the commands that are on the clipboard, after a look at them:

```
pbpaste | more
pbpaste | sh
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The text was printed, or there was none |
| 1 | The app was not allowed to have it, or was not on the screen |
| 2 | There was an argument |
| 130 | `^C` ended it |

The program `smsh`, which runs in a terminal, does not have this command. In an app, `help` lists it if it is there.

## See Also

- [pbcopy](help:pbcopy), which puts a text on the clipboard
