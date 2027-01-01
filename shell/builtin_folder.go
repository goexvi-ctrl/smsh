package shell

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// A Folder is a directory outside the app that its user has given it access to.
type Folder struct {
	Name    string // what addfolder calls it
	Path    string // where it really is
	Link    string // the symbolic link to it, as an absolute path
	Missing bool   // it cannot be reached at the moment
}

// Folders is how a host for which most directories are out of reach, such as an
// app on iOS, lets its user add some. Its methods are called from the goroutine
// of whatever shell runs addfolder, so they can be called at the same time.
type Folders interface {
	// Add asks the user for a folder, makes a link to it and remembers it. The
	// name is that for the link, and not that of a folder in List; if it is "",
	// Add takes the folder's own, and changes it if it is in use. If path is
	// not "" it is the absolute path at which to start asking, which may have
	// symbolic links in it and need not exist. What the user chooses counts,
	// wherever it is.
	//
	// Add returns when ctx is done, and then adds nothing. ctx is, or comes
	// from, the one that the host gave to SetContext. If the user chooses
	// nothing the error is ErrNoFolder.
	Add(ctx context.Context, name, path string) (Folder, error)

	// Release gives up the folder with a name from List: it removes the link and
	// ends the access, even if a shell is in it. It does nothing to the folder
	// itself, which may be missing.
	Release(name string) error

	// List returns the folders, in the order in which to show them. It is also
	// called to complete a word, and so must be quick and not look for them.
	List() []Folder
}

// ErrNoFolder is the error of Folders.Add if the user closes the dialog.
var ErrNoFolder = errors.New("no folder was chosen")

// folders is what RegisterFolders was given, or nil.
var folders Folders

// RegisterFolders adds the command addfolder, which uses f. Without it there is
// no such command. Like RegisterBuiltin it is for all shells, and to be called
// before starting any.
func RegisterFolders(f Folders) {
	folders = f
	reg("addfolder", "give the shell access to another folder", biAddFolder)
}

func biAddFolder(s *Shell, sio *IO, args []string) int {
	type addFolderOpts struct {
		List    bool   `getopt:"--list -l list the folders added, and where they are"`
		Path    string `getopt:"--path=PATH -p open the dialog at PATH"`
		Release bool   `getopt:"--release -r give up the folders named, which stay as they are"`
	}
	opts := &addFolderOpts{}
	rest, ok := parseFlags("addfolder", opts, args, sio)
	if !ok {
		return 2
	}
	usage := func() int {
		errf(sio, "addfolder", "usage: addfolder [-p path] [name] | addfolder -l | addfolder -r folder...")
		return 2
	}
	switch {
	case opts.List:
		if opts.Release || opts.Path != "" || len(rest) > 0 {
			return usage()
		}
		out := &textOut{sio: sio, cmd: "addfolder"}
		for _, f := range folders.List() {
			fmt.Fprintln(out, s.showFolder(f))
		}
		return out.finish(0)
	case opts.Release:
		if opts.Path != "" || len(rest) == 0 {
			return usage()
		}
		status := 0
		for _, arg := range rest {
			if s.ctx.Err() != nil {
				return statusInterrupted
			}
			name, ok := s.findFolder(arg)
			if !ok {
				status = errf(sio, "addfolder", "%s: not an added folder", arg)
			} else if err := folders.Release(name); err != nil {
				status = errf(sio, "addfolder", "%s: %v", arg, err)
			}
		}
		return status
	case len(rest) > 1:
		return usage()
	}

	name := ""
	if len(rest) == 1 {
		name = rest[0]
		if err := checkFolderName(name); err != nil {
			return errf(sio, "addfolder", "%s: %v", name, err)
		}
	}
	path := opts.Path
	if path != "" {
		// With its links, as the host may know more about them.
		var err error
		if path, err = s.logicalPath(path); err != nil {
			return errf(sio, "addfolder", "%s: %s", opts.Path, pathErr(err))
		}
	}
	f, err := folders.Add(s.ctx, name, path)
	switch {
	case err != nil && s.ctx.Err() != nil:
		return statusInterrupted
	case err != nil:
		return errf(sio, "addfolder", "%v", err)
	}
	fmt.Fprintln(sio.out, s.showFolder(f))
	return 0
}

