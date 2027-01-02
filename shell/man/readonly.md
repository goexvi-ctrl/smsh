# readonly - mark variables read-only (accepted, not enforced)

`readonly` is accepted for compatibility with other shells, but does not make a variable read-only. It is the same as [export](help:export).

```
readonly name[=value] ...
```

> A variable declared with `readonly` can still be changed and removed.

Error messages begin with `export`.

## Examples

```
readonly limit=10
limit=20
echo $limit
```

prints 20. Other shells report an error.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A name is invalid |
| 2 | An option was invalid |
