# curl - transfer data to or from a URL

`curl` transfers data to or from a server, using HTTP, HTTPS, or FTP. It writes the data received to standard output, or to a file.

```
curl [option ...] url ...
```

If a URL has no scheme, `curl` uses `ftp://` if the host name starts with `ftp.`, and otherwise `http://`. Quote URLs that contain `?` or `&`. Options and URLs can be given in any order.

> By default, an HTTP error such as 404 is not a failure: `curl` prints the error page and returns status 0. Use `-f` in scripts.

## Examples

Print a page, or write it to a file:

```
curl https://example.com/
curl -o page.html https://example.com/
curl -LO https://example.com/files/notes.txt
```

Exit a script if a download fails:

```
curl -fsSL -o data.csv https://example.com/data.csv || exit
```

Resume an interrupted download:

```
curl -C - -O https://example.com/big.zip
```

Send a form, JSON, and a file:

```
curl -d name=Ann -d city=Rome https://example.com/form
curl --json '{"name": "Ann"}' https://example.com/items
curl -F photo=@cat.jpg https://example.com/upload
```

Print only the HTTP status code:

```
curl -s -o /dev/null -w '%{http_code}\n' https://example.com/
```

List a directory on an FTP server, and upload a file to it:

```
curl ftp://ftp.example.com/pub/
curl -T notes.txt -u ann ftp://ftp.example.com/docs/
```

## Output Options

