# getopts - parse positional parameters as options

`getopts` reads the options of a script, one each time it is called.

```
getopts letters name [argument ...]
```

`letters` are the options that the script has. A colon after a letter says that the option has a value: `vo:` is for `-v` and `-o value`. Each call puts the letter of the next option into the variable called `name`, and the status is 1 when there are no more. So `getopts` belongs into a `while`.

It reads `$1`, `$2` and the rest, or the arguments after the name if there are any. The options end at the first argument that does not start with a `-`, at a `-` alone, or after `--`. `-ab` is the same as `-a -b`, and `-oout` the same as `-o out`.

## Variables

| Variable | Value |
|---|---|
| `OPTARG` | The value of the option, if it has one |
| `OPTIND` | The number of the next argument to read, which is 1 at first |

To read other arguments from the start, set `OPTIND=1` before.

## Errors

For an option that is not among the letters, or has no value although it needs one, `getopts` prints a message and puts a `?` into the variable.

If the letters start with a colon, as in `:vo:`, it prints nothing. `OPTARG` is then the letter, and the variable has a `?` for an unknown option and a `:` for a missing value.

## Examples

```
set -- -v -o out.txt file1 file2
while getopts vo: opt; do
    case $opt in
    v) echo "verbose" ;;
    o) echo "output to $OPTARG" ;;
    *) echo "usage: [-v] [-o file] file ..." >&2; exit 2 ;;
    esac
done
shift $((OPTIND - 1))
echo "files: $*"
```

prints

```
verbose
output to out.txt
files: file1 file2
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | There was an option, also if it was a wrong one |
| 1 | There are no more, or `letters` or `name` is missing |

## See Also

- [shift](help:shift), which drops what was read
