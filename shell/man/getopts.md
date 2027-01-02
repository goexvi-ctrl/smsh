# getopts - parse positional parameters as options

`getopts` parses the options of a script or function, one on each call, and stores the option letter in a variable. It returns false when there are no more options, so it is normally the condition of a `while` loop.

```
getopts letters name [argument ...]
```

`letters` lists the valid options. A colon after a letter means that the option requires a value: `vo:` accepts `-v` and `-o value`. `name` is the variable that receives the option letter.

`getopts` parses the positional parameters, or the arguments after `name` if there are any. Options can be combined, as in `-ab`, and a value can directly follow its option, as in `-oout`. Parsing stops at the first argument that is not an option, or after `--`.

## Variables

| Variable | Value |
|---|---|
| `OPTARG` | The value of the current option |
| `OPTIND` | The index of the next argument to parse, initially 1 |

Set `OPTIND=1` before parsing another list of arguments.

## Errors

If an option is unknown or lacks its value, `getopts` prints an error message and sets the variable to `?`.

If `letters` starts with a colon, as in `:vo:`, no message is printed. The variable is then set to `?` for an unknown option or to `:` for a missing value, and `OPTARG` to the option letter.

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
| 0 | An option was found, valid or not |
| 1 | There are no more options, or `letters` or `name` is missing |

## See Also

- [shift](help:shift), which removes the parsed options
