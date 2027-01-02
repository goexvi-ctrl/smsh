# open - open files or URLs in the app

`open` opens files and URLs in the app that smsh runs in, which shows them or passes them to another app.

```
open file-or-url ...
```

An argument that starts with a URL scheme, such as `https:` or `mailto:`, is a URL, unless a file with that name exists. `file:///path` refers to the file itself. The app determines which types of files can be shown. `open` does not wait until they are closed.

There are no options; `-a`, which selects an app in macOS, is not supported.

## Examples

```
open photo.jpg
open report.pdf notes.txt
open https://go.dev
```

Show the output of a command in the app:

```
help >commands.txt && open commands.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file does not exist or could not be shown. The others are still shown |
| 2 | There was no argument, or an option was given |
| 130 | Interrupted by `^C` |

## Availability

Only some apps have this command. `help` lists it if it is available. The program `smsh`, which runs in a terminal, does not have it.

## See Also

- [more](help:more), which shows text in the terminal
