package netcmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

func TestMain(m *testing.M) {
	// What the one who runs the tests has set is not for them.
	for _, name := range []string{"http_proxy", "https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY", "no_proxy", "NO_PROXY"} {
		os.Unsetenv(name)
	}
	wgetPause = time.Millisecond
	Register()
	os.Exit(m.Run())
}

// The stages of a pipeline write at the same time.
type lockedBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuilder) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuilder) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// newShell returns a shell in an empty directory, which is its HOME too.
func newShell(t *testing.T) (*shell.Shell, string) {
	t.Helper()
	dir := t.TempDir()
	sh := shell.New()
	if err := sh.SetDir(dir); err != nil {
		t.Fatal(err)
	}
	sh.Export("HOME", dir)
	return sh, dir
}

// printed runs src and returns what it prints, errors too.
func printed(sh *shell.Shell, src string) string {
	var b lockedBuilder
	sh.Run(src, shell.NewIO(nil, &b, &b))
	return b.String()
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Error(err)
	}
	return string(data)
}

// names returns what is in dir.
func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return strings.Join(all, " ")
}

// A case is a command line and all that it prints, with the status at the end.
type testCase struct{ src, want string }

func runCases(t *testing.T, sh *shell.Shell, server string, cases []testCase) {
	t.Helper()
	for _, tc := range cases {
		got := printed(sh, strings.ReplaceAll(tc.src, "URL", server)+"\necho $?")
		if got = strings.ReplaceAll(got, server, "URL"); got != tc.want {
			t.Errorf("%s\nprints %q\n   not %q", tc.src, got, tc.want)
		}
	}
}

// stops checks that an interrupt ends src soon after ready is closed.
func stops(t *testing.T, sh *shell.Shell, src string, ready <-chan struct{}) {
	t.Helper()
	done := make(chan int)
	go func() { done <- sh.Run(src, shell.NewIO(nil, nil, nil)) }()
	<-ready
	sh.Interrupt()
	select {
	case status := <-done:
		if status != statusInterrupted {
			t.Errorf("%s: status %d after an interrupt", src, status)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: an interrupt does not stop it", src)
	}
}

// A keyboard is a terminal with what the user types.
type keyboard struct {
	lockedBuilder // the screen
	typed         string
	in            io.Reader
	held          bool
}

func (k *keyboard) Is(stream any) bool { return stream == any(k) || stream == k.in }
func (k *keyboard) Size() (int, int)   { return 24, 80 }
func (k *keyboard) release()           { k.held = false }
func (k *keyboard) Keys() (io.Reader, func(), error) {
	if k.held {
		return nil, nil, errors.New("in use")
	}
	k.held = true
	return strings.NewReader(k.typed), k.release, nil
}

func TestAskPassword(t *testing.T) {
	for _, tc := range []struct{ typed, want, err string }{
		{"secret\r", "secret", ""},
		{"sex\x7fcreé\x7ft\n", "secret", ""},
		{"wrong\x15right\r", "right", ""},
		{"\r", "", ""},
		{"\x04", "", "EOF"},
		{"ab\x03", "", "interrupted"},
	} {
		sh, _ := newShell(t)
		k := &keyboard{typed: tc.typed}
		sh.SetTerminal(k)
		c := &command{name: "x", sh: sh, ctx: context.Background(), err: k}
		got, err := c.askPassword("Password: ")
		if got != tc.want || err == nil && tc.err != "" || err != nil && err.Error() != tc.err {
			t.Errorf("%q gives %q, %v", tc.typed, got, err)
		}
		if k.held || k.String() != "Password: \n" {
			t.Errorf("%q: held %v, screen %q", tc.typed, k.held, k.String())
		}
	}
	sh, _ := newShell(t)
	if _, err := (&command{sh: sh}).askPassword(""); err != errNoTerminal {
		t.Errorf("without a terminal: %v", err)
	}
}

func TestNetrc(t *testing.T) {
	const data = `# machine no login no password no
machine a.com login ann password "two words"
macdef init
machine trap login x password y

machine b.com
	login bob
	account z
	password b#b
machine c.com password only
default login anyone password "q\"q"
`
	for _, tc := range []struct{ host, user, password string }{
		{"a.com", "ann", "two words"},
		{"A.com", "ann", "two words"},
		{"b.com", "bob", "b#b"},
		{"c.com", "", "only"},
		{"trap", "anyone", `q"q`},
		{"no", "anyone", `q"q`},
	} {
		user, password, ok := parseNetrc(data, tc.host)
		if user != tc.user || password != tc.password || !ok {
			t.Errorf("%s: %q %q %v", tc.host, user, password, ok)
		}
	}
	for _, data := range []string{"", "machine", "machine a.com login", `password "x`} {
		if _, _, ok := parseNetrc(data, "b.com"); ok {
			t.Errorf("%q has b.com", data)
		}
	}
}

// The manual lists the commands.
func TestManual(t *testing.T) {
	data, err := os.ReadFile("../../MANUAL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(data), "\n## The commands\n")
	for _, name := range []string{"cookies", "curl", "ftp", "telnet", "wget"} {
		if !regexp.MustCompile("(?m)^\\|[^|]*`" + name + "[ `]").MatchString(list) {
			t.Errorf("MANUAL.md does not list %s", name)
		}
	}
}
