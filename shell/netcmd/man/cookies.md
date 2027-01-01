# cookies - list and delete cookies

`cookies` shows what is in a file in which `curl` or `wget` keep cookies.

```
cookies [-v] [-f file] [site [name]]
cookies -d [-v] [-f file] site [name]
cookies -x [-v] [-f file] [site [name]]
```

Without a site, it lists all cookies, and otherwise those of the site and of the hosts in it, or only those with the name. For `www.example.com` it does not list the cookies of `.example.com`, although that host gets them too: ask for `example.com`.

The file is `.cookies` in your home directory, unless there is `-f`.

## Options

| Option | What it does |
|---|---|
| `-d` | Deletes the cookies of the site and of the hosts in it, or only those with the name, and prints what was deleted |
| `-x` | Deletes those that have expired, and prints them |
| `-v` | Prints the values too. Some of them are as good as a password |
| `-f file` | Uses this file. `-f -` lists what is in standard input |

## The List

```
.example.com      /      session  2027-03-01T10:00  https
shop.example.org  /cart  id       session           -
```

The columns are the site, the path, the name, the time when the cookie expires, and `https` if it is sent only over an encrypted connection, or to this device. A full stop before the site means that all hosts in it get the cookie. `session` is for a cookie that a browser would forget when it is closed. `expired` is for one whose time is over, which is not sent any more. The times are those of your time zone.

## Examples

Log in to a site, and use the cookies that it gives:

```
curl -c ~/.cookies -d user=ann https://example.com/login
curl -b ~/.cookies https://example.com/private
cookies example.com
```

`curl -c` and `wget --save-cookies` replace the whole file. To keep the cookies that are in it, give the file to `wget --load-cookies` too, or to `curl -b`. This alias in `.smshrc` always does:

```
alias curl='curl -b ~/.cookies -c ~/.cookies'
```

Forget a site, or everything:

```
cookies -d example.com
rm ~/.cookies
```

Deleting a cookie does not log you out: for the site, the login goes on until it expires.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The cookies were listed or deleted. Without a site, or with `-x`, this is so even if there are none |
| 1 | There are none for the site, or none with the name, or the file could not be read or written |
| 2 | The options were wrong |

Some apps do not have this command. `help` lists it if it is there.

## See Also

- [curl](help:curl), with its options `-b` and `-c`
- [wget](help:wget), with `--load-cookies` and `--save-cookies`
