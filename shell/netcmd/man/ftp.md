# ftp - transfer files to and from an FTP server

`ftp` connects to a server, asks for your name and password, and then reads commands that list, get and send files.

```
ftp [-ainpvV] [-P port] [[user@]host [port]]
ftp [-av] [-P port] [-o file] ftp://host/path/file
```

The second form gets one file and ends.

> FTP encrypts nothing, not even the password. `ftp` cannot use the encrypted protocols FTPS and SFTP.

## Options

| Option | What it does |
|---|---|
| `-a` | Logs in as `anonymous` |
| `-i` | Does not ask about each file of `mget`, `mput` and `mdelete` |
| `-n` | Does not log in by itself. The command `user` does it |
| `-v` | Prints what the server says. On a terminal `ftp` does this in any case, but not with a URL |
| `-V` | Does not print it |
| `-P port` | Connects to this port, instead of 21 |
| `-o file` | Writes what a URL names to this file, or with `-o -` to standard output |
| `-p` | Changes nothing, as transfers are always passive |

## Commands

The start of a name is enough, if no other command has the same. Names with blanks need double quotes, as in `get "a b.txt"`.

| Command | What it does |
|---|---|
| `open host [port]` | Connects to a server |
| `user name [password]` | Logs in |
| `close` | Ends the connection |
| `quit`, `bye`, `exit` | Ends `ftp` |
| `ls [name [file]]`, `dir` | Lists a directory, or writes the list to a file here |
| `nlist [name [file]]` | Lists only the names |
| `cd directory`, `cdup` | Changes the directory on the server, or goes to the one above |
| `pwd` | Prints the directory on the server |
| `lcd [directory]`, `lpwd` | Changes or prints the directory here, for `ftp` only and not for the shell. `lcd` alone goes to your home directory |
| `get name [file]` | Gets a file; with `-` as the file, prints it |
| `reget name [file]` | Gets the rest of a file of which there is a part, but not after `ascii` |
| `put file [name]` | Sends a file |
| `append file [name]` | Adds a file to one on the server |
| `mget name ...`, `mput file ...` | Gets or sends several files. The names can be patterns such as `*.txt` |
| `mdelete name ...` | Deletes several files on the server |
| `delete name`, `rename old new` | Deletes or renames a file there |
| `mkdir directory`, `rmdir directory` | Creates or removes a directory there |
| `size name`, `modtime name` | Prints the size of a file there, or its time in UTC, such as `20270131120000` |
| `binary`, `ascii` | Transfers files as they are, which `ftp` does at first, or as text, with the ends of lines changed |
| `prompt` | Turns the questions of `mget`, `mput` and `mdelete` on or off. In a script there are none |
| `verbose` | Turns on or off what the server says |
| `status` | Prints the settings |
| `quote command ...` | Sends a command of the protocol |
| `help [command]` | Lists the commands, or says what one does |

`^C` ends `ftp`, and not only a transfer.

## Examples

```
ftp ftp.example.com
ftp -a ftp.example.com
ftp ftp://ftp.example.com/pub/notes.txt
```

After the first, you could type

```
ls
cd docs
get notes.txt
put report.pdf
bye
```

Send a file from a script:

```
ftp -n ftp.example.com <<END
user ann secret
put report.pdf
END
```

If a command in a script fails, `ftp` still carries out those after it.

## Logging In

If the file `.netrc` in your home directory has the host, `ftp` takes the name and the password from there, and does not ask. This is such a line:

```
machine ftp.example.com login ann password secret
```

In a script without `-n`, `-a` and a line in `.netrc`, the first line of the input is the name, and the second the password. With `user@host`, the first line is the password.

With a URL, `ftp` asks nothing. The name and the password can both be in it, as in `ftp://ann:secret@host/file`. If they are not, `ftp` takes them from `.netrc`, or else logs in as `anonymous`.

The path of a URL starts in the directory where you are after the login. For one that starts at `/`, write two: `ftp://host//pub/file`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All went well, or the commands were typed on a terminal |
| 1 | A command from a file or a pipe failed, or the file of a URL was not transferred, or there was no connection, or `ftp` could not log in by itself |
| 2 | The options or the URL were wrong |
| 130 | `^C` ended it |

Some apps do not have this command. `help` lists it if it is there.

## See Also

- [curl](help:curl), which gets and sends files with FTP too
