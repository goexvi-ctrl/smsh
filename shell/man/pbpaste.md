# pbpaste - print the text on the clipboard

`pbpaste` writes the text on the clipboard to standard output, without adding a newline.

```
pbpaste
```

There are no arguments. If the clipboard does not contain text, `pbpaste` prints nothing.

The system may ask for permission to paste text that was copied in another app. If permission is denied, `pbpaste` fails.

## Examples

```
pbpaste
pbpaste >note.txt
pbpaste | wc -w
```

Run the commands on the clipboard, after reviewing them:

```
pbpaste | more
pbpaste | sh
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success, including when there is no text |
| 1 | Permission was denied, or the app was not in the foreground |
| 2 | An argument was given |
| 130 | Interrupted by `^C` |

## Availability

Only some apps have this command. `help` lists it if it is available. The program `smsh`, which runs in a terminal, does not have it.

## See Also

- [pbcopy](help:pbcopy), which copies text to the clipboard
