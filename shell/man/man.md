# man - display online manual pages

`man` shows the manual page of a command, or of a reserved word such as `if`.

```
man [-w columns] name ...
```

Several pages are shown one after another. In a terminal, `man` shows the text a screen at a time, like the command [more](more.md): Space moves forward, `b` moves back, `/` searches, `h` lists the other keys, and `q` quits. If the output is not a terminal, or the command `more` is not available, `man` writes the pages to standard output.

If the shell option `manview` is set, `man` first asks the terminal to show each page itself, as iPadSSH can. It does not wait until the page is closed. If the terminal cannot show the page, `man` prints it. With `-w`, or if the name is the path of a file, `man` prints the page without asking.

## Options

| Option | What it does |
|---|---|
| `-w columns` | Sets the maximum line length, from 1 to 1000000. The default is the width of the screen, or 80 if that is unknown |

Options must precede the names. Lines are broken between words. The lines of examples are not broken, and can exceed the width.

## Examples

Show this page:

```
man man
```

Save it with lines of 60 columns:

```
man -w 60 man >man.txt
```

Search it for a word:

```
man man | grep -i width
```

Have the terminal show pages if it can, for example in `.smshrc` on a server that is used from iPadSSH:

```
set -o manview
```

## Files

The page of a command is a file with the name of the command and the suffix `.md`, such as `man.md`. Most pages are part of smsh. The app that smsh runs in can provide others, which take precedence.

These names share the page of another name:

| Names | Page |
|---|---|
| `:` | `colon` |
| `.` | `source` |
| `[` | `test` |
| `typeset` | `local` |
| `then`, `elif`, `else`, `fi` | `if` |
| `do`, `done` | `for` |
| `until` | `while` |
| `esac` | `case` |

A name that contains a slash is the path of a file: `man ./greet.md` shows a page in the current directory.

## Writing a Page

A page is a UTF-8 text file in a subset of Markdown. To add a page for a command `greet`:

1. Write the page in a file `greet.md`.
2. Check it with `man ./greet.md`, and with `man -w 40 ./greet.md` for a narrow screen.
3. Put the file into the directory from which the app reads its pages. The README of smsh describes how the app specifies that directory.

An example of a page:

```
# greet - say hello

`greet` prints a greeting. It is *not* for **cats**.

## Options

| Option | What it does |
|---|---|
| `-n name` | Greets this person |
| `-a \| -b` | Selects a greeting |

> Without a name, `greet` greets everyone.

## See Also

- [man](man.md), which shows manual pages
- [Go](https://go.dev), in which `greet` is written
```

The first line should be shorter than 80 characters, and contain the same description that `help` prints.

The characters at the start of a line, after any spaces, determine its type:

| Line starts with | Type |
|---|---|
| `#` and a space | The title, on the first line of the page: the name, a hyphen surrounded by spaces, and a description |
| `##` or `###`, and a space | A heading or subheading |
| `-` or `*`, and a space | A list item |
| a number, a period, and a space | A numbered list item |
| `>` | A note, which is printed with a line at its left |
| `\|` | A table row. The first row is the header, and is followed by a row such as `\|---\|---\|` |
| three backquotes | The start or end of an example, which is printed literally |
| nothing | The end of the preceding element |
| anything else | A continuation of the preceding paragraph, item, or note, or a new paragraph. After a table, it is another row unless an empty line precedes it |

A list item, a note, or a table cell contains a single paragraph. Nested lists are not supported.

Within text, this markup is recognized:

| Markup | Printed as |
|---|---|
| `**bold**`, `*italic*`, `` `code` `` | The text without the markup |
| `[the editor](vi.md)` | the editor (man vi), or only the text if it is the name of the page |
| `[Go](https://go.dev)` | Go (https://go.dev) |
| `<https://go.dev>` | The address |
| `&lt;` | The character that the HTML entity represents |
| `\*` | The punctuation character after the backslash |

`_` has the same meaning as `*`.

To refer to another manual page, link to its file, as in `[grep](grep.md)`. Add the anchor of a heading to refer to a section, as in `[grep](grep.md#patterns)`. The anchor is the heading in lowercase, without markup and apostrophes, and with each run of other characters that are not letters or digits replaced by a hyphen. `man` cannot follow links, but other programs that show the pages can. They, and `man`, find a page by the name of its file, and ignore any directory in the link.

Enclose commands, file names, and any text that contains `*`, `_`, `<`, `&` or a backslash in backquotes. Code is printed literally, except that a tab becomes a space, and that a `|` in a table must be preceded by a backslash.

Other Markdown, such as HTML tags, is printed as it is. `man` does not report errors in a page.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A page was not found or could not be read, or the output could not be written. The other pages are still shown |
| 2 | An option was invalid, or no name was given |
| 130 | Interrupted by `^C` |

## See Also

- [set](set.md), which sets the option `manview`
- [help](help.md), which lists the builtin commands
