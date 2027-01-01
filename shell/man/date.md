# date - print the date and time

`date` prints the date and time.

```
date [-u] [+format]
```

Without a format, that looks like `Fri Jan  1 13:50:28 CST 2027`. `date` cannot set the clock, or print another time than now.

## Options

| Option | What it does |
|---|---|
| `-u` | Prints the time in UTC, instead of that of your time zone |

Your time zone is the one that smsh was started with. Setting `TZ` in smsh does not change it, so `TZ=Asia/Tokyo date` prints your own time.

## Format

In the format, these are replaced, and everything else is printed as it is. Quote a format that has blanks, as `date` ignores what follows the format, even `-u`.

| Written | Printed |
|---|---|
| `%Y`, `%y` | The year, with four digits or two |
| `%m`, `%d` | The month and the day, as 01 to 12 and 01 to 31 |
| `%e` | The day, with a space and no zero before a single digit |
| `%H`, `%M`, `%S` | The hour, minute and second, with two digits |
| `%A`, `%a` | The day of the week, such as Friday or Fri |
| `%B`, `%b`, `%h` | The month, such as January or Jan; `%h` is the same as `%b` |
| `%F` | The date as `%Y-%m-%d` |
| `%D` | The date as `%m/%d/%y` |
| `%T` | The time as `%H:%M:%S` |
| `%Z` | The time zone |
| `%j` | The day of the year, as 001 to 366 |
| `%s` | The seconds since the start of 1970 in UTC |
| `%N` | The nanoseconds |
| `%n`, `%t`, `%%` | A new line, a tab, a `%` |

The names of days and months are always English.

## Examples

```
date
date +%F
date '+%A, %H:%M'
```

Put the date into the name of a file:

```
cp notes.txt "notes-$(date +%Y%m%d).txt"
```

Measure how long something takes, in seconds:

```
start=$(date +%s)
sleep 2
echo "$(($(date +%s) - start)) seconds"
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The time was printed |
| 1 | The argument does not start with a `+`, or the output could not be written |
| 2 | The options were wrong |
