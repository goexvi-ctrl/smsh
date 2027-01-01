# open - show files, or open links

`open` gives a file or a link to the app that smsh runs in, which shows it or passes it on to another app.

```
open file-or-link ...
```

What starts like a link, such as `https:` or `mailto:`, is one, unless there is a file with that name. `file:///path` is the file itself. Which files can be shown, and how, depends on the app. `open` does not wait until you have closed them.

There are no options, so the `-a` of macOS, which chooses an app, does not work.

## Examples

```
open photo.jpg
open report.pdf notes.txt
open https://go.dev
```

Show what a command prints:

```
help >commands.txt && open commands.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Everything was shown |
| 1 | Something does not exist or could not be shown, and the others were |
| 2 | There was no argument, or an option |
| 130 | `^C` ended it |

The program `smsh`, which runs in a terminal, does not have this command. In an app, `help` lists it if it is there.

## See Also

- [more](help:more), which shows a text in the terminal
