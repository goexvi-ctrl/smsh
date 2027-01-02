# date - print the date and time

`date` prints the current date and time.

```
date [-u] [+format]
```

The default format looks like `Fri Jan  1 13:50:28 CST 2027`. `date` cannot set the clock or print another time than the current one.

## Options

| Option | What it does |
|---|---|
| `-u` | Prints the time in UTC, instead of local time |

Local time is that of the time zone in which smsh was started. Changing the variable `TZ` has no effect.

## Format

These conversions are replaced, and all other characters are printed unchanged. Quote a format that contains blanks: arguments after the format are ignored, including `-u`.

| Conversion | Replaced by |
|---|---|
| `%Y`, `%y` | The year, with four digits or two |
| `%m`, `%d` | The month (01 to 12) and the day of the month (01 to 31) |
| `%e` | The day of the month, padded with a space |
| `%H`, `%M`, `%S` | The hour (00 to 23), minute, and second |
| `%A`, `%a` | The name of the weekday, in full or abbreviated |
| `%B`, `%b`, `%h` | The name of the month, in full, or abbreviated for `%b` and `%h` |
| `%F` | The date as `%Y-%m-%d` |
| `%D` | The date as `%m/%d/%y` |
| `%T` | The time as `%H:%M:%S` |
| `%Z` | The abbreviation of the time zone |
| `%j` | The day of the year (001 to 366) |
| `%s` | The number of seconds since 1970-01-01 00:00 UTC |
| `%N` | The nanoseconds |
| `%n`, `%t`, `%%` | A newline, a tab, a percent sign |

Names are always in English.

## Examples

```
date
date +%F
date '+%A, %H:%M'
```

Include the date in a file name:

```
cp notes.txt "notes-$(date +%Y%m%d).txt"
```

Measure the run time of a command in seconds:

```
start=$(date +%s)
sleep 2
echo "$(($(date +%s) - start)) seconds"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The argument does not start with `+`, or the output could not be written |
| 2 | An option was invalid |
