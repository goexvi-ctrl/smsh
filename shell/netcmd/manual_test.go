package netcmd

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// The pages are those of commands of this package, man finds them, and they begin
// with the description that help shows. TestOwnPages of package shell looks at the
// rest of them.
func TestPages(t *testing.T) {
	names, err := fs.Glob(ownPages, "man/*.md")
	if err != nil {
		t.Fatal(err)
	}
	sh, _ := newShell(t)
	help := printed(sh, "help")
	for _, name := range names {
		command := strings.TrimSuffix(strings.TrimPrefix(name, "man/"), ".md")
		desc := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(command) + ` +(.*)$`).FindStringSubmatch(help)
		if desc == nil {
			t.Errorf("%s: there is no such command", name)
			continue
		}
		title := command + " - " + desc[1]
		src, _ := ownPages.ReadFile(name)
		if first, _, _ := strings.Cut(string(src), "\n"); first != "# "+title {
			t.Errorf("%s starts with %q, and not as help has it, %q", name, first, "# "+title)
		}
		if got := printed(sh, "man -w 200 "+command); !strings.HasPrefix(got, title+"\n") {
			t.Errorf("man %s prints %.100q", command, got)
		}
	}
}
