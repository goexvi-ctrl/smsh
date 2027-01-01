# readonly - mark variables read-only (accepted, not enforced)

`readonly` exists so that scripts for other shells run. In smsh it does the same as `export`: it sets the variable, and passes it on to scripts run with `sh`.

```
readonly name[=value] ...
```

> A variable marked with `readonly` can still be changed and removed.

Error messages begin with `export`, and `readonly` alone lists the exported variables.

## Examples

```
readonly limit=10
limit=20
echo $limit
```

prints 20, where other shells report an error.

## Exit Status

It is that of [export](help:export): 0, or 1 if a name is not valid, or 2 if the options were wrong.
