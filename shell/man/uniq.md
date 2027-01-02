# uniq - filter adjacent duplicate lines

`uniq` reads the named files, or standard input if no files are named, and writes the lines to standard output, with each run of identical lines reduced to one.

```
uniq [-cdu] [file ...]
```

A file named `-` is standard input. Only adjacent duplicates are detected, so the input is usually sorted first.

## Options

| Option | What it does |
|---|---|
| `-c` | Prefixes each line with the number of times it occurred |
| `-d` | Prints only lines that are repeated, once each |
| `-u` | Prints only lines that are not repeated |

The options `-f`, `-i` and `-s` are not supported.

> Unlike in other systems, a second file name is another input file, not the output file.

## Examples

```
sort names.txt | uniq
sort names.txt | uniq -d
```

Count identical lines, most frequent first:

```
sort names.txt | uniq -c | sort -rn
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | A file could not be read. The others are still processed |
| 2 | An option was invalid |

## See Also

- [sort](help:sort), which also removes duplicates with `-u`
