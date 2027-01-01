# wget - download files

`wget` downloads files, each into a file with the name at the end of its URL.

```
wget [option ...] url ...
```

If there is a file with the name, it stays, and the new one is `name.1`, or `name.2` and so on. Only `-O`, `-N` and `-c` change a file that is there. If the URL has no name at its end, the name is `index.html`. A query in the URL, such as `?page=2`, is part of the name. The file gets the time that it has on the server, if the server tells it.

`wget` follows redirections; the name is still that of the URL you gave. If the connection breaks, or nothing comes for too long, `wget` tries again, and goes on where it was if the server can do that. It does not try again if the host is not found or refuses the connection, or after an answer such as 404 or 503.

A URL starts with `https://`, `http://` or `ftp://`. Without one of these, `wget` takes `ftp://` if the name of the host begins with `ftp.`, and otherwise `http://`. Put a URL with a `?` or an `&` in quotation marks. Options can stand before and after the URLs.

## Options for the Files

| Option | What it does |
|---|---|
| `-O file`, `--output-document` | Writes everything to this one file, and replaces what was in it. `-O -` is standard output |
| `-P directory`, `--directory-prefix` | Puts the files into this directory, and creates it if there is none. With `-O` it does nothing |
| `-c`, `--continue` | Goes on with a file of which there is a part. If the server cannot do that, it gets all of the file again |
| `-nc`, `--no-clobber` | Does not get a file that is there already |
| `-N`, `--timestamping` | Gets a file only if the one on the server is newer or has another size, or if the server does not tell its time, and replaces the old one |
| `-i file`, `--input-file` | Takes the URLs from this file, one in each line; `-i -` is standard input |
| `--spider` | Only looks whether the file is there |
| `-q`, `--quiet` | Prints nothing, not even why a download failed |
| `-nv`, `--no-verbose` | Prints only a line for each file |
| `-v`, `--verbose` | Changes nothing: without `-q` and `-nv`, `wget` always prints what happens |
| `-S`, `--server-response` | Prints the headers of the answers, unless there is `-q` |

`-nc` cannot be used with `-N` or `-c`, and `-O` not with `-nc` or `-N`. `-c` goes with `-O` only for a single URL, and not with `-O -`. Write `-nc` and `-nv` on their own, and not as in `-qnc`.

## Options for the Request

| Option | What it does |
|---|---|
| `--header line` | Sends this header too, such as `'Accept: text/plain'`. It can be given several times |
| `-U name`, `--user-agent` | Sends this as the `User-Agent` |
| `--referer url` | Sends this as the `Referer` |
| `--post-data data`, `--post-file file` | Send this data, or what is in the file, by POST |
| `--method method` | Uses this method, such as PUT |
| `--body-data data`, `--body-file file` | Send this with `--method` |
| `--user name`, `--password password` | Log in. Without `--password`, the password is empty: `wget` does not ask for it |
| `--load-cookies file` | Sends the cookies in this file |
| `--save-cookies file` | Writes all cookies to this file at the end, without those that are only for a session, and replaces what was in it |
| `--keep-session-cookies` | Writes those of a session too |
| `--max-redirect number` | Follows at most this many redirections, instead of 20 |

Without `--user` or a user in the URL, `wget` looks for the host in the file `.netrc` in your home directory. The only way to log in with HTTP is Basic.

To keep the cookies from one `wget` to the next, give the same file to `--load-cookies` and `--save-cookies`.

## Options for the Connection

| Option | What it does |
|---|---|
| `-t number`, `--tries` | Tries at most this many times, instead of 20; 0 is without end |
| `-T seconds`, `--timeout` | Ends a try when nothing comes for so long, instead of 900 seconds |
| `-w seconds`, `--wait` | Waits between the files |
| `--no-check-certificate` | Does not check the certificate of the server, which can then be anyone |
| `--no-proxy` | Uses no proxy |
| `-4`, `-6`, `--inet4-only`, `--inet6-only` | Use only IPv4, or only IPv6 |

Without `--no-proxy`, the proxies are those in the variables `http_proxy`, `https_proxy` and `all_proxy`, except for the hosts in `no_proxy`, and for `localhost` and `127.0.0.1`. All but `http_proxy` can be written in capitals too. With FTP, `wget` uses no proxy.

There is no `-r`: `wget` does not follow the links in a page.

## FTP

The path of the URL starts in the directory where you are after the login; for one that starts at `/`, write two, as in `ftp://ftp.example.com//pub/a.txt`. Without `--user`, a user in the URL or one in `.netrc`, you log in as `anonymous`. `wget` cannot get or list a directory; [curl](help:curl) lists it.

## Examples

```
wget https://example.com/files/big.zip
wget -P ~/downloads https://example.com/a.txt
```

Go on with a download that was interrupted:

```
wget -c https://example.com/files/big.zip
```

Look at a file without keeping it:

```
wget -qO- https://example.com/notes.txt | head
```

Find out whether a page is there:

```
if wget -q --spider https://example.com/; then
    echo "it is there"
fi
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All files were downloaded |
| 1 | Another error, such as a protocol that is not supported |
| 2 | The options were wrong |
| 3 | A file could not be read or written |
| 4 | The network failed |
| 5 | There was no encrypted connection, or the certificate is not valid |
| 6 | The server wants a user and a password, or does not take those given |
| 8 | The server answered with an error, such as 404, or there were too many redirections |
| 130 | `^C` ended it |

If several files fail, the status is the lowest of theirs, but 1 only if there is no other.

Some apps do not have this command. `help` lists it if it is there.

## See Also

- [curl](help:curl), which has more options, and can send files
- [cookies](help:cookies), which shows the cookies in a file
