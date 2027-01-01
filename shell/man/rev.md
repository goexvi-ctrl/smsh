# rev - reverse the characters of each line

`rev` prints each line backwards.

```
rev [file ...]
```

Without a file, or for a file named `-`, `rev` reads standard input. The lines stay in their order.

## Examples

```
echo stressed | rev
```

prints `desserts`.

Print the last field of each line, which `cut` can count only from the front:

```
rev paths.txt | cut -d / -f 1 | rev
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were printed; or the output could not be written |
| 2 | There was an option; `rev` has none |
