package shell

import (
	"errors"
	"io/fs"
	"maps"
	"math/rand"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	"github.com/goexvi-ctrl/smsh/shell/textfmt"
)

func TestRenderPage(t *testing.T) {
	const src = "# The `greet` *command*\r\n" + `
One paragraph,
on two lines   that is *long* enough to wrap.
- an item that is long enough to wrap too
- another
  that goes on

* apart

9. nine
10. ten that is also long enough to wrap

> A note that is long enough to
> wrap.

## Options and ` + "`-x`" + `
| Option | Meaning |
|---|:--|
| a \| b | ` + "`c \\| d`" + ` |
| | |
| -n | says hello to that name, and to others |

### Smaller

` + "```sh" + `
	tab *stays*  # and this line is longer than the width

  two
` + "```" + `
The end.

| Both columns are long | So rows need something between them |
| one | two |
| three | four |
`
	const want = `The ` + "`greet` *command*" + `
═════════════════════

    One paragraph, on two lines that is
    long enough to wrap.
    • an item that is long enough to
      wrap too
    • another that goes on

    • apart

     9. nine
    10. ten that is also long enough to
        wrap

    │ A note that is long enough to
    │ wrap.

Options and -x
    Option  Meaning
    ──────  ────────────────────────────
    a | b   c | d
    -n      says hello to that name, and
            to others

  Smaller
                tab *stays*  # and this line is longer than the width

          two

    The end.

    Both columns are   So rows need
    long               something between
                       them
    ─────────────────  ─────────────────
    one                two

    three              four
`
	got := renderPage("greet", src, 40)
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range max(len(wantLines), len(gotLines)) {
		if i >= len(gotLines) || i >= len(wantLines) || gotLines[i] != wantLines[i] {
			t.Errorf("line %d differs; the page is\n%s", i+1, got)
			break
		}
	}
}

func TestPageInline(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"**a** *b* `c` _d_ __e__ ***f***", "a b c d e f"},
		{"*a**b**c* **bold *both* x** *(*in*)*", "abc bold both x (in)"},
		{"2*3*4 a * b * c x_y_z **open", "234 a * b * c x_y_z **open"},
		{"*foo *bar** **\"q\"**b", "foo bar **\"q\"**b"},
		{"`*a* \\n &amp; [x](y)`", "*a* \\n &amp; [x](y)"},
		{"`` c`d `` ` x ` ``` open `", "c`d x ``` open `"},
		{`\* \q \\ \`, `* \q \ \`},
		{"&amp; &copy; &nope; & &#65; AT&T", "& © &nope; & A AT&T"},
		{"<br> <https://go.dev> <me@example.com>", "<br> https://go.dev me@example.com"},
		{"[Go](https://go.dev) [go.dev](https://go.dev/)", "Go (https://go.dev) go.dev"},
		{"![a picture](a.png)!", "a picture!"},
		{"[`vi`](vi.md) [the editor](../man/vi.md#keys)", "vi the editor (man vi)"},
		{"[above](here.md#top) [above](#top)", "above above"},
		{"[a](https://x.org/a.md) [b](a.txt) [c](.md)", "a (https://x.org/a.md) b (a.txt) c (.md)"},
		{"[a [b] c](https://x.org/a_(b)_c \"title\")", "a [b] c (https://x.org/a_(b)_c)"},
		{"*[in *link*](https://x.org)* [t][ref] [", "in link (https://x.org) [t][ref] ["},
	} {
		p := &pageWriter{name: "here"}
		if got := p.inline(tc.src); got != tc.want {
			t.Errorf("%q is %q, not %q", tc.src, got, tc.want)
		}
	}
}

// Whatever a page has in it, man does not fail, and no line outside a code block
// is longer than it can be.
func TestRenderAnything(t *testing.T) {
	parts := []string{
		"#", "##", "###", " ", " ", "\n", "\n", "- ", "1. ", "12. ", ">", "|", "|", `\`, "`", "*", "**", "_",
		"[", "]", "(", ")", "](", "!", "<", "&amp;", "x.md", "word", "a", "é", "e\u0301", "漢字", "👩‍👩‍👧", "\xff", "\t", "---",
	}
	r := rand.New(rand.NewSource(1))
	for range 20000 {
		var b strings.Builder
		for range r.Intn(40) {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		src := b.String()
		width := 1 + r.Intn(50)
		for _, line := range strings.Split(renderPage("x", src, width), "\n") {
			// Each column of a table gets at least one place, and a character can
			// take two.
			if n := textfmt.Width(line); n > width && width > 20 && strings.Count(src, "|") < 4 && !strings.Contains(src, "```") {
				t.Fatalf("width %d: a line of %d in the page %q: %q", width, n, src, line)
			}
		}
	}
}

