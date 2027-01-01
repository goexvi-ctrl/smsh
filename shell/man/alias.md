# alias - define or list short names for commands

`alias` makes a name short for a text. Where a command could start, smsh replaces the name by the text.

```
alias [-p] [name[=text] ...]
```

Without a name, `alias` lists all of them, sorted. A name without a `=` prints that one.

## Options

| Option | What it does |
|---|---|
| `-p` | Prints each alias as the command that defines it, such as `alias ll='ls -l'`, and not as `ll='ls -l'` |

## Examples

```
alias ll='ls -l'
alias ..='cd ..' dirs='find . -type d | sort'
```

To have them always at the prompt, put them into `.smshrc` in your home directory. Scripts and `smsh -c` do not read that file.

## How an Alias Is Used

- It works from the next line on, and not in the rest of its own line. The lines of a function, or of a statement such as `if`, count as one.
- A function keeps the aliases of the time when it was defined.
- What is in `$( )`, or given to `eval`, is read only when it runs, with the aliases that there are then. This is so in a function too.
- In its own text the name stands for itself, so `alias ls='ls -F'` works.
- With any part of the name quoted, as in `\ls`, it is the command and not the alias.
- If the text ends with a blank, the word after the alias can be an alias too.
- A file run with the command `.` sees your aliases. A script run by its name, or with `sh`, does not, and can have its own.
- smsh checks a whole script before it runs any of it, so the script has to make sense without its aliases. After `alias loop='for i in 1 2; do'`, a `done` is an error there, though not at the prompt.

An alias has no arguments of its own: what follows it on the line stays there. For anything that needs `$1`, write a function.

A name can have most signs in it, but not `/`, `=`, `$`, a backslash, quotation marks, or those that end a word, such as `;` and `|`. It cannot start with `#`, and a word of the language such as `if` cannot be an alias.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | There was no alias with a name, or a name cannot be one; the others were defined or printed |
| 2 | The options were wrong |

## See Also

- [unalias](help:unalias), which removes an alias
- [type](help:type), which says whether a name is one
