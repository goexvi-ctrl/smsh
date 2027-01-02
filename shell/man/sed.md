# sed - edit text with a script

`sed` reads the named files, or standard input if no files are named, applies a script of editing commands to each line, and writes the result to standard output. The files are not changed.

```
sed [-Enr] script [file ...]
sed [-Enr] -e script ... [file ...]
```

A file named `-` is standard input. Line numbers continue from one file to the next. Enclose the script in single quotation marks.

## Options

| Option | What it does |
|---|---|
| `-n` | Does not print each line automatically. Only the commands `p` and `=`, and the `p` flag of `s`, print |
| `-e script` | Adds commands to the script. Can be given several times |
| `-E`, `-r` | Uses extended regular expressions |

There is no `-i` to edit a file in place; see the last example. There is no `-f` to read the script from a file.

## Commands

| Command | What it does |
|---|---|
| `s/pattern/replacement/flags` | Replaces the first match of the pattern |
| `y/abc/xyz/` | Replaces each character in the first list with the corresponding one in the second |
| `d` | Deletes the line, and starts the next one |
| `p` | Prints the line |
| `=` | Prints the line number |
| `q` | Quits after the current line, which is printed unless `-n` is given |
| `{ ... }` | Groups commands under one address |
| `#` | Starts a comment, which ends at the newline. Put a space after the `#`: a script that begins with the characters `#n`, even in `#no`, has the effect of `-n` |

Separate commands with a semicolon or a newline. Other commands, such as `a`, `c`, `i`, `h`, `g`, `n`, `w` and labels, are not supported.

These flags can follow an `s` command:

| Flag | What it does |
|---|---|
| `g` | Replaces all matches in the line |
| a number | Replaces only the match with this number; with `g`, that one and all later ones |
| `i`, `I` | Ignores case |
| `p` | Prints the line if a replacement was made |

Any character can be the delimiter instead of the `/`, as in `s,/usr,/opt,`.

In the replacement, `&` is the matched text, `\1` to `\9` are the matched groups, `\n` is a newline, `\t` a tab, and `\&` a literal `&`.

## Addresses

A command without an address applies to every line.

| Address | Lines selected |
|---|---|
| `3` | Line 3 |
| `$` | The last line |
| `/pattern/` | Lines that match the pattern; `/pattern/I` ignores case |
| `3,10` | Lines 3 to 10 |
| `/begin/,/end/` | Each range from a line that matches the first pattern to the next line that matches the second, or to the last line if none does |
| `3,10!` | All lines outside the address |

Another delimiter can enclose a pattern if a backslash precedes it, as in `\,/usr,d`.

## Patterns

Patterns are basic regular expressions, or extended ones with `-E`. `^`, `$`, `.`, `[a-z]` and `*` have the same meaning in both, as described in [grep](help:grep#patterns). The other operators differ:

| Basic | Extended |
|---|---|
| `\(ab\)` | `(ab)` |
| `a\+`, `a\?` | `a+`, `a?` |
| `a\{2\}` | `a{2}` |
| `a\\|b` | `a\|b` |

An empty pattern is the last pattern used. `\n`, `\t` and `\r` match a newline, a tab, and a carriage return. The escapes `\w` and `\b`, and back-references within a pattern, are not supported.

## Examples

```
sed 's/colour/color/g' notes.txt
sed -n '11,15p' notes.txt
sed '/^#/d; /^$/d' settings.conf
sed 's/ *$//' notes.txt
```

Swap two fields:

```
echo 'Smith, Ann' | sed -E 's/(.*), (.*)/\2 \1/'
```

prints `Ann Smith`.

Edit a file in place:

```
sed 's/old/new/' list.txt >tmp && mv tmp list.txt
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | An option or the script was invalid, or a file could not be read. The other files are still processed |

## See Also

- [grep](help:grep), which prints lines that match a pattern
- [tr](help:tr), which replaces single characters
