# uniq - filter adjacent duplicate lines

`uniq` prints one of several equal lines that follow each other.

```
uniq [-cdu] [file ...]
```

Without a file, or for a file named `-`, `uniq` reads standard input. Equal lines that are not next to each other all stay, so mostly the input is sorted first.

## Options

| Option | What it does |
|---|---|
| `-c` | Prints before each line how many times it was there |
| `-d` | Prints only lines that were there several times, each once |
| `-u` | Prints only lines that were there once |

`-d` and `-u` together print nothing. There is no `-i` to ignore case, and no `-f` or `-s` to skip the start of each line.

> All names are files to read. In other systems, the second is the file to write; here, redirect the output, as in `uniq names.txt >once.txt`.

## Examples

```
sort names.txt | uniq
sort names.txt | uniq -d
```

Count equal lines, and print the most frequent first:

```
sort names.txt | uniq -c | sort -rn
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | A file could not be read, and the others were |
| 2 | The options were wrong |

## See Also

- [sort](help:sort), of which `sort -u` prints each line once too