// pageFaults returns what is wrong with a page that man would not report. exists says
// whether a file that the page links to exists, and has the heading.
func pageFaults(src string, exists func(file, anchor string) bool) []string {
	var faults []string
	title, blocks := parsePage(src)
	if title == "" || len(blocks) == 0 {
		faults = append(faults, "no title or no text")
	}
	if strings.Contains(src, "\r") || strings.HasPrefix(src, "\uFEFF") || strings.Count(src, "```")%2 != 0 {
		faults = append(faults, "a carriage return, a byte order mark or an open code block")
	}
	links := regexp.MustCompile(`\]\(([^)#]*)#?([^)]*)\)`)
	anchors := pageAnchors(blocks)
	if sorted := slices.Sorted(slices.Values(anchors)); len(slices.Compact(sorted)) != len(anchors) {
		faults = append(faults, "two headings have the same anchor")
	}
	for _, b := range blocks {
		if b.kind == codeBlock {
			continue
		}
		if b.kind == tableBlock {
			rows := tableCells(b.lines)
			for _, row := range rows {
				if len(row) != len(rows[0]) {
					faults = append(faults, "the rows of a table differ: "+strings.Join(row, "|"))
				}
			}
		}
		text := regexp.MustCompile("`[^`]*`").ReplaceAllString(strings.Join(b.lines, " "), "")
		for _, link := range links.FindAllStringSubmatch(text, -1) {
			if !strings.HasPrefix(link[1], "https:") && !exists(link[1], link[2]) {
				faults = append(faults, "a bad link: "+link[0])
			}
		}
	}
	return faults
}

func pageAnchors(blocks []pageBlock) []string {
	var anchors []string
	for _, b := range blocks {
		if b.kind == headingBlock {
			text := strings.ToLower((&pageWriter{}).inline(b.lines[0]))
			text = strings.NewReplacer("'", "", "’", "").Replace(text)
			words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
			anchors = append(anchors, strings.Join(words, "-"))
		}
	}
	return anchors
}

