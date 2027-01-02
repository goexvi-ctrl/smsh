# ftp - transfer files to and from an FTP server

`ftp` connects to an FTP server, logs in, and runs commands that list and transfer files. The commands are read from standard input. With a URL, it downloads a single file instead.

```
ftp [-ainpvV] [-P port] [[user@]host [port]]
ftp [-av] [-P port] [-o file] ftp://host/path/file
```

> FTP is not encrypted. Anyone on the network path can read the files and the password. FTPS and SFTP are not supported.

## Options

| Option | What it does |
|---|---|
| `-a` | Logs in as `anonymous` |
| `-i` | Disables the confirmation prompts of `mget`, `mput` and `mdelete` |
| `-n` | Disables the automatic login. Use the command `user` to log in |
| `-v` | Shows the responses of the server. This is the default in a terminal, except with a URL |
| `-V` | Does not show the responses of the server |
| `-P port` | Connects to this port. The default is 21 |
| `-o file` | With a URL, writes to this file. `-o -` writes to standard output |
| `-p` | Uses passive mode, which is always used |

## Commands

Commands can be abbreviated to any unique prefix. Enclose names that contain blanks in double quotation marks, as in `get "a b.txt"`.

| Command | What it does |
|---|---|
| `open host [port]` | Connects to a server |
| `user name [password]` | Logs in |
| `close` | Closes the connection |
| `quit`, `bye`, `exit` | Exits `ftp` |
| `ls [name [file]]`, `dir` | Lists a remote directory, or writes the list to a local file |
| `nlist [name [file]]` | The same, but lists only the names |
| `cd directory`, `cdup` | Changes the remote directory, or changes to its parent |
| `pwd` | Prints the remote directory |
| `lcd [directory]`, `lpwd` | Changes or prints the local directory, which is initially the current directory of the shell. Without an argument, `lcd` changes to the home directory. The shell is not affected |
| `get name [file]` | Downloads a file. If the local file is `-`, prints it |
| `reget name [file]` | Resumes the download of a partial file. Not available in ASCII mode |
| `put file [name]` | Uploads a file |
| `append file [name]` | Appends a local file to a remote file |
| `mget name ...`, `mput file ...` | Downloads or uploads several files. The names can be patterns such as `*.txt` |
| `mdelete name ...` | Deletes several remote files |
| `delete name`, `rename old new` | Deletes or renames a remote file |
| `mkdir directory`, `rmdir directory` | Creates or removes a remote directory |
| `size name`, `modtime name` | Prints the size of a remote file, or its modification time in UTC, such as `20270131120000` |
| `binary`, `ascii` | Sets the transfer mode. Binary mode, the default, does not change files. ASCII mode converts line endings |
| `prompt` | Toggles the confirmation prompts of `mget`, `mput` and `mdelete`. There are none in a script |
| `verbose` | Toggles the output of server responses |
| `status` | Prints the current settings |
| `quote command ...` | Sends an FTP protocol command, such as `SITE CHMOD 600 notes.txt` |
| `help [command]` | Lists the commands, or describes one |

`^C` exits `ftp`, not only the current transfer.

## Examples

```
ftp ftp.example.com
ftp -a ftp.example.com
ftp ftp://ftp.example.com/pub/notes.txt
```

An interactive session could contain these commands:

```
ls
cd docs
get notes.txt
put report.pdf
bye
```

Upload a file from a script:

```
ftp -n ftp.example.com <<END
user ann secret
put report.pdf
END
```

If a command in a script fails, `ftp` continues with the next one.

## Authentication

`ftp` takes the user name and password from the first of these that applies:

1. The option `-a`, which logs in as `anonymous`.
2. An entry for the host in the file `.netrc` in the home directory. With `user@host`, the entry must be for the same user.
3. A prompt. In a script, `ftp` reads the name from the first line of the input and the password from the second, or only the password if the name is given as `user@host`.

This is an entry in `.netrc`:

```
machine ftp.example.com login ann password secret
```

With a URL, `ftp` does not prompt. The name and password can be part of the URL, as in `ftp://ann:secret@host/file`. Otherwise, they are taken from `.netrc`, or the login is anonymous.

The path of a URL is relative to the login directory. For an absolute path, use two slashes, as in `ftp://host//pub/file`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success. An interactive session returns 0 even if commands failed |
| 1 | The connection, the login, a transfer from a URL, or a command in a script failed |
| 2 | An option or the URL was invalid |
| 130 | Interrupted by `^C` |

## Availability

Some apps do not have this command. `help` lists it if it is available.

## See Also

- [curl](help:curl), which also transfers files with FTP
