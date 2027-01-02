# alias - define or list aliases for commands

`alias` creates a command that is short for another command and its options, or for several commands. When the name is used as a command, smsh replaces it with its definition. Arguments follow the definition: after `alias ll='ls -l'`, `ll docs` runs `ls -l docs`.

```
alias [-p] [name[=definition] ...]
```

Without arguments, `alias` lists all aliases, sorted by name. For a name without `=definition`, it prints that alias.

## Options

| Option | What it does |
|---|---|
| `-p` | Prints each alias in the form `alias ll='ls -l'`, instead of `ll='ls -l'` |

## Examples

```
alias ll='ls -l'
alias ..='cd ..' dirs='find . -type d | sort'
```

To define aliases for every interactive shell, put them into `.smshrc` in the home directory. Scripts and `smsh -c` do not read that file.

## Alias Expansion

- An alias takes effect on the line after its definition. A function definition or a compound command such as `if` counts as one line.
- Aliases in a function are expanded when the function is defined.
- Aliases in `$( )` and in the arguments of `eval` are expanded when the command runs.
- An alias is not expanded within its own definition, so `alias ls='ls -F'` works.
- Quoting any part of the name prevents expansion, as in `\ls`.
- If the definition ends with a blank, the word after the alias is also checked for an alias.
- A file run with `.` or `source` uses the aliases of the current shell. A script run by name or with `sh` starts without any.
- A script must be syntactically valid before its aliases are expanded. After `alias loop='for i in 1 2; do'`, the matching `done` is a syntax error in a script, but not at the prompt.

An alias cannot use its arguments anywhere but at the end. Use a [function](help:function) for that.

A name cannot contain blanks, quotation marks, backquotes, `/`, `=`, `$`, a backslash, or an operator such as `;` or `|`. It cannot start with `#` or be a reserved word such as `if`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name is not defined or is invalid. The other names are still processed |
| 2 | An option was invalid |

## See Also

- [unalias](help:unalias), which removes aliases
- [function](help:function), which defines a function
- [type](help:type), which shows how a name is interpreted