| Option | What it does |
|---|---|
| `-o file`, `--output` | Writes to this file. With several URLs, the first `-o` or `-O` applies to the first URL, and so on |
| `-O`, `--remote-name` | Writes to a file with the last component of the URL as its name |
| `--remote-name-all` | Applies `-O` to all URLs |
| `--output-dir directory` | Creates the files of `-o` and `-O` in this directory |
| `--create-dirs` | Creates missing directories for the output files |
| `-C offset`, `--continue-at` | Resumes the transfer at this byte offset. `-C -` uses the size of the existing file |
| `-R`, `--remote-time` | Sets the modification time of the file to that of the remote file |
| `-i`, `--include` | Includes the response headers in the output |
| `-I`, `--head` | Requests and prints only the headers |
| `-D file`, `--dump-header` | Writes the response headers to this file |
| `-w format`, `--write-out` | Prints information after each transfer; see [Write-Out Variables](help:curl#write-out-variables) |
| `-f`, `--fail` | Fails with status 22 on an HTTP error, without printing the response |
| `--fail-with-body` | The same, but prints the response |
| `-s`, `--silent` | Suppresses the progress meter and error messages |
| `-S`, `--show-error` | With `-s`, prints error messages |
| `--no-progress-meter` | Suppresses only the progress meter, which is shown in a terminal with `-o` or `-O` |
| `-v`, `--verbose` | Prints the request and response headers to standard error |

For `-o`, `-D` and `-c`, the file `-` is standard output. `curl` refuses to print binary data to a terminal, and fails with status 23, unless `-o -` is given.

## Request Options

| Option | What it does |
|---|---|
| `-L`, `--location` | Follows redirects |
| `--max-redirs number` | Sets the maximum number of redirects. The default is 50, and -1 is unlimited |
| `-d data`, `--data` | Sends form data with POST. Several `-d` are joined with `&`. `@file` sends the contents of a file without its newlines, and `@-` those of standard input |
| `--data-binary data` | The same, but preserves newlines |
| `--data-raw data` | The same, but `@` has no special meaning |
| `--data-urlencode data` | URL-encodes the data, including the newlines of a file, and sends it like `-d`. The data is `text`, `=text`, `name=text`, `@file`, or `name@file`. Use `=text` if the text contains an `=` or `@` |
| `-G`, `--get` | Appends the data to the URL as a query, instead of using POST |
| `--json data` | Sends JSON with POST. The data can be `@file` |
| `-F name=value`, `--form` | Sends a multipart form. The value can be `@file` to upload a file, or `<file` to use its contents as text, followed by `;type=` and `;filename=` |
| `--form-string name=value` | The same, but the value is used literally |
| `-T file`, `--upload-file` | Uploads a file with PUT or FTP. If the URL ends with a `/`, the name of the file is appended. `-T -` uploads standard input |
| `-a`, `--append` | With `-T` and FTP, appends to the remote file |
| `-X method`, `--request` | Uses this HTTP method, such as DELETE |
| `-H 'Name: value'`, `--header` | Adds or replaces a request header. `-H 'Name:'` removes it |
| `-A name`, `--user-agent` | Sets the `User-Agent` header |
| `-e url`, `--referer` | Sets the `Referer` header |
| `-r range`, `--range` | Requests a byte range, such as `0-99` |
| `-l`, `--list-only` | Lists only the names in an FTP directory |
| `--url url` | Specifies a URL, the same as an argument |

`-I`, `-d`, `-F` and `-T` are mutually exclusive, except that `-I` can be combined with `-G -d`. `-C` cannot be combined with `-r` or `-T`.

## Authentication and Cookies

| Option | What it does |
|---|---|
| `-u user:password`, `--user` | Sets the user name and password. Without a password, `curl` prompts for it |
| `-n`, `--netrc` | Reads the user name and password from the file `.netrc` in the home directory |
| `--location-trusted` | Follows redirects like `-L`, and also sends the password and the cookies of `-b name=value` if the scheme, host, or port changes |
| `-b data`, `--cookie` | Sends cookies. Data that contains an `=` is a list of cookies, such as `name=value`. Otherwise, it is the name of a cookie file |
| `-c file`, `--cookie-jar` | Writes all cookies to this file at the end, and overwrites it |
| `-j`, `--junk-session-cookies` | Ignores the session cookies in the file of `-b` |

Only HTTP Basic authentication is supported. The user name and password can also be part of the URL, as in `https://ann:secret@example.com/`.

To preserve cookies between commands, use the same file with `-b` and `-c`. The command [cookies](help:cookies) lists its contents. Unless `-c` or `-b` with a file is given, cookies that a server sets are ignored, even during a redirect. `-b ''` enables them for a single command.

## Connection Options

| Option | What it does |
|---|---|
| `-m seconds`, `--max-time` | Sets the maximum time for each transfer, or with `--retry` for each attempt |
| `--connect-timeout seconds` | Sets the maximum time to connect. The default is 5 minutes |
| `--retry number` | Retries a transfer up to this many times after a timeout or a temporary server error |
| `--retry-delay seconds` | Waits this long between attempts. The default is the time that the server requests, or 1 second, doubled after each attempt |
| `--retry-connrefused` | With `--retry`, also retries if the connection is refused |
| `--retry-all-errors` | With `--retry`, retries after any error. This includes HTTP errors only with `-f` |
| `-x url`, `--proxy` | Uses this proxy |
| `--noproxy list` | Does not use a proxy for these hosts, separated by commas |
| `-k`, `--insecure` | Does not verify the certificate of the server, which makes the connection insecure |
| `--cacert file` | Verifies certificates with those in this file, instead of those of the system |
| `--proto list` | Allows only these protocols. The list starts with an `=`, as in `--proto =https,http` |
| `--compressed` | Requests a compressed response, and decompresses it |
| `--http1.1` | Does not use HTTP/2 |
| `-4`, `--ipv4` | Uses only IPv4 |
| `-6`, `--ipv6` | Uses only IPv6 |

`--retry` does not retry if part of the response was already printed. With `-o` or `-O`, it retries and overwrites the file, but not with `-C`.

Without `-x`, `curl` uses the proxies in the variables `http_proxy`, `https_proxy` and `all_proxy`, except for the hosts in `no_proxy` and for the local host. Uppercase names are also recognized, except `HTTP_PROXY`. Proxies are not used for FTP.

For compatibility, `-#` (`--progress-bar`), `-g` (`--globoff`), `-N` (`--no-buffer`) and `--tlsv1.2` are accepted and ignored, and `--data-ascii` is the same as `-d`.

## FTP

> FTP is not encrypted. Anyone on the network path can read the data and the password.

A URL that ends with a `/` is a directory. The path is relative to the login directory. For an absolute path, use two slashes, as in `ftp://ftp.example.com//pub/`. Without a user name, the login is anonymous.

`-d`, `-F`, `-r` and `-X` are invalid for FTP. `-i` and `-D` are ignored. `-I` prints the modification time and size of a file.

## Write-Out Variables

The format of `-w` can contain the escape sequences `\n`, `\r` and `\t`, `%%` for a percent sign, and variables such as `%{http_code}`. `-w @file` reads the format from a file.

| Variable | Value |
|---|---|
| `http_code`, `response_code` | The HTTP status code, or the last FTP reply code |
| `content_type` | The type of the content |
| `http_version`, `scheme`, `method` | The HTTP version, the protocol, and the HTTP method |
| `url`, `url_effective` | The URL requested, and the final URL after redirects |
| `num_redirects`, `redirect_url` | The number of redirects followed, and the target of a redirect that was not followed |
| `filename_effective` | The name of the output file |
| `remote_ip`, `remote_port` | The IP address and port of the server |
| `size_download`, `size_upload`, `size_header` | The number of bytes received, sent, and in the headers |
| `speed_download` | The average download speed in bytes per second |
| `time_namelookup` | The time in seconds from the start until the host name was resolved |
| `time_connect` | The time until the TCP connection was established |
| `time_appconnect` | The time until the TLS connection was established |
| `time_starttransfer` | The time until the first byte was received |
| `time_total` | The total time |
| `exitcode`, `errormsg` | The exit status and error message of the transfer |

## Differences From Other Systems

- URL patterns such as `{a,b}` and `[1-9]` are not expanded.
- The file `.curlrc` is not read.
- Options that are not listed on this page are not supported, such as `-J`, `-K`, `-z`, `--cert`, `--help`, `--limit-rate` and `--resolve`.
- `-H @file` is not supported.
- Response headers are printed in alphabetical order, with names capitalized as in `Content-Type`.
- After a redirect to another scheme, host, or port, such as from `http` to `https`, the cookies of `-b name=value` are not sent without `--location-trusted`.
- `-T -` cannot send standard input again after a redirect or for a retry. `curl` then fails with status 65.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success. Without `-f`, this includes HTTP errors |
| 1 | The protocol is not supported |
| 2 | An option was invalid |
| 3 | The URL is invalid |
| 6 | The host name could not be resolved |
| 7 | The connection failed |
| 9 | The FTP server denied access, or the directory does not exist |
| 18 | The transfer was incomplete |
| 22 | The server returned an HTTP error, with `-f`, `--fail-with-body`, or `-C` |
| 23 | The output could not be written |
| 25 | The FTP upload failed |
| 26 | A local file could not be read |
| 28 | The transfer timed out |
| 33 | The server does not support resuming a transfer |
| 35 | The TLS connection failed |
| 47 | There were too many redirects |
| 52 | The server returned no data |
| 56 | The connection was lost |
| 60 | The certificate of the server could not be verified |
| 65 | The data could not be sent again |
| 67 | The FTP login failed, or there was no terminal to prompt for a password |
| 78 | The remote file does not exist, with FTP |
| 130 | Interrupted by `^C` |

With several URLs, the exit status is that of the last transfer.

## Availability

Some apps do not have this command. `help` lists it if it is available.

## See Also

- [wget](help:wget), which downloads files and retries automatically
- [cookies](help:cookies), which lists the cookies in a file
