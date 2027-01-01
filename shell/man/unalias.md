# unalias - remove aliases

`unalias` removes the aliases with these names.

```
unalias name ...
unalias -a
```

## Options

| Option | What it does |
|---|---|
| `-a` | Removes all aliases |

An alias is gone from the next line on. A function that was defined with it keeps it, except in `$( )`.

To get past an alias only once, quote a part of the name, as in `\ls`.

## Examples

```
unalias ll
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | They are removed |
| 1 | There was no alias with one of the names; the others are removed |
| 2 | The options were wrong, or there was neither a name nor `-a` |

## See Also

- [alias](help:alias), which defines and lists them
