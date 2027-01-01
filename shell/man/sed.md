# sed - edit lines by a script

`sed` reads lines, changes them as a script says, and prints them. It does not change the files.

```
sed [-Enr] script [file ...]
sed [-Enr] -e script ... [file ...]
```

Without a file, or for a file named `-`, `sed` reads standard input. Several files count as one text. Put the script in single quotation marks.

`sed` runs the script on each line, and then prints the line.

## Options

| Option | What it does |
|---|---|
| `-n` | Prints only what the commands `p` and `=` print, and the flag `p` of `s`. A script that begins with `#n` does the same |
| `-e script` | Adds to the script. It can be given several times, each of them as a line of the script |
| `-E`, `-r` | Takes `(`, `)`, `{`, `}`, `+`, `?` and the bar in patterns as special signs, as `grep` does |

There is no `-i` to change a file in place, and no `-f` to read the script from a file. The last example shows how to change a file.

## Commands

| Command | What it does |
|---|---|
| `s/pat/text/flags` | Replaces what matches the pattern by the text |
| `y/abc/xyz/` | Replaces each `a` by `x`, each `b` by `y`, and each `c` by `z` |
| `d` | Drops the line, and goes on to the next |
| `p` | Prints the line |
| `=` | Prints the number of the line |
| `q` | Prints the line, and stops |
| `{ ... }` | Groups commands, which share the address before the `{` |
| `#` | Begins a comment, up to the end of the line. Put a space after it: a script that begins with `#n` prints nothing by itself |

Commands are separated by a semicolon or a new line. There are no others: the commands `a`, `c`, `i`, `h`, `g` and `n` of other systems, for instance, give an error.

After the `s`, the flags are `g` to replace all matches in the line and not only the first, a number to replace the match with that number (with `g`, all from that one on), `i` or `I` to ignore case, and `p` to print the line if anything was replaced. Instead of the `/`, any other character can stand between the parts, as in `s,/usr,/opt,`.

In the text, `&` is what was matched, and `\1` to `\9` are the groups in parentheses. `\n` is a new line and `\t` a tab. `\&` is an `&`.

## Addresses

A command works on every line, unless there is an address before it:

| Address | The lines |
|---|---|
| `3` | The third line |
| `$` | The last line |
| `/pattern/` | The lines that match; `/pattern/I` ignores case |
| `3,10` | From the third to the tenth |
| `/begin/,/end/` | From each line that matches the first, up to the next that matches the second, or to the last line if none does |
| `3,10!` | All the other lines |

An address of a pattern can also have another character than `/` around it, with a backslash before the first: `\,/usr,d` drops the lines with `/usr`.

## Patterns

The signs `^`, `$`, `[a-z]`, `x*` and the full stop mean what they do in [grep](help:grep#patterns), but a backslash in brackets is an ordinary character. Groups, `+` and the others need a backslash, unless there is `-E`:

| Without `-E` | With `-E` |
|---|---|
| `\(ab\)` | `(ab)` |
| `a\+`, `a\?` | `a+`, `a?` |
| `a\{2\}` | `a{2}` |
| `a\\|b` | `a\|b` |

In each form, the signs of the other stand for themselves. An empty pattern stands for the last one that was used. `\n`, `\t` and `\r` are a new line, a tab and a carriage return. Signs such as `\w` and `\b`, and `\1` within a pattern, give an error.

## Examples

```
sed 's/colour/color/g' notes.txt
sed -n '11,15p' notes.txt
sed '/^#/d; /^$/d' settings.conf
sed 's/ *$//' notes.txt
```

Exchange two words:

```
echo 'Smith, Ann' | sed -E 's/(.*), (.*)/\2 \1/'
```

prints `Ann Smith`.

Change a file:

```
sed 's/old/new/' list.txt >tmp && mv tmp list.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | The options or the script were wrong, or a file could not be read; then `sed` goes on with the other files |

## See Also

- [tr](help:tr), which replaces single characters
