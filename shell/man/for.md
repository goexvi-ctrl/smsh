# for - run commands once for each word

`for` runs a list of commands once for each word in a list, with a variable set to the word.

```
for name [in word ...]
do commands
done
```

The words are expanded once, before the first iteration. They can contain variables, file name patterns, and command substitutions. Without `in`, the words are the positional parameters, as with `in "$@"`. After the loop, the variable keeps its last value.

`for`, `do` and `done` are reserved words and not builtin commands, so `help` does not list them. `do` and `done` also delimit the body of `while` and `until`. They are recognized only as the first word of a command, and therefore usually follow a semicolon or a newline.

A redirection or a pipe after the `done` applies to the whole loop.

> A pattern that matches no file is not replaced. If there are no such files, `for f in *.txt` runs the commands once, with `f` set to `*.txt`.

The arithmetic form of ksh, `for ((i = 0; i < 3; i++))`, is not supported. Use [seq](help:seq).

## Examples

Rename files:

```
for f in *.txt; do
    mv "$f" "${f%.txt}.md"
done
```

Quote the variable, as file names can contain blanks.

Count:

```
for i in $(seq 3); do echo "$i squared is $((i * i))"; done
```

Process the arguments of a function:

```
lines() { for arg; do echo "$arg"; done; }
lines "one two" three
```

## Exit Status

The exit status is that of the last command that ran, or 0 if none ran.

## See Also

- [while](help:while), which repeats commands while a condition is true
- [break](help:break), which terminates a loop
- [continue](help:continue), which starts the next iteration
