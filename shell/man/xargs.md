# xargs - run a command with arguments from standard input

`xargs` reads words from standard input, and runs a command with them as further arguments.

```
xargs [-0rt] [-n number] [command [argument ...]]
xargs [-0rt] -I text command [argument ...]
```

Words are separated by blanks and new lines. Single or double quotation marks, or a backslash, keep blanks in a word. Without a command, `xargs` runs `echo`. If there are no words, it runs nothing.

If there are very many words, `xargs` runs the command several times, with a part of them each.

## Options

| Option | What it does |
|---|---|
| `-0` | Separates the words only at null characters, for names with blanks from `find -print0` |
| `-n number` | Gives the command at most this many of the words at a time |
| `-I text` | Runs the command once for each line, and puts the line in the place of this text in its arguments. Blanks before the line are dropped. `-n` has no effect then |
| `-t` | Prints each command before it runs, to standard error |
| `-r` | Changes nothing, as no words mean no run in any case |

Quotation marks and backslashes are special with `-I` too, so a name such as `it's.txt` is an error. With `-0`, nothing is special, and `-I` takes what is between null characters in place of a line.

There is no `-P`. The commands run one after another.

## Examples

Remove all files that `find` finds, whatever their names:

```
find . -name '*.tmp' -print0 | xargs -0 rm -f
```

Count the lines in all Go files:

```
find . -name '*.go' -print0 | xargs -0 wc -l
```

Copy each file, whatever its name:

```
find . -name '*.txt' -print0 | xargs -0 -I {} cp {} {}.bak
```

Run several commands for each word:

```
seq 3 | xargs -n 1 sh -c 'echo "number $1"; date' sh
```

## The Command

It is a builtin command or a script along `PATH`. A function or an alias is not found. It runs as in `( )`, so a `cd` or a variable that it sets has no effect after it. It has no input of its own, as `xargs` reads that.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The command succeeded each time |
| 1 | The options were wrong, or the input could not be read or has a quotation mark without an end |
| 123 | The command failed at least once. If its status was 255, `xargs` stopped there |
| 126 | There is a file with the name of the command, but it is not a script |
| 127 | There is no such command |

## See Also

- [find](help:find), which finds the files
