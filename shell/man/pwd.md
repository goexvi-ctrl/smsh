# pwd - print the working directory

`pwd` prints the absolute path of the current directory.

```
pwd [-LP]
```

## Options

| Option | What it does |
|---|---|
| `-L` | Prints the logical path, which includes the symbolic links that `cd` followed. This is the default, and the value of the variable `PWD` |
| `-P` | Prints the physical path, without symbolic links. `-P` overrides `-L` |

## Examples

```
pwd
pwd -P
dir=$(pwd)
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The path could not be determined |
| 2 | An option was invalid |

## See Also

- [cd](help:cd), which changes the current directory
