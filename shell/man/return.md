# return - return from a function or sourced script

`return` terminates a function, or a file run with `.` or `source`, and returns an exit status to its caller.

```
return [status]
```

The default status is that of the last command. It is also used if the argument is not a number. A status outside 0 to 255 is reduced to its low 8 bits.

In a script run by name, `return` terminates the script, as `exit` does. In a subshell, it terminates only the subshell.

Outside a function, in a script run with `sh` or at the prompt, `return` is an error: it terminates the script or the command line with a message such as `sh: return 3`, and its status is ignored. Use `exit` instead.

To return a string, print it in the function and call the function in `$( )`.

## Examples

```
has_milk() {
    [ -f list ] || return 2
    grep -q milk list
}
if has_milk; then echo yes; fi
```

## Exit Status

The caller finds the status in `$?`.

## See Also

- [exit](help:exit), which terminates the shell or script
- [function](help:function), which defines a function
- [local](help:local), which declares local variables