// The pages of this package and of netcmd keep to the rules, and fit any screen.
func TestOwnPages(t *testing.T) {
	own, err := fs.Glob(ownPages, "man/*.md")
	if err != nil || len(own) == 0 {
		t.Fatal(own, err)
	}
	files := os.DirFS(".")
	network, err := fs.Glob(files, "netcmd/man/*.md")
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		src, _ := fs.ReadFile(files, name)
		return string(src)
	}

	// The commands that only a host registers are there for their descriptions.
	always, wasFolders := maps.Clone(builtinTab), folders
	defer func() { builtinTab, folders = always, wasFolders }()
	RegisterFolders(nil)
	RegisterClipboard(nil)
	RegisterOpener(nil)
	ofHosts := regexp.MustCompile(`(?m)^[^#\s]+`).FindAllString(read("man/HOST-COMMANDS.txt"), -1)

	for _, name := range slices.Concat(own, network) {
		src := read(name)
		first, _, _ := strings.Cut(src, "\n")
		command := strings.TrimSuffix(path.Base(name), ".md")
		if command == pageNames[":"] {
			command = ":"
		}
		if slices.Contains(network, name) {
			// The tests of netcmd compare its first line.
		} else if reservedWord[command] {
			// help has no description of it.
			if !strings.HasPrefix(first, "# "+command+" - ") {
				t.Errorf("%s starts with %q", name, first)
			}
		} else if b := builtinTab[command]; b == nil || always[command] == nil && !slices.Contains(ofHosts, command) {
			t.Errorf("%s: there is no such command, or only if a host registers it, and man/HOST-COMMANDS.txt does not say so", name)
		} else if want := "# " + command + " - " + b.desc; first != want {
			t.Errorf("%s starts with %q, and not as help has it, %q", name, first, want)
		}
		exists := func(file, anchor string) bool {
			file = path.Join(path.Dir(name), file) // where other readers of Markdown look
			_, blocks := parsePage(read(file))
			return linkedPage(file) != "" && len(blocks) > 0 &&
				(anchor == "" || slices.Contains(pageAnchors(blocks), anchor))
		}
		for _, fault := range pageFaults(src, exists) {
			t.Errorf("%s: %s", name, fault)
		}
		_, blocks := parsePage(src)
		code := map[string]bool{}
		for _, b := range blocks {
			if b.kind == codeBlock {
				for _, line := range b.lines {
					code[strings.TrimSpace(line)] = true
				}
			}
		}
		for _, width := range []int{30, 40, 80, 200} {
			page := renderPage("x", src, width)
			for _, line := range strings.Split(page, "\n") {
				if textfmt.Width(line) > width && !code[strings.TrimSpace(line)] {
					t.Errorf("%s: longer than %d: %q", name, width, line)
				}
			}
		}
	}
}

// Every reserved word but a punctuation mark has a page, and every page in pageNames
// exists.
func TestPageNames(t *testing.T) {
	names := maps.Clone(pageNames)
	for word := range reservedWord {
		if unicode.IsLetter(rune(word[0])) && names[word] == "" {
			names[word] = word
		}
	}
	for name, page := range names {
		if _, err := fs.Stat(ownPages, "man/"+page+".md"); err != nil {
			t.Errorf("man %s: %v", name, err)
		}
	}
}

// registerManual is RegisterManual until the end of the test.
func registerManual(t *testing.T, pages fs.FS) {
	was := slices.Clone(manuals)
	t.Cleanup(func() { manuals = was })
	RegisterManual(pages)
}

func TestMan(t *testing.T) {
	page := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	words := strings.Repeat("word ", 40)
	registerManual(t, fstest.MapFS{"one.md": page("first"), "both.md": page("old"), "sub/deep.md": page("deep")})
	registerManual(t, fstest.MapFS{"both.md": page("new"), "words.md": page(words), "bad.md/x": page("")})
	dir := tempDir(t)
	os.WriteFile(dir+"/mine.md", []byte("# Mine\n\nSee [it](mine.md)."), 0o666)
	sh := inDir(t, dir)
	for _, tc := range []struct{ src, want string }{
		{"man one", "    first\n"},
		{"man both", "    new\n"},
		{"man : | head -n 1", ": - null command\n"},
		{"man [ | head -n 1", "test - evaluate a conditional expression\n"},
		{"man . | head -n 1", "source - run a script in the current shell\n"},
		{"man typeset | head -n 1", "local - declare function-local variables\n"},
		{"man one both", "    first\n\n\n    new\n"},
		{"man ./mine.md", "Mine\n════\n\n    See it.\n"},
		{"man one two both; echo $?", "man: no page for two\n    first\n\n\n    new\n1\n"},
		{"man ./none.md; echo $?", "man: ./none.md: no such file or directory\n1\n"},
		{"man bad >/dev/null 2>&1; echo $?", "1\n"},
		{"man ../secret sub/../one 2>&1 | grep -c 'no such'; man ..", "2\nman: no page for ..\n"},
		{"man; echo $?", "man: usage: man [-w columns] name...\n2\n"},
		{"man -w 0 one; echo $?", "man: bad width: \"0\" is not a number from 1 to 1000000\n2\n"},
		{"man -w 10 one; man -w '' one", " first\n    first\n"},
		{"echo $(man words | head -n 1 | wc -c)", "79\n"},
		{"echo $(man -w 40 words | head -n 1 | wc -c)", "39\n"},
	} {
		if got := output(sh, tc.src); got != tc.want {
			t.Errorf("%s prints %q, not %q", tc.src, got, tc.want)
		}
	}
	if got := output(sh, "man man"); !strings.HasPrefix(got, "man - display online manual pages\n"+strings.Repeat("═", 33)+"\n\n    man shows the manual page of a command, or") {
		t.Errorf("man man prints %.100q", got)
	}
}

