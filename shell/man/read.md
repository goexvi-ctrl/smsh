# read - read a line into variables

`read` reads a line from standard input, and splits it among variables.

```
read [-r] [-p prompt] [name ...]
```

The first variable gets the first word, the second the next, and the last one all that is left. Variables for which there are no words become empty. Without a name, the whole line goes into `REPLY`.

Words are separated by the characters in the variable `IFS`, which are a space, a tab and a new line unless you set it. Blanks at the start and the end of the line are dropped, if they are in `IFS`.

Without `-r`, a backslash at the end of the line joins the next line to it, and other backslashes are removed. The character after a backslash is taken as it is, so a blank there does not separate words.

## Options

| Option | What it does |
|---|---|
| `-r` | Leaves backslashes as they are. Use it always, unless you want what is described above |
| `-p prompt` | Prints this before it reads, to standard error |

There is no `-s` to hide what is typed, and no `-n` or `-t` to stop after some characters or seconds.

## Examples

Ask for something:

```
read -r -p 'Your name: ' name
echo "Hello, $name."
```

Go through a file line by line:

```
while IFS= read -r line; do
    echo "<$line>"
done <notes.txt
```

`IFS=` keeps the blanks at the start and the end of each line.

Split at another character:

```
echo 'ann:31:Rome' | IFS=: read -r name age city
echo "$name is in $city"
```

The last command of a pipe runs in the shell itself, so the variables are still set after it.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | A line was read; the last one may lack its new line |
| 1 | The input has ended, or could not be read, or a name is not valid |
| 2 | The options were wrong |
| 130 | `^C` ended it |

In a script that comes from standard input, as in `sh <script`, the commands have no input, and `read` fails.

## See Also

- [getopts](help:getopts), which reads the options of a script
