# local - declare function-local variables

`local` gives a function variables of its own. When the function ends, they have the value again that they had before it.

```
local name[=value] ...
typeset name[=value] ...
```

`typeset` is the same command, under the name that it has in ksh. Error messages begin with `local` for both.

Without a value, the variable is empty at first, whatever value it has outside. Functions that are called from this one see its variables too.

Several values are set from left to right, but the shell expands the whole line first. So in `local a=1 b=$a`, `b` gets the value that `a` had before.

Both names work only in a function. Elsewhere, where the `typeset` of ksh sets a variable of the shell, they fail and set nothing.

## Examples

```
total=10
sum() {
    local total=0 n
    for n in "$@"; do total=$((total + n)); done
    echo $total
}
sum 1 2 3
echo $total
```

prints 6 and then 10.

## Options

There are none. Words that start with a `-`, such as the `-i` and `-r` of ksh, are ignored.

## Exit Status

It is 0, and 1 if the command is not in a function or a name is not valid. Names after one that is not valid are not declared. In `local x=$(cmd)` the status is that of `local`. To see that of the command, declare the variable first:

```
local x
x=$(cmd) || return
```

## See Also

- [return](help:return), which leaves the function