// A host can get the pages that man shows.
func TestManualPage(t *testing.T) {
	registerManual(t, fstest.MapFS{
		"more.md": &fstest.MapFile{Data: []byte("mine")}, "greet.md": &fstest.MapFile{Data: []byte("hello")},
		"none.md/x": &fstest.MapFile{}, "notes.txt": &fstest.MapFile{},
	})
	names := ManualPages()
	if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("not sorted, or not once each: %q", names)
	}
	for _, name := range []string{"colon", "greet", "if", "more", "pbcopy", "test"} {
		if !slices.Contains(names, name) {
			t.Errorf("there is no %s in %q", name, names)
		}
	}
	for _, name := range []string{"[", "none", "notes", "notes.txt"} {
		if slices.Contains(names, name) {
			t.Errorf("%s is in %q", name, names)
		}
	}
	for _, name := range names {
		if src, err := ManualPage(name); err != nil || src == "" {
			t.Errorf("%s: %q, %v", name, src, err)
		}
	}
	test, _ := ManualPage("test")
	for name, want := range map[string]string{"more": "mine", "greet": "hello", "[": test} {
		if src, err := ManualPage(name); err != nil || src != want {
			t.Errorf("%s: %.50q, %v", name, src, err)
		}
	}
	for _, name := range []string{"nosuch", "./greet.md", "man/ls", "..", ""} {
		if src, err := ManualPage(name); src != "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %.50q, %v", name, src, err)
		}
	}
}

func TestManTerminal(t *testing.T) {
	registerManual(t, fstest.MapFS{"long.md": &fstest.MapFile{Data: []byte(strings.Repeat("word word word\n\n", 9))}})
	keys := 0
	term := &fakeTerm{t: t, lines: 5, columns: 12, next: func(f *fakeTerm) string {
		if keys++; keys == 1 && f.screen() != " word word\n word\n\n word word\n{--More--}" {
			t.Errorf("the screen is %q", f.screen())
		}
		return "q"
	}}
	if errs, status := runMore(term, t.TempDir(), "man long"); errs != "" || status != 0 || keys != 1 {
		t.Errorf("man has status %d, %q and read %d keys", status, errs, keys)
	}

	term.next = func(*fakeTerm) string { return "^C" }
	if errs, status := runMore(term, t.TempDir(), "man long"); errs != "" || status != statusInterrupted {
		t.Errorf("after an interrupt man has status %d, %q", status, errs)
	}

	// The width is that of the screen in a pipe too, but there is no paging.
	term.next = func(*fakeTerm) string { t.Error("a key was read"); return "q" }
	term.rows = nil
	if runMore(term, t.TempDir(), "man long | head -n 3"); term.screen() != " word word\n word\n\n" {
		t.Errorf("in a pipe man prints %q", term.screen())
	}
	more := builtinTab["more"]
	defer func() { builtinTab["more"] = more }()
	UnregisterBuiltin("more")
	term.lines, term.rows = 100, nil
	if runMore(term, t.TempDir(), "man long"); len(term.rows) != 27 {
		t.Errorf("without more man prints %d rows", len(term.rows))
	}
}
