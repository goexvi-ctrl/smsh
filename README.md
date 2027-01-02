# smsh - a builtin-only shell

`smsh` is a small shell, similar in spirit to ksh, written in pure Go.
Like busybox it has every command built in -- but unlike busybox it goes
one step further: it **never calls exec**. It can open, read, and write
files, but it cannot start external processes. Everything a script runs
is a builtin, and pipelines are wired together in-process with goroutines.

Command-line flags of the individual builtins are parsed with
[github.com/pborman/options](https://github.com/pborman/options), so every
builtin gets consistent option handling and auto-generated usage text
(try `ls -Z` to see one).

The shell itself lives in the importable package
`github.com/goexvi-ctrl/smsh/shell`; `main.go` is just a thin command-line
front end over it.

## Building

    go install github.com/goexvi-ctrl/smsh@latest

or, in a copy of the source,

    go build -o smsh .
    go test ./...

It runs on macOS, Linux and iOS. It does not build on Windows.

## Usage

    smsh                      # interactive prompt (when stdin is a tty)
    smsh script.sh [args...]  # run a script
    smsh -c 'command'         # run a one-liner
    smsh < script.sh          # run a script from stdin

Shell options: `-e` (errexit), `-x` (xtrace), `-u` (nounset), `-f` (noglob),
`-o pipefail` and `-o manview`, also settable at runtime with `set -e` etc.

Run `help` inside the shell for the full list of builtins.

## Using it as a library

    go get github.com/goexvi-ctrl/smsh@latest

A program with the shell in it needs no other programs, and the scripts in it
start none.  They can use the builtin commands, and the files that the process
can.

    import "github.com/goexvi-ctrl/smsh/shell"

    sh := shell.New()
    sh.SetArgs("job", "arg1", "arg2")

    var out strings.Builder
    status := sh.Run(`echo "$1 of $#"`, shell.NewIO(nil, &out, os.Stderr))

Main entry points:

    shell.New()                       a shell seeded from the environment
    shell.NewIO(in, out, err)         stream set (nil means empty/discard)
    shell.StdIO()                     the process streams
    sh.Run(src, io) int               run shell source, return the status
    sh.RunFile(path, args, io)        run a script file
    sh.REPL(io)                       interactive loop with $PS1/$PS2
    sh.LineREPL()                     the same, fed one line at a time
    sh.Complete(line)                 what a tab at the end of line can add
    sh.SetOptions / sh.Options        the -e -x -u -f flags, manview, pipefail
    sh.SetArgs / sh.Args              $0 and the positional parameters
    sh.Var / SetVar / Export / Unset  shell variables
    sh.Status / sh.Exited             result of the last run
    sh.RunStartup(io)                 run $HOME/.smshrc, before the first command
    sh.RunExitTrap(io)                run the EXIT trap when finishing
    sh.SetDir / Dir / Path            a working directory of the shell's own
    sh.SetContext / Context           what ends the shell and all it runs
    sh.Interrupt()                    stop the running command, as ^C does
    sh.SetTerminal(t)                 a screen and a keyboard, for more and ls
    shell.RegisterFolders(f)          the command addfolder, for iOS
    shell.RegisterClipboard(c)        the commands pbcopy and pbpaste, for iOS
    shell.RegisterOpener(o)           the command open, for iOS
    shell.RegisterManual(pages)       where man finds more manual pages
    shell.ManualPage(name)            the Markdown of a manual page
    shell.ManualPages()               the names of all manual pages
    netcmd.Register()                 the commands cookies, curl, ftp, telnet, wget
    netcmd.RegisterTelnet(dial)       telnet, with connections of your own

The rest of this section is for an app, such as an editor or a terminal, that
gives its users a shell.

### Setting up a shell

After `shell.New()`, and before the first command:

1. **`HOME` and `PATH`.** A new shell has the variables of the process.  In an
   app those are often not what the user would expect: set `HOME` to the directory
   that they think of as theirs, and always set `PATH` with it.  If the process has
   no `PATH`, the shell makes one from the old `HOME`, and it does not follow.
   `PATH` is only for finding [shell
   scripts](MANUAL.md#scripts-as-commands), so `$HOME/bin` is enough.  With `.` in
   it, a mistyped command can run a script in whatever directory the user is in.

       sh.Export("HOME", home)
       sh.Export("PATH", home+"/bin")

2. **`SetDir`,** with the directory to start in.  It gives the shell a working
   directory of its own.  Without it `cd` changes that of the whole process.
   `Dir` returns the directory as `pwd` prints it, with the symbolic links that
   `cd` went through.  Resolve them before you compare it with a real path.

3. **`SetContext`,** with a context to cancel when the shell's window closes.
   That ends everything, background jobs too, and not even an EXIT trap runs
   after it.

4. **`SetTerminal`,** if there is a screen that can [show text by
   pages](#paging), or on which `ls` is to [mark files that are not
   downloaded](#files-in-icloud).

5. **`SetOptions`,** if the shell is to start with [`man` asking the
   terminal](#manual-pages) to show pages.

6. **`RunStartup`,** which runs `~/.smshrc`.  Without it the user's `PATH`,
   aliases and functions are missing.

### Running commands

For a single command line, or to pass text through one, as `:!` and `!` do in
vi, set up a new shell each time:

    sh.RunStartup(shell.NewIO(nil, nil, nil)) // what it prints is not the result
    var out, errs strings.Builder
    status := sh.Run("sort -u", shell.NewIO(strings.NewReader(text), &out, &errs))
    sh.RunExitTrap(shell.NewIO(nil, &out, &errs))

Replace the text only if `status` is 0, or ask: after an interrupt, for which it
is 130, `out` has only a part.

For a prompt, keep one shell and give each line to the `Feed` of its
`LineREPL`.  `Prompt` returns `$PS1`, or `$PS2` in the middle of an `if` or a
quotation.  When `Feed` says that the shell has exited, call `RunExitTrap` and
close the window.  If you have a stream of input and not lines, use `REPL`.

`Feed` and `REPL` print a message if a builtin panics.  `Run` does not catch it.

### Streams

* The writers must be safe for concurrent use.  The parts of a pipe and
  background jobs all run at once, and a job can write after `Feed` or `Run` has
  returned.
* A write can end in the middle of a line, and in the middle of a UTF-8
  character.  Keep what is incomplete for the next one.
* Lines end with `\n`.  A terminal emulator needs `\r\n`, which the terminal
  driver would make of it elsewhere.  Nor is there an echo of what the user types.
* If the input is nil, a command that reads it, such as `cat` or `read`, finds it
  at its end.  For an input that the user types, write a `Read` that waits for a
  line, and for `sh.Context().Done()`, as `keyReader` does below.  A command can end
  while it still waits there, such as `telnet` without a `ModeTerminal` when the other end
  hangs up.  What is typed after that is for the next `Read`, so let that end the one
  before it.

### Goroutines and stopping

Run commands in a goroutine and not in the thread of the user interface: `Feed`
and `Run` return when the command has ended.  All use of a shell has to be from
one goroutine at a time, except for `Interrupt`, which is for a Stop button or
`^C` and can be called from any.

`Interrupt` reports whether there was a command to stop.  If you have only just
started the goroutine, there may not be one yet.  A command stops where it next
reads, writes or starts another, so a `Read` of yours that waits must return at
an interrupt.  It returns `shell.ErrInterrupted`, which `REPL` takes for a `^C` at
the prompt.  The status is then 130.  EXIT traps run after an interrupt, and
another one stops them.  Background jobs go on until the context is cancelled.
Between commands, `Reset` drops the lines of an unfinished one.

### Paging

`more` stops after each screen only if the shell has a `shell.Terminal`, which
tells it the size of the screen and gives it the keys as they are pressed, even
at the end of a pipe.  **Without one it prints everything at once, like `cat`.**
If your output goes to a view that the user can scroll, you may want just that.

A `Terminal` has three methods:

* `Is(stream)` reports whether a stream is this terminal.  It gets the very
  writer that you gave to `NewIO`, or another one if the output is redirected.
  Compare them; the writer should be a pointer.
* `Size()` returns the lines and columns that fit in the window now.  `more` asks
  after each key, and so notices a new size with the next one.
* `Keys()` gives a command the keyboard until it calls `release`.  Send it each
  key at once, do not show it, and leave the input line alone.  Return is `\r` or
  `\n`, Backspace is `\x7f`, and the arrow and Page keys are `\x1b[A` (up),
  `\x1b[B` (down), `\x1b[5~` and `\x1b[6~` (Page Up and Down), each in one `Read`.

The screen has to know these, besides `\n`:

| Sequence | Meaning |
|---|---|
| `\r` | go to the start of the line |
| `\x1b[H` | go to the top left corner of the window, not of what has scrolled out |
| `\x1b[J` | clear from there to the end |
| `\x1b[K` | clear the rest of the line |
| `\x1b[7m`, `\x1b[m` | reverse video, and back to normal |

A terminal emulator does.  For a view that can only add text at its end, leave
out `SetTerminal`.  Scripts can still use `more` then, but it does no more than
`cat`.  If you would rather not offer it, call
`shell.UnregisterBuiltin("more")` before the first shell.

### Files in iCloud

On Apple's systems `ls` puts a cloud, `☁`, after the name of a file that is not
downloaded, but only on the shell's `Terminal`.  If your terminal has the method
`CloudSign() string` too, which makes it a `shell.CloudSigner`, `ls` writes that
instead.  The icon of the Files app is no character: to show it, return one for
private use, such as U+10FFFD, and draw the symbol `icloud.and.arrow.down` in its
place.

A view that cannot do what `more` needs can have a `Terminal` for this alone.  Take
`more` away as above, and let `Keys` return an error.

### An example

This is a window with a prompt, in which `more` works and a command can be
stopped.  The user interface has to draw what `screen` gets, and call the four
methods named at the top:

    // A pane is one shell with a screen and a keyboard. The user interface calls
    // Line, Key, Stop and Close.
    type pane struct {
        screen io.Writer // draws text; called from several goroutines
        rows   func() (lines, columns int)

        sh    *shell.Shell
        repl  *shell.LineREPL
        end   context.CancelFunc
        lines chan string   // typed at the prompt
        drop  chan struct{} // the lines of an unfinished command

        mu   sync.Mutex
        keys chan []byte // while a command has the keyboard, or nil
    }

    func newPane(home string, screen io.Writer, rows func() (int, int)) (*pane, error) {
        p := &pane{screen: screen, rows: rows, sh: shell.New(),
            lines: make(chan string, 16), drop: make(chan struct{}, 1)}
        p.sh.Export("HOME", home)
        p.sh.Export("PATH", home+"/bin")
        if err := p.sh.SetDir(home); err != nil {
            return nil, err
        }
        ctx, end := context.WithCancel(context.Background())
        p.end = end
        p.sh.SetContext(ctx)
        p.sh.SetTerminal(p)
        p.repl = p.sh.LineREPL()
        go p.run(ctx)
        return p, nil
    }

    // run has the shell to itself: nothing else calls its methods but Interrupt.
    func (p *pane) run(ctx context.Context) {
        sio := shell.NewIO(nil, p, p)
        p.sh.RunStartup(sio)
        for {
            io.WriteString(p, p.repl.Prompt())
            select {
            case line := <-p.lines:
                if _, exited := p.repl.Feed(line, sio); exited {
                    p.sh.RunExitTrap(sio)
                    return
                }
            case <-p.drop:
                p.repl.Reset()
            case <-ctx.Done():
                return
            }
        }
    }

    func (p *pane) Line(line string) { p.lines <- line }

    func (p *pane) Stop() {
        if !p.sh.Interrupt() {
            select {
            case p.drop <- struct{}{}:
            default:
            }
        }
    }

    func (p *pane) Close() { p.end() }

    // Key passes on a key, and reports false if no command wants it. Then it is for
    // the input line.
    func (p *pane) Key(key []byte) bool {
        p.mu.Lock()
        defer p.mu.Unlock()
        if p.keys == nil {
            return false
        }
        select {
        case p.keys <- key:
        default: // typed far ahead
        }
        return true
    }

    func (p *pane) Write(text []byte) (int, error) { return p.screen.Write(text) }

    // These three make the pane a shell.Terminal.

    func (p *pane) Is(stream any) bool { return stream == any(p) }

    func (p *pane) Size() (lines, columns int) { return p.rows() }

    func (p *pane) Keys() (io.Reader, func(), error) {
        p.mu.Lock()
        defer p.mu.Unlock()
        if p.keys != nil {
            return nil, nil, errors.New("the keyboard is in use")
        }
        p.keys = make(chan []byte, 64)
        return keyReader{p.keys, p.sh.Context()}, func() {
            p.mu.Lock()
            defer p.mu.Unlock()
            p.keys = nil
        }, nil
    }

    type keyReader struct {
        keys chan []byte
        ctx  context.Context // done at an interrupt
    }

    func (r keyReader) Read(b []byte) (int, error) {
        select {
        case key := <-r.keys:
            return copy(b, key), nil
        case <-r.ctx.Done():
            return 0, shell.ErrInterrupted
        }
    }

For a terminal of the system instead of a window, see `terminal.go`, which is
that of the `smsh` command.

### Completion

If you have an input line of your own, call `Complete` for the Tab key with the
line up to the cursor.  Use that of the `LineREPL`, which knows the lines before.
Put `Insert` in at the cursor, and if that is empty show `Names`:

    c := repl.Complete("cat My")      // c.Insert is "\ Documents/"

It completes commands, files and variables and runs nothing.  Like the other
methods it must not be called while a command runs.

### Commands of your own

You can add commands, such as one that opens a file in your app.  They behave
like any other builtin and can be redirected and piped:

    shell.RegisterBuiltin("greet", "say hello",
        func(s *shell.Shell, sio *shell.IO, args []string) int {
            fmt.Fprintf(sio.Out(), "hello, %s\n", strings.Join(args, " "))
            return 0
        })

* Register them before you start a shell: the table is that of all shells in the
  process.  A command with the name of a builtin replaces it.
  `shell.UnregisterBuiltin(name)` takes one away.
* Open `s.Path(name)` and not `name`, which would be relative to the directory
  of the process.
* A command that waits for something other than its streams has to watch
  `s.Context()`, or `Interrupt` cannot stop it.  That context is also done once the
  command has written to a pipe whose reader is gone, which ends its part of the
  pipe as `SIGPIPE` would.
* It does not run in the thread of the user interface.

### Manual pages

`man name` shows the file `name.md` as text, to the width of your [`Terminal`](#paging)
or of 80 columns.  The pages of smsh itself are in the package, so `man man` works without
any setup, and [`netcmd`](#the-network) adds those of its commands when you register them.
After that, and before the first shell, say where yours are:

    shell.RegisterManual(os.DirFS("/usr/local/share/myapp/man"))

Give it an absolute path, as a relative one follows the directory of the process.  Any
other `fs.FS` will do too, such as an `embed.FS`; `man` looks only in its top directory, so
use `fs.Sub` for one below.  You can call it several times.  If a page is in more than one
place, `man` shows that of the last call, and so you can replace a page of smsh.  A
directory that does not exist is not reported.

The pages are in a small part of Markdown, which [the page of
`man`](shell/man/man.md#writing-a-page) describes.  `man` shows them a screen at a time if it
writes to your `Terminal` and there is a command `more`, and otherwise prints them at once.
`shell.UnregisterBuiltin("man")` takes the command away.

`man` can also ask the terminal to show a page, if the option `manview` is set.  It is off
unless the app or the user sets it.  In an app, this takes two things:

* A `Terminal` that is a `shell.QueryTerminal`, with a method `Unread` that puts back what
  the user typed while `man` waited for the answer.  The program `smsh` has one.
* `sh.SetOptions(shell.Options{Manview: true})`, before `RunStartup`, so that the user can
  turn it off in `.smshrc` with `set +o manview`.

Scripts start without the option, so `man` prints there.

For `man grep`, it writes this to the terminal, where `ESC [ c` asks for the device
attributes:

    ESC ] 7717 ; man;grep BEL  ESC [ c

The terminal answers as if the user had typed `#MAN OK NAM#` and a return if it shows the
page, or `#MAN NONE NAM#` and a return if it does not, and then sends its attributes,
`ESC [ ? ... c`.  Another terminal sends only these, and `man` prints the page.  If
nothing arrives for 3 seconds, `man` prints the page too, and that shell does not ask again.
`man` does not ask if its output is not the terminal, with `-w`, or for the path of a file.

An app that can show Markdown can show the pages itself.  `shell.ManualPage("grep")`
returns the Markdown of the page that `man grep` prints, and `shell.ManualPages()` the
names of all pages.  The pages of `addfolder`, `open`, `pbcopy` and `pbpaste` are there
even if the app does not register these commands.

A page links to another by its file, as in `[grep](grep.md#patterns)`, which also works on
GitHub.  To follow the links in the app, treat each link without a scheme whose path ends
in `.md` as one to a manual page.  Its name is the last component of the path without
`.md`, as all pages share one set of names; ignore any directories.  The part after the
`#` is the heading in lowercase, without markup and apostrophes, and with each run of other
characters that are not letters or digits replaced by a `-`.

The first line of a page is the name of the command and what it does, such as
`# greet - say hello`.  Use the description that you give to `RegisterBuiltin`, as that is
what `help` shows: it does not read the pages.

### Folders that the user chooses

On iOS an app can open only its own files and the folders that the user has chosen
in a dialog.  `addfolder` is the command for that.  It exists if the app registers
its side of it before the first shell:

    shell.RegisterFolders(folders)

`folders` is a `shell.Folders`, which has four methods:

* `Add(ctx, name)` shows the dialog, makes a symbolic link to the folder and
  remembers it.  It is called from the goroutine of the shell and waits for the user,
  but not after `ctx` is done.  If you have several windows, put into the context
  that you give to `SetContext` which one it is: `ctx` has the value too.  If the user
  closes the dialog, return `shell.ErrNoFolder`.
* `Release(name)` forgets the folder, removes the link and ends the access.  It does
  nothing to the folder itself.
* `List()` returns the folders.  The Tab key calls it, so it must not wait for
  anything, such as a folder in the cloud.
* `Dir()` returns the directory in which you make the links.  New shells have it as
  `FOLDERS`, for a user who sets another `HOME`.

Any shell can call them, so they have to be safe for concurrent use.

[swift/AddedFolders.swift](swift/AddedFolders.swift) does all this on the side of
Swift: the dialog, the links and the bookmarks by which the app gets into the folders
again the next time it starts.  Add this repository as a Swift package, or copy the
file, which needs no other.  Your part is to connect it to the four methods; `Dir()`
is its `home`.  Its `iCloudLink` is the path of a link to iCloud Drive; export it as
`ICLOUD`, and `$ICLOUD/Projects` is the folder Projects there, once the user has added
it.

The dialog opens where the user last was.  An app cannot choose the place: iOS
ignores `directoryURL` for a folder that the app has no access to yet.

### The clipboard, files and links

`pbcopy`, `pbpaste` and `open` are programs on a Mac, which the shell cannot start.
For an app on iOS they can be builtins. As with `addfolder`, each exists only if the
app registers its side before the first shell.

`shell.RegisterClipboard(c)` adds `pbcopy` and `pbpaste`. `c` has two methods,
`Copy(ctx, text)` and `Paste(ctx)`, which may take as long as the user needs to allow
it, but should stop when `ctx` is done.

`shell.RegisterOpener(o)` adds `open`. `o` has the method `Open(ctx, items)`, which
shows files and opens links. Each item has the name as it was typed, and the path of
the file or else the link. Which files you can show, and how, is up to you. `ctx` is as
for `addfolder`, and tells you the window. Return when everything is on the screen, or
will be without more from the shell. An error has a line for each item that you could
not show.

In Swift, `ShellClipboard` does all of the clipboard, once you have called its `start()`
at launch, and `ShellLink.open` opens a link. They are in
[swift/ClipboardAndLinks.swift](swift/ClipboardAndLinks.swift), which is part of the
same Swift package, the module `AddedFolders`.

### The network

The package `shell` does not use the network, nor does it link Go's packages for it.
`curl`, `ftp`, `telnet`, `wget` and `cookies` are in a package of their own, and exist
only if you ask for them before the first shell:

    import "github.com/goexvi-ctrl/smsh/shell/netcmd"

    netcmd.Register()

`netcmd.RegisterTelnet(nil)` adds only `telnet`, and `shell.UnregisterBuiltin` takes away
any that you do not want.  All of them make a program about 6 MB larger, mostly by TLS and
HTTP, and `telnet` alone 2.5 MB.

On iOS the user has to allow an app to reach other devices at home.  The app needs
`NSLocalNetworkUsageDescription` in its `Info.plist` for that.  App Transport Security
does not apply, as the connections are Go's own, so plain `http` works.

Give `RegisterTelnet` a function in place of `nil`, after `Register` if you call both, to
make its connections yourself.  It gets the context of the shell, and the `Close` of the
connection that it returns tells you when the command is done with it.  Put the
`*net.TCPConn` into your type, and not a `net.Conn`, which would hide its `CloseWrite`:

    type watched struct {
        *net.TCPConn
        closed func()
    }

    func (w watched) Close() error { w.closed(); return w.TCPConn.Close() }

With `CloseWrite`, `telnet` can end its input and still get the rest of the answer.

What the commands need of your [`Terminal`](#paging):

* `curl -u name` and `ftp` ask for a password with its `Keys`.  Without one `curl -u name`
  fails, and `ftp` reads the password as a line of its input.
* The progress is shown only if the error output is the `Terminal`.
* `telnet` needs a `shell.ModeTerminal`, which is a `Terminal` with two more methods.
  `Input(mode)` is `Keys` for lines that are shown, lines that are not, or raw keys with
  `^C` among them, and `Resized(f)` reports a new size.  The comments in
  [shell/api.go](shell/api.go) say what each mode has to do.  With any other `Terminal`,
  or none, `telnet` treats its input as a pipe.

Proxies, and the `HOME` in which `.netrc` is, are those of the shell's variables.

### Several shells

A process can have any number of shells, each in a goroutine of its own and with
`SetDir`.  They share the table of builtins and the `umask`.

### On iOS and iPadOS

* The package builds with `GOOS=ios` and has no C code of its own.  `gomobile bind` and cgo
  can export only simple types, so write a small Go package around the shell, like
  the pane above, that takes and returns strings and bytes.
* `HOME` is the container of the app, whose top level the user does not see.  The
  `Documents` directory is the better one.  If the app shares its documents, the
  Files app shows what is in it, such as `bin`, but not `.smshrc` or any other name
  that starts with a dot.  The user needs a way to edit that file in your app.
* Go does not look up the time zone on iOS and takes UTC, so `date` and `ls -l`
  are off.  Give it the `data` of `NSTimeZone.system`, at the start and at each
  `NSSystemTimeZoneDidChange`:

      loc, err := time.LoadLocationFromTZData("Local", data)
      if err == nil {
          time.Local = loc
      }

* The shell can open what the app can.  For a directory that the user has chosen
  outside the container, the app has to have called
  `startAccessingSecurityScopedResource`, and must not end that while the shell
  can still use it.  [`addfolder`](#folders-that-the-user-chooses) lets the user
  choose one from the shell.
* The shell uses `stat`, which is on Apple's list of APIs that need a reason.  The
  app has to declare the category for file timestamps in its privacy manifest,
  `PrivacyInfo.xcprivacy`.
* It neither starts programs nor loads code or uses the network, except for what
  your own commands do, and [`netcmd`](#the-network) if you register it.

### Updating

The version is below 1.0, so read the [release
notes](https://github.com/goexvi-ctrl/smsh/releases) when you update: each says
what has changed for programs that embed the shell, and what scripts may notice.

## What it supports

Variables, quoting, pipes, redirection, here documents, `if`, `case`, `for`,
`while`, `until`, functions, aliases, arithmetic, command substitution and file
name patterns, with about eighty builtin commands. [MANUAL.md](MANUAL.md)
describes all of it, with examples, and lists the differences from ksh.

## Deliberate limits

- **No exec, ever.** A command that is not built in can only be a shell script
  in a directory of `$PATH`, which smsh runs itself; any other fails with status
  127. `exec` with
  arguments is refused; `exec` with only redirections works.
- `grep` patterns are Go/extended regexps (no BRE mode).
- File-descriptor redirection is limited to fds 0, 1, 2.
- Background jobs are goroutines: there is no job control, `$!` is always 0.
- `readonly` is accepted but not enforced; `typeset` flags are ignored.
- No `[[ ]]`, no `(( ))`, no arrays, no process substitution.
- The umask is that of the process, so two shells in one program share it. So
  is the current directory, unless the host calls `SetDir`.

## Layout

    main.go                entry point, -c / script / interactive REPL
    terminal.go            ^C at the terminal, and its modes for more and telnet
    shell/api.go           the exported API (New, IO, Run, REPL, ...)
    shell/startup.go       $HOME/.smshrc
    shell/script.go        scripts found along $PATH
    shell/context.go       working directory, context and interrupt
    shell/complete.go      completion of the word before the cursor
    shell/lex.go           tokenizer (quotes, operators, heredocs)
    shell/alias.go         aliases
    shell/parse.go         recursive-descent parser -> AST (ast.go)
    shell/expand.go        word expansion: parameters, substitution, splitting
    shell/arith.go         $(( )) evaluator
    shell/pattern.go       shell pattern matcher and globbing
    shell/exec.go          AST interpreter, pipelines, redirections
    shell/shell.go         shell state (variables, functions, options)
    shell/builtin*.go      the builtin commands
    shell/manpage.go       turns a manual page into text
    shell/showpage.go      asks the terminal to show a manual page
    shell/man/             the manual pages; those of netcmd are in shell/netcmd/man
    shell/netcmd/          cookies, curl, ftp, telnet and wget, which a host
                           registers
    swift/                 the app's side of addfolder, pbcopy, pbpaste and open,
                           for iOS (Package.swift)
