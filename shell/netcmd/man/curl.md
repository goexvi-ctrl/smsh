# curl - transfer what a URL names

`curl` gets what a URL names, and prints it or writes it to a file. It can also send data and files.

```
curl [option ...] url ...
```

A URL starts with `https://`, `http://` or `ftp://`. Without one of these, `curl` takes `ftp://` if the name of the host begins with `ftp.`, and otherwise `http://`. Put a URL with a `?` or an `&` in quotation marks. Options can stand before and after the URLs.

An error page of a server is printed like any other, with status 0. In a script, use `-f`, so that it is a failure.

## Examples

Print a page, or write it to a file:

```
curl https://example.com/
curl -o page.html https://example.com/
curl -LO https://example.com/files/notes.txt
```

Write a script that stops if the download fails:

```
curl -fsSL -o data.csv https://example.com/data.csv || exit
```

Go on with a download that was interrupted:

```
curl -C - -O https://example.com/big.zip
```

Send a form, JSON, and a file:

```
curl -d name=Ann -d city=Rome https://example.com/form
curl --json '{"name": "Ann"}' https://example.com/items
curl -F photo=@cat.jpg https://example.com/upload
```

Print only the status that the server answers with:

```
curl -s -o /dev/null -w '%{http_code}\n' https://example.com/
```

List a directory on an FTP server, and send a file to it:

```
curl ftp://ftp.example.com/pub/
curl -T notes.txt -u ann ftp://ftp.example.com/docs/
```

## Options for the Output

