# pwd - print the working directory

`pwd` prints the absolute name of the current directory.

```
pwd [-LP]
```

## Options

| Option | What it does |
|---|---|
| `-P` | Prints the name without symbolic links |
| `-L` | Prints the name with the links that `cd` went through. This is what `pwd` does without an option; if both are given, `-P` counts |

The variable `PWD` has the same name as `pwd` prints without an option.

## Examples

```
pwd
pwd -P
here=$(pwd)
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The name was printed |
| 1 | The name could not be found out |
| 2 | The options were wrong |

## See Also

- [cd](help:cd), which changes the directory
