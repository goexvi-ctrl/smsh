# telnet - connect to a port of another computer

`telnet` opens a TCP connection to a host, sends standard input to it, and writes the data received to standard output. It supports the TELNET protocol.

```
telnet host [port]
```

The port is a number or the name of a service, such as `smtp`. The default is 23, the TELNET port. There are no options.

> The connection is not encrypted. Anyone on the network path can read the data, including passwords.

## Interactive Use

Initially, `telnet` is in line mode: each line can be edited, and is sent when Return is pressed, terminated by a carriage return and a newline. This works with any server for a text protocol. In this mode, `^C` exits `telnet`, and `^D` signals the end of the input to the server.

If a server requests character mode, as most TELNET servers do, each key is sent immediately, including `^C` and `^D`, and the server echoes the text. If a server only disables echo, for a password, the line can still be edited but is not shown.

`^]` discards the current line and shows the prompt `telnet>`, which accepts these commands:

| Command | What it does |
|---|---|
| `quit`, `close`, `exit` or `^D` | Closes the connection |
| `send brk` | Sends a break, for a serial console |
| `send ayt` | Sends "are you there", to test the connection |
| `send ip` | Sends an interrupt |
| `send escape` | Sends a `^]` |
| Return | Returns to the connection |

## Input From a File or Pipe

If standard input is not a terminal, `telnet` sends it, and inserts a carriage return before each newline that does not have one. After the end of the input, it waits until no data was received for a second, and then signals the end to the server. It continues to print the data received until the server closes the connection.

## Examples

```
telnet router
telnet 192.168.1.20 2323
```

Send a request to a web server:

```
printf 'HEAD / HTTP/1.0\n\n' | telnet example.com 80
```

`telnet` does not send the user name or environment variables. It sends the terminal type and the size of the window if the server requests them.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The connection was closed, by either side |
| 1 | The connection could not be opened, or was lost |
| 2 | The host is missing, the port is invalid, an option was given, or there were too many arguments |
| 130 | Interrupted by `^C` |

## Availability

Some apps do not have this command. `help` lists it if it is available.

## See Also

- [curl](help:curl), which transfers files from web and FTP servers
