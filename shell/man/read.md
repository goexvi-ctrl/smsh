# read - read a line into variables

`read` reads one line from standard input, splits it into words, and assigns the words to variables.

```
read [-r] [-p prompt] [name ...]
```

Each variable gets one word, and the last variable gets the rest of the line. Variables without a word are set to the empty string. Without a name, the whole line is assigned to `REPLY`.

The line is split at the characters in the variable `IFS`, which are a space, a tab, and a newline by default. Blanks in `IFS` are also removed from the start and end of the line.

Without `-r`, a backslash removes the special meaning of the next character, and a backslash at the end of the line continues the line.

## Options

| Option | What it does |
|---|---|
| `-r` | Treats backslashes as ordinary characters. Recommended for most uses |
| `-p prompt` | Prints a prompt to standard error before reading |

The options `-n`, `-s` and `-t` of other shells are not supported.

## Examples

Prompt for a value:

```
read -r -p 'Your name: ' name
echo "Hello, $name."
```

Read a file line by line, preserving leading and trailing blanks:

```
while IFS= read -r line; do
    echo "<$line>"
done <notes.txt
```

Split a line at a different character:

```
echo 'ann:31:Rome' | IFS=: read -r name age city
echo "$name is in $city"
```

The last command of a pipeline runs in the current shell, so the variables remain set.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | A line was read, even if it has no trailing newline |
| 1 | The input ended or could not be read, or a name is invalid |
| 2 | An option was invalid |
| 130 | Interrupted by `^C` |

In a script that is itself read from standard input, as in `sh <script`, `read` has no input and fails.

## See Also

- [getopts](help:getopts), which parses the options of a script
