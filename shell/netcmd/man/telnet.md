# telnet - connect to a port of another computer

`telnet` connects to another computer. It sends what you type, and prints what comes back.

```
telnet host [port]
```

Without a port, it is 23, that of a telnet server. The port is a number, or the name of a service such as `smtp`. There are no options.

> Nothing is encrypted, and neither is a password.

## Typing

At first you edit a line as at the prompt of the shell, and Return sends it, with a carriage return and a new line at its end. In this way `telnet` can talk to any server that reads lines of text.

Most telnet servers ask to show what you type themselves. Then each key is sent at once, and `^C` and `^D` go to the other side too. Some servers only hide a password: then you still edit a line, but do not see it. While you edit lines here, `^C` ends `telnet`, and `^D` tells the other side that nothing more will come.

`^]` drops a line that you have begun and prints the prompt `telnet>`, where you can type:

| Command | What it does |
|---|---|
| `quit`, `close`, `exit` or `^D` | Ends the connection |
| `send brk` | Sends a break, for a serial console |
| `send ayt` | Asks the server "are you there" |
| `send ip` | Sends an interrupt |
| `send escape` | Sends a `^]` |
| Return | Goes back to the connection |

## Examples

```
telnet router
telnet 192.168.1.20 2323
```

Ask a web server by hand:

```
printf 'HEAD / HTTP/1.0\n\n' | telnet example.com 80
```

When the input is a pipe or a file, `telnet` sends it, with a carriage return before each new line that has none, waits until nothing has come back for a second, tells the other side that this was all, and goes on printing until that closes the connection.

`telnet` sends neither your name nor any variable, except the type and the size of the terminal if the server asks for them.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The connection was closed, by either side |
| 1 | There was no connection, or it was lost |
| 2 | There was no host, or the port was wrong, or there was an option or too many arguments |
| 130 | `^C` ended it |

Some apps do not have this command. `help` lists it if it is there.

## See Also

- [curl](help:curl), for web and FTP servers