| Option | What it does |
|---|---|
| `-o file`, `--output` | Writes to this file. The first `-o` or `-O` is for the first URL, the second for the second, and so on |
| `-O`, `--remote-name` | Writes to a file with the name at the end of the URL |
| `--remote-name-all` | Does so for all URLs |
| `--output-dir directory` | Puts the files of `-o` and `-O` there |
| `--create-dirs` | Creates the directories for the files |
| `-C offset`, `--continue-at` | Goes on at this byte, or with `-C -` where the file ends |
| `-R`, `--remote-time` | Gives the file the time that it has on the server |
| `-i`, `--include` | Prints the headers of the answer too |
| `-I`, `--head` | Prints only the headers |
| `-D file`, `--dump-header` | Writes the headers to this file |
| `-w format`, `--write-out` | Prints this at the end of each transfer; see [below](help:curl#variables-of-w) |
| `-f`, `--fail` | Fails with status 22 if the server answers with an error, such as 404, and does not print the answer |
| `--fail-with-body` | Does the same, but prints the answer |
| `-s`, `--silent` | Prints no progress and no errors |
| `-S`, `--show-error` | Prints errors although there is `-s` |
| `--no-progress-meter` | Prints no progress, but errors. There is progress only on a terminal in any case, and only with `-o` or `-O` |
| `-v`, `--verbose` | Prints the headers in both directions, to standard error |

For `-o`, `-D` and `-c`, the file `-` is standard output. On a terminal, `curl` does not print what is no text, such as a picture, and fails with status 23; `-o -` prints it all the same.

## Options for the Request

| Option | What it does |
|---|---|
| `-L`, `--location` | Goes on to the address to which the server redirects |
| `--max-redirs number` | Follows at most this many redirections, instead of 50; -1 is any number |
| `-d data`, `--data` | Sends this data by POST, as a form does. Several are joined with an `&`. `@file` is what is in the file, without its new lines, and `@-` is standard input |
| `--data-binary data` | Does the same, and keeps the new lines of a file |
| `--data-raw data` | Does the same, and an `@` is nothing special |
| `--data-urlencode data` | Does the same, and encodes the text, which is `text`, `name=text`, `@file` or `name@file`. A text with an `=` or `@` in it is written `=text` |
| `-G`, `--get` | Puts the data into the URL, and does not use POST |
| `--json data` | Sends JSON by POST. The data can be `@file` |
| `-F name=value`, `--form` | Sends a form with files. The value can be `@file`, or `<file` for its text, with `;type=` and `;filename=` after it |
| `--form-string name=value` | Does the same, with a value that is only text |
| `-T file`, `--upload-file` | Sends this file, by PUT or FTP. If the URL ends with a `/`, the name of the file is added to it. `-T -` is standard input |
| `-a`, `--append` | Adds to the file on the server, with `-T` and FTP |
| `-X method`, `--request` | Uses this method, such as DELETE |
| `-H 'Name: value'`, `--header` | Sends this header. `-H 'Name:'` takes one away |
| `-A name`, `--user-agent` | Sends this as the `User-Agent` |
| `-e url`, `--referer` | Sends this as the `Referer` |
| `-r range`, `--range` | Gets only these bytes, such as `0-99` |
| `-l`, `--list-only` | Lists only the names in an FTP directory |
| `--url url` | Is the same as the URL alone |

Only one of `-I`, `-d`, `-F` and `-T` can be used, but `-I` goes with `-G -d`. `-C` goes neither with `-r` nor with `-T`.

## Options for Logins and Cookies

| Option | What it does |
|---|---|
| `-u user:password`, `--user` | Logs in. Without the password, `curl` asks for it on the terminal |
| `-n`, `--netrc` | Takes the user and the password from the file `.netrc` in your home directory |
| `--location-trusted` | Does what `-L` does, and gives the password and the cookies of `-b name=value` to the other servers too |
| `-b data`, `--cookie` | Sends these cookies, if the data has an `=`, as in `name=value`. Otherwise the data is the name of a file with cookies |
| `-c file`, `--cookie-jar` | Writes all cookies to this file at the end, and replaces what was in it |
| `-j`, `--junk-session-cookies` | Leaves out the cookies in the file of `-b` that are only for a session |

To keep the cookies from one `curl` to the next, give the same file to `-b` and `-c`. The command [cookies](help:cookies) shows what is in it. Without `-b` and `-c`, `curl` keeps no cookies, not even for a redirection; `-b ''` keeps them until this `curl` ends.

A URL can have the user and the password in it too, as in `https://ann:secret@example.com/`. The only way to log in is Basic.

## Options for the Connection

| Option | What it does |
|---|---|
| `-m seconds`, `--max-time` | Ends each transfer after this time, or with `--retry` each try |
| `--connect-timeout seconds` | Gives up if there is no connection after this time, instead of 5 minutes |
| `--retry number` | Tries again up to this many times if the server is busy or does not answer in time |
| `--retry-delay seconds` | Waits that long before each new try, instead of 1 second, then 2, 4 and so on, or as long as the server says |
| `--retry-connrefused` | With `--retry`, tries again also if nothing answers at the address |
| `--retry-all-errors` | With `--retry`, tries again after any error. An answer such as 404 is one only with `-f` |
| `-x url`, `--proxy` | Uses this proxy |
| `--noproxy list` | Uses no proxy for these hosts, with commas between them |
| `-k`, `--insecure` | Does not check the certificate of the server, which can then be anyone |
| `--cacert file` | Trusts the certificates in this file, and not those of the system |
| `--proto list` | Allows only these protocols. The list begins with an `=`, as in `--proto =https,http` |
| `--compressed` | Asks for a compressed answer, and expands it |
| `--http1.1` | Does not use HTTP/2 |
| `-4`, `--ipv4` | Uses only IPv4 |
| `-6`, `--ipv6` | Uses only IPv6 |

`--retry` does not try again after a part of the answer has been printed. With `-o` or `-O` it does, and starts the file again.

`-#` (`--progress-bar`), `-g` (`--globoff`), `-N` (`--no-buffer`) and `--tlsv1.2` are accepted and change nothing, as `curl` always does what they say. `--data-ascii` is another name of `-d`.

Without `-x`, the proxies are those in the variables `http_proxy`, `https_proxy` and `all_proxy`, except for the hosts in `no_proxy`, and for `localhost` and `127.0.0.1`. All but `http_proxy` can be written in capitals too. With FTP, `curl` uses no proxy, not even that of `-x`.

## FTP

The URL of a directory ends with a `/`. The path starts in the directory where you are after the login; for one that starts at `/`, write two, as in `ftp://ftp.example.com//pub/`. Without `-u`, `-n` or a user in the URL you log in as `anonymous`.

`-d`, `-F`, `-r` and `-X` are not for FTP, and fail with status 2. `-i` and `-D` do nothing, and `-I` prints the time and the size of a file.

> FTP encrypts nothing, not even the password.

## Variables of -w

In the format of `-w`, `\n` is a new line, `\r` a carriage return, `\t` a tab, and `%%` a percent sign. `-w @file` takes the format from a file. These variables are replaced, written as `%{http_code}`:

| Variables | What they are |
|---|---|
| `http_code`, `response_code` | The status that the server answered with, or the last code of an FTP server |
| `content_type`, `http_version`, `scheme`, `method` | The type of the content, the version of HTTP, the protocol and the method |
| `url`, `url_effective` | The URL you gave, and the one that the answer came from |
| `num_redirects`, `redirect_url` | How many redirections were followed, and the address of one that was not |
| `filename_effective` | The file that was written |
| `remote_ip`, `remote_port` | The address of the server |
| `size_download`, `size_upload`, `size_header` | The bytes received, sent, and in the headers |
| `speed_download` | The bytes received in a second |
| `time_namelookup`, `time_connect`, `time_appconnect`, `time_starttransfer`, `time_total` | The seconds from the start until the host was found, connected, encrypted, began to answer, and was done |
| `exitcode`, `errormsg` | The status of `curl` for this transfer, and its message |

## Differences From Other Systems

- `{a,b}` and `[1-9]` in a URL are nothing special.
- There is no file `.curlrc`.
- Options that are not on this page do not exist, such as `--help`, `-J`, `-K`, `-z`, `--cert`, `--limit-rate` and `--resolve`. `curl` then lists its options, and fails with status 2.
- `-H @file` does not read headers from a file, but is an error.
- Headers are printed sorted by name, with capitals as in `Content-Type`, and without a carriage return at the end of the line. `size_header` counts them like that.
- After a redirection to another server, the cookies of `-b name=value` are not sent, unless there is `--location-trusted`.
- What `-T -` has read from standard input cannot be sent a second time, for instance after a redirection. `curl` then fails with status 65.
- With `--retry`, only the last answer is printed.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The transfer was done. This is so even if the server answered with an error, except in the cases of status 22 |
| 1 | The protocol is not supported |
| 2 | The options were wrong |
| 3 | The URL is not valid |
| 6 | The host was not found |
| 7 | Nothing answers at the address |
| 9 | The FTP server does not allow it, or there is no such directory |
| 18 | Only a part arrived |
| 22 | The server answered with an error, and there was `-f` or `--fail-with-body`, or `-C` wanted the rest of a file |
| 23, 26 | A file could not be written, or not read |
| 25 | The FTP server did not take the file |
| 28 | The time was over |
| 33 | The server cannot go on in the middle of the file |
| 35, 60 | There was no encrypted connection, or the certificate is not valid |
| 47 | There were too many redirections |
| 52, 56 | The server sent nothing, or the connection was lost |
| 65 | The data could not be sent again |
| 67 | The user or the password was wrong, with FTP, or there was no terminal on which to ask for the password |
| 78 | There is no such file, with FTP |
| 130 | `^C` ended it |

With several URLs, the status is that of the last.

Some apps do not have this command. `help` lists it if it is there.

## See Also

- [wget](help:wget), which downloads files and tries again by itself
- [cookies](help:cookies), which shows the cookies in a file
