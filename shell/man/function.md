# function - define a function

`function` defines a function: a named list of commands that is called like a command.

```
function name { commands; }
name() { commands; }
```

Both forms are equivalent. The second is more portable.

A function runs in the current shell, so changes to variables and the current directory persist after the call. Use [local](help:local) to declare variables that are local to the function.

In the function, the positional parameters `$1`, `$2`, `$#` and `$@` are its arguments. `$0` is not changed.

A name consists of letters, digits, and underscores, and does not start with a digit. Defining a function again replaces it. A function takes precedence over a builtin command of the same name, which is still available as `command name`. `unset -f name` removes a function.

The braces are reserved words: the `{` must be followed by a blank, and the `}` usually follows a semicolon or a newline. If the body of the second form is in parentheses instead, as in `name() ( cd /tmp; ls )`, the function runs in a subshell. `function` is a reserved word too and not a builtin command, so `help` does not list it.

Functions are not exported to scripts run with `sh`. To define functions for every interactive shell, put them into `.smshrc` in the home directory. To share them between scripts, put them into a file and read it with [source](help:source).

## Examples

```
mkcd() { mkdir -p "$1" && cd "$1"; }
mkcd work/new
```

Replace a command, and call the original:

```
ls() { command ls -F "$@"; }
```

## Exit Status

The definition returns 0. A call returns the status given to `return`, or that of the last command that ran.

## See Also

- [return](help:return), which returns from a function
- [local](help:local), which declares local variables
- [alias](help:alias), which defines a command without parameters
