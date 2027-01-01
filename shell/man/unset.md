# unset - unset variables or functions

`unset` removes variables and functions.

```
unset [-fv] name ...
```

Without an option, `unset` removes both the variable and the function with each name.

## Options

| Option | What it does |
|---|---|
| `-v` | Removes only variables |
| `-f` | Removes only functions; with both options, `-f` counts |

A variable that is removed is not exported any more either.

To remove an alias, use `unalias`.

## Examples

```
unset name
unset -f greet
```

Tell an unset variable from an empty one:

```
unset x
echo "${x-it is not set}"
```

## Exit Status

It is 0, also if there was nothing with a name, and 2 if the options were wrong.

## See Also

- [export](help:export), which passes a variable on
- [local](help:local), for variables that are gone at the end of a function
