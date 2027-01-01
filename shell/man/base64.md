# base64 - encode or decode base64

`base64` turns any file into plain text, of letters, digits, `+`, `/` and `=`, which can go where only text can, and back.

```
base64 [-dD] [-w columns] [file]
```

Without a file, or for a file named `-`, `base64` reads standard input. The result is a third longer than the file.

## Options

| Option | What it does |
|---|---|
| `-d`, `-D` | Decodes. New lines and blanks in the input are ignored |
| `-w columns` | Breaks the output into lines of this length. Without it, or with 0, all of it is one line |

Base64 hides nothing: everybody can decode it.

## Examples

```
base64 photo.jpg >photo.txt
base64 -d photo.txt >copy.jpg
```

Encode a few words, without a new line at their end:

```
printf %s 'ann:secret' | base64
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well |
| 1 | The file could not be read, or is not valid base64, of which the part before the error is written; or there was more than one file, or the output could not be written |
| 2 | The options were wrong |
