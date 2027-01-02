# wget - download files

`wget` downloads files with HTTP, HTTPS, or FTP. Each file is saved in the current directory under the last component of its URL.

```
wget [option ...] url ...
```

If the URL has no file name, the name is `index.html`. A query such as `?page=2` is part of the name. An existing file is not overwritten: a number is appended to the name of the new file, as in `notes.txt.1`, unless `-O`, `-N`, `-c` or `-nc` is given. The modification time of the file is set to that of the remote file, if the server provides it.

`wget` follows redirects, but names the file after the URL given. If a connection is lost or times out, it retries, and resumes the download if the server supports that. It does not retry if the host is not found, the connection is refused, or the server returns an HTTP error.

If a URL has no scheme, `wget` uses `ftp://` if the host name starts with `ftp.`, and otherwise `http://`. Quote URLs that contain `?` or `&`. Options and URLs can be given in any order.

## File Options

| Option | What it does |
|---|---|
| `-O file`, `--output-document` | Writes all downloads to this one file, and overwrites it. `-O -` writes to standard output |
| `-P directory`, `--directory-prefix` | Saves files in this directory, and creates it if necessary. Ignored with `-O` |
| `-c`, `--continue` | Resumes a partial download. If the server does not support that, downloads the whole file again |
| `-nc`, `--no-clobber` | Skips files that exist |
| `-N`, `--timestamping` | Downloads a file only if the remote file is newer, has a different size, or has no modification time. Overwrites the existing file |
| `-i file`, `--input-file` | Reads URLs from this file, one on each line. `-i -` reads standard input |
| `--spider` | Checks that the remote file exists, without downloading it |
| `-q`, `--quiet` | Prints no messages, not even about failed downloads. Invalid options and unreadable local files are still reported |
| `-nv`, `--no-verbose` | Prints only one line for each file |
| `-v`, `--verbose` | Prints all messages, which is the default |
| `-S`, `--server-response` | Prints the response headers. Ignored with `-q` |

`-nc` cannot be combined with `-N`, `-c` or `-O`, nor `-N` with `-O`. `-c -O` requires a single URL and an output file. `-nc` and `-nv` cannot be grouped with other options, as in `-qnc`.

## Request Options

| Option | What it does |
|---|---|
| `--header line` | Adds a request header, such as `'Accept: text/plain'`. Can be given several times |
| `-U name`, `--user-agent` | Sets the `User-Agent` header |
| `--referer url` | Sets the `Referer` header |
| `--post-data data`, `--post-file file` | Sends this data, or the contents of the file, with POST |
| `--method method` | Uses this HTTP method, such as PUT |
| `--body-data data`, `--body-file file` | Sends this data, or the contents of the file, with `--method` |
| `--user name`, `--password password` | Sets the user name and password. `wget` does not prompt for a missing password |
| `--load-cookies file` | Sends the cookies in this file |
| `--save-cookies file` | Writes all cookies except session cookies to this file at the end, and overwrites it |
| `--keep-session-cookies` | With `--save-cookies`, also writes session cookies |
| `--max-redirect number` | Sets the maximum number of redirects. The default is 20 |

Without a user name in `--user` or the URL, `wget` looks for the host in the file `.netrc` in the home directory. Only HTTP Basic authentication is supported.

To preserve cookies between commands, use the same file with `--load-cookies` and `--save-cookies`, and add `--keep-session-cookies`, as many logins use session cookies.

## Connection Options

| Option | What it does |
|---|---|
| `-t number`, `--tries` | Sets the maximum number of attempts. The default is 20, and 0 is unlimited |
| `-T seconds`, `--timeout` | Ends an attempt if no data is received for this long. The default is 900 seconds |
| `-w seconds`, `--wait` | Waits this long between downloads |
| `--no-check-certificate` | Does not verify the certificate of the server, which makes the connection insecure |
| `--no-proxy` | Does not use a proxy |
| `-4`, `--inet4-only` | Uses only IPv4 |
| `-6`, `--inet6-only` | Uses only IPv6 |

`wget` uses the proxies in the variables `http_proxy`, `https_proxy` and `all_proxy`, except for the hosts in `no_proxy` and for the local host. Uppercase names are also recognized, except `HTTP_PROXY`. Proxies are not used for FTP.

Recursive downloads (`-r`) are not supported.

## FTP

The path of a URL is relative to the login directory. For an absolute path, use two slashes, as in `ftp://ftp.example.com//pub/a.txt`. Without a user name, the login is anonymous. `wget` cannot list or download a directory; [curl](help:curl) can list one.

## Examples

```
wget https://example.com/files/big.zip
wget -P ~/downloads https://example.com/a.txt
```

Resume an interrupted download:

```
wget -c https://example.com/files/big.zip
```

Print the start of a file without saving it:

```
wget -qO- https://example.com/notes.txt | head
```

Test whether a page exists:

```
if wget -q --spider https://example.com/; then
    echo "the page exists"
fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | An error not listed below, such as an unsupported protocol |
| 2 | An option was invalid |
| 3 | A local file could not be read or written |
| 4 | A network error occurred |
| 5 | The TLS connection failed, or the certificate could not be verified |
| 6 | Authentication failed |
| 8 | The server returned an error, such as 404, or there were too many redirects |
| 130 | Interrupted by `^C` |

If several downloads fail, the exit status is the lowest of their statuses, but 1 only if there is no other.

## Availability

Some apps do not have this command. `help` lists it if it is available.

## See Also

- [curl](help:curl), which has more options, and can upload files
- [cookies](help:cookies), which lists the cookies in a file
