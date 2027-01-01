# return - return from a function or sourced script

`return` leaves a function, or a file that is run with the command `.` or `source`, and the command after the call is next.

```
return [status]
```

Without a status, that of the last command is passed on. So it is too if the argument is not a number. Of a number that is not from 0 to 255, only the last eight bits count.

In a script run by its name, `return` ends the script, as `exit` does. In one run with `sh`, or at the prompt, outside a function, it does not belong: the script, or the line you typed, ends with a message such as "sh: return 3". Its status is that of the command before `return`, and not the number.

In `( )`, `$( )` or a part of a pipe that is not the last, `return` ends only that part, with the status given.

To give back a text, print it in the function and call that in `$( )`.

## Examples

```
has_milk() {
    [ -f list ] || return 2
    grep -q milk list
}
if has_milk; then echo yes; fi
```

## Exit Status

The status of the function or the file is the one given. Its caller finds it in `$?`.

## See Also

- [exit](help:exit), which ends the whole script
- [local](help:local), for the variables of a function