// checkFolderName says what is wrong with a name for a new folder, before the
// user is asked to choose one.
func checkFolderName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("not a name for a folder")
	case strings.Contains(name, "/"):
		return errors.New("a name cannot have a / in it; -p says where to look")
	case strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("a name cannot have control characters in it")
	}
	for _, f := range folders.List() {
		if typedForm(f.Name) == typedForm(name) {
			return errors.New("there is a folder with this name; give it up first with -r")
		}
	}
	return nil
}

// showFolder returns a line about f: the way to it, from the home directory if
// it is there, and where it leads.
func (s *Shell) showFolder(f Folder) string {
	name := f.Link
	if name == "" {
		name = f.Name
	}
	if home, _ := s.getVar("HOME"); home != "" {
		if below, ok := strings.CutPrefix(samePath(name), strings.TrimSuffix(samePath(home), "/")+"/"); ok {
			name = "~/" + below
		}
	}
	line := name + " -> " + f.Path
	if f.Missing {
		line += " (cannot be reached)"
	}
	return line
}

// findFolder returns the name of the folder that the user means by arg: its
// name, its link or where it is. It goes by the text, as the folder may be
// missing, and only if that is not enough by where links lead.
func (s *Shell) findFolder(arg string) (name string, ok bool) {
	list := folders.List()
	trimmed := strings.TrimRight(arg, "/") // Tab adds one
	for _, f := range list {
		if typedForm(f.Name) == typedForm(trimmed) {
			return f.Name, true
		}
	}
	if trimmed == "" {
		return "", false
	}
	path, err := s.logicalPath(arg)
	if err != nil {
		return "", false
	}
	is := func(path string) bool {
		for _, f := range list {
			if f.Link != "" && samePath(f.Link) == samePath(path) || samePath(f.Path) == samePath(path) {
				name = f.Name
				return true
			}
		}
		return false
	}
	if is(path) {
		return name, true
	}
	if real, err := realPath(path); err == nil && is(real) {
		return name, true
	}
	return "", false
}

// samePath returns the absolute path in the one form of those that Apple's
// systems have for it: /var, /tmp and /etc are in /private.
func samePath(path string) string {
	path = typedForm(filepath.Clean(path))
	if short, ok := strings.CutPrefix(path, "/private"); ok && movedToPrivate(short) {
		return short
	}
	return path
}

func movedToPrivate(path string) bool {
	top, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	return strings.HasPrefix(path, "/") && (top == "var" || top == "tmp" || top == "etc")
}

// completeFolder completes an argument of addfolder, given the words before it.
// Only -p and -r take something that exists.
func (s *Shell) completeFolder(w typedWord, before []string) Completion {
	if n := len(before); n > 0 && (before[n-1] == "-p" || before[n-1] == "--path") {
		return s.completeFile(w, true, false, true)
	}
	release := false
	for _, word := range before {
		release = release || word == "-r" || word == "--release"
	}
	if !release || folders == nil {
		return Completion{}
	}
	c := choices{}
	for _, f := range folders.List() {
		if !strings.Contains(w.text, "/") {
			if name := typedForm(f.Name); strings.HasPrefix(name, w.text) {
				c[name] = ""
			}
			continue
		}
		for _, path := range []string{f.Link, f.Path} {
			if path == "" {
				continue
			}
			short := samePath(path)
			for _, form := range []string{short, "/private" + short} {
				if strings.HasPrefix(form, w.text) && (form == short || movedToPrivate(short)) {
					c[form] = ""
					break
				}
			}
		}
	}
	return c.completion(w.text, w.quote)
}
