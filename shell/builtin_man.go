package shell

import (
	"embed"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

func init() {
	reg("man", "display online manual pages", biMan)
	own, err := fs.Sub(ownPages, "man")
	if err != nil {
		panic(err)
	}
	RegisterManual(own)
}

//go:embed man/*.md
var ownPages embed.FS

// pageNames has the names of the pages, and so of their files, for the commands and
// reserved words for which that is not their own name.
var pageNames = map[string]string{
	":": "colon", // Go neither embeds a file ":.md" nor allows one in a module

	// These are the same commands.
	".":       "source",
	"[":       "test",
	"typeset": "local",

	// These are words of a statement that has a page.
	"then":  "if",
	"elif":  "if",
	"else":  "if",
	"fi":    "if",
	"do":    "for",
	"done":  "for",
	"until": "while",
	"esac":  "case",
}

// manuals are where man looks for a page, in this order.
var manuals []fs.FS

// pageOf returns the name of the page of a command or reserved word, if it has one.
func pageOf(name string) string {
	if page, ok := pageNames[name]; ok {
		return page
	}
	return name
}

// RegisterManual tells man where there are manual pages, besides those of this
// package: in the top directory of pages, which can be os.DirFS of a directory or
// an embed.FS. The page called name is the file name.md, except for
// those in pageNames. The manual page of man says what can be in one. Its first line
// is "# name - description", with the description given to RegisterBuiltin.
//
// It can be called several times. If a page is in more than one place, man shows
// that of the last call, so a host can replace a page of this package. Like
// RegisterBuiltin it is for all shells, and to be called before starting any.
func RegisterManual(pages fs.FS) {
	manuals = slices.Insert(manuals, 0, pages)
}

func biMan(s *Shell, sio *IO, args []string) int {
	type manOpts struct {
		Width string `getopt:"-w=COLUMNS longest line (default the width of the screen, or 80)"`
	}
	opts := &manOpts{}
	names, ok := parseFlags("man", opts, args, sio)
	if !ok {
		return 2
	}
	if len(names) == 0 {
		errf(sio, "man", "usage: man [-w columns] name...")
		return 2
	}
	width := s.manWidth()
	if opts.Width != "" {
		var err error
		if width, err = parseCount(opts.Width, maxFoldWidth); err != nil {
			errf(sio, "man", "bad width: %v", err)
			return 2
		}
	}

	onScreen := s.term != nil && s.term.Is(rawWriter(sio.out))
	status := 0
	var pages []string
	for _, name := range names {
		src, err := s.manPage(name)
		if errors.Is(err, fs.ErrNotExist) && !strings.Contains(name, "/") {
			status = errf(sio, "man", "no page for %s", name)
		} else if err != nil {
			status = errf(sio, "man", "%s: %s", name, pathErr(err))
		} else if onScreen && s.opts.Manview && opts.Width == "" && !strings.Contains(name, "/") && s.showPage(sio.out, pageOf(name)) {
			// The terminal has it, and man does not wait until the user has read it.
		} else if onScreen && s.ctx.Err() != nil {
			return statusInterrupted
		} else {
			pages = append(pages, renderPage(strings.TrimSuffix(path.Base(name), ".md"), src, width))
		}
	}
	if len(pages) == 0 {
		return status
	}
	text := strings.Join(pages, "\n\n")

	// A host without more shows its text in a view that scrolls.
	if more := builtinTab["more"]; more != nil && onScreen {
		return max(status, more.fn(s, &IO{in: strings.NewReader(text), out: sio.out, err: sio.err}, nil))
	}
	out := &textOut{sio: sio, cmd: "man"}
	out.Write([]byte(text))
	return out.finish(status)
}

// manWidth is the width of the screen, even if the output does not go there but,
// say, to grep, whose output may.
func (s *Shell) manWidth() int {
	if s.term != nil {
		if _, columns := s.term.Size(); columns > 0 {
			return columns
		}
	}
	return 80
}

// manPage returns the source of a page. A name with a slash is that of a file.
func (s *Shell) manPage(name string) (string, error) {
	if strings.Contains(name, "/") {
		return s.readFile(name)
	}
	return ManualPage(name)
}

// ManualPage returns the Markdown of the manual page that man shows for a command or
// reserved word: for "[", the page test. If there is none, the error is
// fs.ErrNotExist.
//
// It is for a host that shows pages in its own way, and that can follow the links in
// them. A link without a scheme to a file .md, such as grep.md#patterns, leads to the
// page with the name of the file, whatever directory the link has.
func ManualPage(name string) (string, error) {
	if strings.Contains(name, "/") {
		return "", fs.ErrNotExist
	}
	name = pageOf(name)
	for _, pages := range manuals {
		src, err := fs.ReadFile(pages, name+".md")
		if !errors.Is(err, fs.ErrNotExist) {
			return string(src), err
		}
	}
	return "", fs.ErrNotExist
}

// ManualPages returns the names of all pages, sorted, for ManualPage. Names that share
// the page of another, such as "[", are not in it. Pages of commands that only a host
// registers are, even if it has not.
func ManualPages() []string {
	var names []string
	for _, pages := range manuals {
		entries, _ := fs.ReadDir(pages, ".")
		for _, e := range entries {
			if name, ok := strings.CutSuffix(e.Name(), ".md"); ok && !e.IsDir() {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// manNames are the names that start with prefix of the commands and reserved words
// with a page.
func manNames(prefix string) choices {
	c := choices{}
	for _, name := range ManualPages() {
		if strings.HasPrefix(name, prefix) {
			c[name] = ""
		}
	}
	delete(c, pageNames[":"]) // that is no command
	for name := range pageNames {
		if strings.HasPrefix(name, prefix) {
			c[name] = ""
		}
	}
	return c
}
