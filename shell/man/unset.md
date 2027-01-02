# unset - unset variables or functions

`unset` removes variables and functions.

```
unset [-fv] name ...
```

Without an option, `unset` removes both the variable and the function with each name. To remove an alias, use `unalias`.

## Options

| Option | What it does |
|---|---|
| `-v` | Removes only variables |
| `-f` | Removes only functions. `-f` overrides `-v` |

## Examples

```
unset name
unset -f greet
```

Test whether a variable is unset, as opposed to empty:

```
unset x
echo "${x-it is not set}"
```

## Exit Status

The exit status is 0, even if a name does not exist, or 2 if an option was invalid.

## See Also

- [export](help:export), which exports variables
- [local](help:local), which declares variables that exist only in a function
