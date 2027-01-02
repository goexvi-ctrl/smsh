package shell

import (
	"context"
	"io"
	"unicode/utf8"
)

// A Clipboard is that of the system, for a host in which the shell has no other
// way to it. Its methods are called from goroutines of the shell's, and may wait
// for the user, who may have to allow the access. They should return when ctx is
// done, and then change nothing: the command has ended, and does not wait for them.
// ctx is, or comes from, the one that the host gave to SetContext.
type Clipboard interface {
	// Copy replaces what is on the clipboard with text, which is UTF-8.
	Copy(ctx context.Context, text string) error
	// Paste returns the text that is on the clipboard, or "" if there is none.
	Paste(ctx context.Context) (string, error)
}

// clipboardLimit is how many bytes pbcopy takes. It keeps everything in memory,
// and on iOS an app that uses too much of that is ended.
const clipboardLimit = 16 << 20

// RegisterClipboard adds the commands pbcopy and pbpaste, which use c. Without it
// there are no such commands. Like RegisterBuiltin it is for all shells, and to be
// called before starting any.
func RegisterClipboard(c Clipboard) {
	reg("pbcopy", "copy standard input to the clipboard", func(s *Shell, sio *IO, args []string) int {
		if !noArguments("pbcopy", args, sio) {
			return 2
		}
		text, err := io.ReadAll(io.LimitReader(sio.in, clipboardLimit+1))
		switch {
		case s.ctx.Err() != nil:
			// What there is of the input is not all of it.
			return statusInterrupted
		case err != nil:
			return errf(sio, "pbcopy", "%v", err)
		case len(text) > clipboardLimit:
			return errf(sio, "pbcopy", "more than %d MB", clipboardLimit>>20)
		case !utf8.Valid(text):
			return errf(sio, "pbcopy", "not UTF-8 text")
		}
		_, err = unlessDone(s.ctx, func() (string, error) { return "", c.Copy(s.ctx, string(text)) })
		return s.clipboardStatus(sio, "pbcopy", err)
	})
	reg("pbpaste", "print the text on the clipboard", func(s *Shell, sio *IO, args []string) int {
		if !noArguments("pbpaste", args, sio) {
			return 2
		}
		text, err := unlessDone(s.ctx, func() (string, error) { return c.Paste(s.ctx) })
		if err != nil {
			return s.clipboardStatus(sio, "pbpaste", err)
		}
		out := &textOut{sio: sio, cmd: "pbpaste"}
		io.WriteString(out, text)
		return out.finish(0)
	})
}

func (s *Shell) clipboardStatus(sio *IO, cmd string, err error) int {
	switch {
	case err == nil:
		return 0
	case s.ctx.Err() != nil:
		return statusInterrupted
	}
	return errf(sio, cmd, "%v", err)
}

// noArguments reports whether the command line of cmd is empty, as it has to be,
// and says so if it is not.
func noArguments(cmd string, args []string, sio *IO) bool {
	rest, ok := parseFlags(cmd, &struct{}{}, args, sio)
	if ok && len(rest) > 0 {
		errf(sio, cmd, "usage: %s", cmd)
		return false
	}
	return ok
}

// unlessDone returns what f does, or the error of ctx once that is done, even if f
// does not look at ctx and goes on.
func unlessDone(ctx context.Context, f func() (string, error)) (string, error) {
	type result struct {
		text string
		err  error
	}
	c := make(chan result, 1)
	go func() {
		text, err := f()
		c <- result{text, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-c:
		return r.text, r.err
	}
}
