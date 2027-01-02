# local - declare function-local variables

`local` declares variables that are local to a function. When the function returns, each variable regains its previous value.

```
local name[=value] ...
typeset name[=value] ...
```

`typeset` is the same command. Its error messages also begin with `local`.

A variable without a value is set to the empty string. Local variables are also visible to the functions that the function calls.

Unlike in ksh, `typeset` cannot be used outside a function, and its options, such as `-i` and `-r`, are ignored.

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

All arguments are expanded before any variable is set. In `local a=1 b=$a`, `b` gets the previous value of `a`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The command was used outside a function, or a name is invalid. The names after an invalid one are not declared |

`local x=$(cmd)` returns the status of `local`, not that of `cmd`. To test the status of `cmd`, declare the variable first:

```
local x
x=$(cmd) || return
```

## See Also

- [function](help:function), which defines a function
- [return](help:return), which returns from a function
