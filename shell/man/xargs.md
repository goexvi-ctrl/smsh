# xargs - run a command with arguments from standard input

`xargs` reads words from standard input, and runs a command with the words appended to its arguments.

```
xargs [-0rt] [-n number] [command [argument ...]]
xargs [-0rt] -I string command [argument ...]
```

Words are separated by blanks and newlines. Quotation marks or a backslash preserve blanks within a word. The default command is `echo`. If the input contains no words, the command does not run. If there are too many words for one command, `xargs` runs it several times.

The command is a builtin command or a script in the directories in `PATH`. Functions and aliases are ignored. It runs in a subshell, without standard input.

## Options

| Option | What it does |
|---|---|
| `-0` | Separates words only at null characters, for the output of `find -print0` |
| `-n number` | Passes at most this many words to each command |
| `-I string` | Runs the command once for each input line, and replaces the string in its arguments with the line. Leading blanks are removed, and `-n` is ignored. With `-0`, the input is split at null characters instead of newlines |
| `-t` | Prints each command to standard error before it runs |
| `-r` | Does not run the command if there are no words, which is the default |

Without `-0`, quotation marks and backslashes are special also with `-I`, so a name such as `it's.txt` is an error. Use `-0` for arbitrary file names.

The option `-P` is not supported.

## Examples

Remove the files that `find` prints:

```
find . -name '*.tmp' -print0 | xargs -0 rm -f
```

Count the lines in all Go files:

```
find . -name '*.go' -print0 | xargs -0 wc -l
```

Copy each file:

```
find . -name '*.txt' -print0 | xargs -0 -I {} cp {} {}.bak
```

Run several commands for each word:

```
seq 3 | xargs -n 1 sh -c 'echo "number $1"; date' sh
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | An option was invalid, the input could not be read, or a quotation mark was not closed |
| 123 | A command failed. If its status was 255, `xargs` exited immediately |
| 126 | A file with the name of the command was found, but it is not a script |
| 127 | The command was not found |

## See Also

- [find](help:find), which searches for files
