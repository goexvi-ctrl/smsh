# man - display online manual pages

`man` shows the manual page of a command. It reads the page, which is a Markdown file, and prints it as plain text that fits the width of the screen.

```
man [-w columns] name ...
```

Several pages are printed one after another, in the order of the names.

On a terminal, `man` shows the text a screen at a time, as the command `more` does: Space goes on, `b` goes back, `/` searches, `h` lists the other keys and `q` quits. If the output goes to a file or a pipe, or the app that smsh runs in does not have the command `more`, `man` prints everything at once.

> If there is no page for a command, `help` still has a line about it. Most commands also print a list of their options if you give them one that they do not have, as in `ls --options`.

## Options

| Option | What it does |
|---|---|
| `-w columns` | Makes the lines at most this long, instead of as long as the screen is wide. The number is from 1 to 1000000. |

Options come before the names.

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

## The Width

Without `-w`, the lines are as long as the screen is wide, also when the output goes to a file or a pipe. If smsh does not know how wide the screen is, they are at most 80 columns long.

`man` breaks lines between words, and a word only if it is longer than a whole line. It never breaks the lines of an example, so those can be longer than the width.

If you make the window wider or narrower while `more` shows a page, the text keeps the width it had. Quit and run `man` again.

## Where the Pages Are

The page of a command is a file with the name of the command and `.md`, such as `man.md`. The page of `:` is in `colon.md`. Some commands share a page: `[` has that of `test`, `typeset` that of `local`, and the command `.` that of `source`. Some pages are part of smsh. The app that smsh runs in can have a directory with more of them. If both have a page for a command, `man` shows that of the app.

A name with a slash in it is the path of a file, wherever that is. So `man ./greet.md` shows a page that is in the current directory.

## Writing a Page

A page is a text file in UTF-8, in a small part of Markdown. To add one for a command `greet`:

1. Write it in a file `greet.md`.
2. Look at it with `man ./greet.md`, and with `man -w 40 ./greet.md` for a narrow screen.
3. Put the file in the directory from which the app takes its pages. The README of smsh says how the app names that directory.

This is such a page:

```
# greet - say hello

`greet` says hello. It is *not* for **cats**.

## Options

| Option | What it does |
|---|---|
| `-n name` | Says hello to that name |
| `-a \| -b` | Chooses a greeting |

> Without a name, `greet` says hello to everyone.

## See Also

- [man](help:man), for reading pages
- [Go](https://go.dev), which `greet` is written in
```

Keep the first line shorter than 80 characters. What it says the command does should be what `help` says, which has its descriptions from the program and not from the pages.

`man` looks at each line by itself. How it starts, after any spaces, decides what it is:

| Line starts with | What it is |
|---|---|
| `#` and a space | The title, which is the first line of the page: the name of the command, a dash with a space on each side, and what the command does |
| `##` or `###`, and a space | A heading, or a smaller one |
| `-` or `*`, and a space | An item of a list |
| a number, a full stop and a space | An item with that number |
| `>` | A note, printed with a line at its left |
| `\|` | A row of a table; the first one is the header, with a row such as `\|---\|---\|` under it |
| three backticks | The start or the end of an example, in which everything stays as it is |
| nothing | The end of what came before |
| anything else | More of the paragraph, item or note before it, or a new paragraph. After a row of a table it is another row, so leave a blank line after a table |

An item, a note or a cell of a table holds one paragraph, and nothing else. A list inside a list is printed as one list.

In the text, these have a meaning:

| Written | Printed |
|---|---|
| `**bold**`, `*italic*`, `` `code` `` | The word, like the rest of the text |
| `[the editor](help:vi)` | the editor (man vi) |
| `[Go](https://go.dev)` | Go (https://go.dev) |
| `\*` | The punctuation mark after the backslash, as it is |

`_` works like `*`, `<https://go.dev>` prints the address, and `&lt;` the character that it stands for in HTML. If the text of a link is the name of the page, nothing comes after it.

Put commands, file names and anything with `*`, `_`, `<`, `&` or a backslash in it between backticks. What is there is printed as it is, with two exceptions: a tab becomes a space, and in a table a `|` needs a backslash before it there too.

`man` does not report a mistake in a page. What it does not know, such as the tags of HTML, it prints as it stands.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All pages were shown |
| 1 | There was no page for a name, or a file could not be read, and only the other pages were shown; or the output could not be written |
| 2 | The options were wrong, or there was no name |
| 130 | `man` was interrupted |
