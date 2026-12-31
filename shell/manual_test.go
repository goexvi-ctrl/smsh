package shell

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The examples of MANUAL.md that show their output print it, and nothing else.
func TestManual(t *testing.T) {
	data, err := os.ReadFile("../MANUAL.md")
	if err != nil {
		t.Fatal(err)
	}
	manual := string(data)
	blocks := regexp.MustCompile("(?s)```sh\n(.*?)```\n\nprints\n\n```text\n(.*?)```\n").FindAllStringSubmatchIndex(manual, -1)
	if n := strings.Count(manual, "```sh\n"); len(blocks) != n || n == 0 {
		t.Fatalf("%d of %d examples show their output", len(blocks), n)
	}
	for _, b := range blocks {
		script, want := manual[b[2]:b[3]], manual[b[4]:b[5]]
		t.Chdir(t.TempDir())
		var out, errs strings.Builder
		sio := NewIO(nil, &out, &errs)
		sh := New()
		sh.Run(script, sio)
		sh.RunExitTrap(sio)
		if out.String() != want || errs.Len() > 0 {
			t.Errorf("MANUAL.md:%d prints %q, stderr %q, not %q",
				strings.Count(manual[:b[0]], "\n")+1, out.String(), errs.String(), want)
		}
	}
}

// The manual lists every command.
func TestManualCommands(t *testing.T) {
	data, err := os.ReadFile("../MANUAL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(data), "\n## The commands\n")
	for _, name := range Builtins() {
		if !regexp.MustCompile("(?m)^\\|[^|]*`" + regexp.QuoteMeta(name) + "[ `]").MatchString(list) {
			t.Errorf("MANUAL.md does not list %s", name)
		}
	}
}
