# unalias - remove aliases

`unalias` removes the named aliases.

```
unalias name ...
unalias -a
```

The removal takes effect on the next line. Functions that were defined with the alias are not changed.

To bypass an alias once without removing it, quote part of the name, as in `\ls`.

## Options

| Option | What it does |
|---|---|
| `-a` | Removes all aliases |

## Examples

```
unalias ll
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name is not an alias. The others are still removed |
| 2 | An option was invalid, or there was neither a name nor `-a` |

## See Also

- [alias](help:alias), which defines and lists aliases
