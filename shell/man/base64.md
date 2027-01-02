# base64 - encode or decode base64

`base64` encodes binary data as plain ASCII text, or decodes such text into the original data. It reads the named file, or standard input if no file is named, and writes the result to standard output.

```
base64 [-dD] [-w columns] [file]
```

A file named `-` is standard input. The encoded text consists of letters, digits, `+`, `/` and `=`, and is a third longer than the data.

## Options

| Option | What it does |
|---|---|
| `-d`, `-D` | Decodes the input. Newlines and blanks in it are ignored |
| `-w columns` | Wraps encoded lines at this width. The default is 0, which writes a single line |

Base64 is an encoding and not encryption: anyone can decode it.

## Examples

```
base64 photo.jpg >photo.txt
base64 -d photo.txt >copy.jpg
```

Encode a string without a trailing newline:

```
printf %s 'ann:secret' | base64
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | The input could not be read or is not valid base64, the output could not be written, or more than one file was named. Data before an invalid character is still written |
| 2 | An option was invalid |
