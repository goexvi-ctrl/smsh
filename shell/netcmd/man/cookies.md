# cookies - list and delete cookies

`cookies` lists or deletes the cookies in a cookie file written by `curl` or `wget`.

```
cookies [-v] [-f file] [site [name]]
cookies -d [-v] [-f file] site [name]
cookies -x [-v] [-f file] [site [name]]
```

Without arguments, `cookies` lists all cookies. With a site, it selects the cookies of that domain and its subdomains, and with a name, only the cookies with that name. Cookies of a parent domain are not selected: `cookies www.example.com` does not list those of `.example.com`.

The default file is `.cookies` in the home directory.

## Options

| Option | What it does |
|---|---|
| `-d` | Deletes the selected cookies, and prints them |
| `-x` | Deletes the selected cookies that have expired, and prints them |
| `-v` | Also prints the values, which can be as sensitive as passwords |
| `-f file` | Uses this file. `-f -` lists the cookies read from standard input |

## Output

```
.example.com      /      session  2027-03-01T10:00  https
shop.example.org  /cart  id       session           -
```

| Column | Meaning |
|---|---|
| 1 | The domain. A leading period means that the cookie is also sent to subdomains |
| 2 | The path |
| 3 | The name |
| 4 | The expiry time in local time, `session` for a session cookie, which has no expiry time, or `expired` |
| 5 | `https` if the cookie is sent only over HTTPS or to the local host |

## Examples

Log in to a site, and use the cookies that it sets:

```
curl -c ~/.cookies -d user=ann https://example.com/login
curl -b ~/.cookies https://example.com/private
cookies example.com
```

`curl -c` and `wget --save-cookies` overwrite the file. To preserve the existing cookies, also load the file, with `curl -b`, or with `wget --load-cookies` and `--keep-session-cookies`. This alias in `.smshrc` does so:

```
alias curl='curl -b ~/.cookies -c ~/.cookies'
```

Delete the cookies of a site, or all cookies:

```
cookies -d example.com
rm ~/.cookies
```

Deleting a cookie does not end the session on the server.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success. Without a site, or with `-x`, this includes finding no cookies |
| 1 | No matching cookies were found, or the file could not be read or written |
| 2 | An option was invalid |

## Availability

Some apps do not have this command. `help` lists it if it is available.

## See Also

- [curl](help:curl), which reads and writes cookie files with `-b` and `-c`
- [wget](help:wget), which does so with `--load-cookies` and `--save-cookies`
