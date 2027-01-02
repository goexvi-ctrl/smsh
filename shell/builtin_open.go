package shell

import (
	"context"
	"net/url"
	"strings"
	"syscall"
)

// An Opened is one thing that open is to show: a file or a link.
type Opened struct {
	Name string // as it was typed
	Path string // the file or the directory, absolute and without symbolic links, or ""
	Link string // the link, such as https://go.dev, or ""
}

// An Opener shows files and follows links, for a host in which the shell cannot
// start a program for that.
type Opener interface {
	// Open shows the items, of which there is at least one, and returns when they
	// are on the screen, or will be without more from the shell, or cannot be. It is called from the goroutine of the shell,
	// and returns at once when ctx is done. ctx is, or comes from, the one that the
	// host gave to SetContext.
	//
	// The items that can be shown are, even if others cannot. The error has a line
	// for each of those others, with its Name.
	Open(ctx context.Context, items []Opened) error
}

// RegisterOpener adds the command open, which uses o. Without it there is no such
// command. Like RegisterBuiltin it is for all shells, and to be called before
// starting any.
func RegisterOpener(o Opener) {
	reg("open", "open files or URLs in the app", func(s *Shell, sio *IO, args []string) int {
		rest, ok := parseFlags("open", &struct{}{}, args, sio)
		if !ok {
			return 2
		}
		if len(rest) == 0 {
			errf(sio, "open", "usage: open file|link...")
			return 2
		}
		status := 0
		var items []Opened
		for _, arg := range rest {
			item, err := s.toOpen(arg)
			if err != nil {
				status = errf(sio, "open", "%s: %s", arg, pathErr(err))
				continue
			}
			items = append(items, item)
		}
		if len(items) == 0 {
			return status
		}
		err := o.Open(s.ctx, items)
		switch {
		case err != nil && s.ctx.Err() != nil:
			return statusInterrupted
		case err != nil:
			for _, line := range strings.Split(err.Error(), "\n") {
				status = errf(sio, "open", "%s", line)
			}
		}
		return status
	})
}

// toOpen says what arg is. A file goes before a link, as its name can look like
// one, such as "a: b".
func (s *Shell) toOpen(arg string) (Opened, error) {
	real, err := realPath(s.path(arg))
	if err == nil {
		return Opened{Name: arg, Path: real}, nil
	}
	if arg == "" {
		return Opened{}, syscall.ENOENT
	}
	link, linkErr := url.Parse(arg)
	switch {
	case linkErr != nil || link.Scheme == "":
		return Opened{}, err
	case link.Scheme == "file":
		// Its path is absolute; file://localhost/tmp is /tmp.
		if real, err = realPath(link.Path); err != nil {
			return Opened{}, err
		}
		return Opened{Name: arg, Path: real}, nil
	}
	return Opened{Name: arg, Link: arg}, nil
}
