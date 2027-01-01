package shell

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeClipboard struct {
	text string
	err  error
	wait chan struct{} // closed when Paste waits for a user who does nothing
	pane any           // what the context says of paneKey
}

func (c *fakeClipboard) Copy(ctx context.Context, text string) error {
	c.pane = ctx.Value(paneKey{})
	if c.err == nil {
		c.text = text
	}
	return c.err
}

func (c *fakeClipboard) Paste(ctx context.Context) (string, error) {
	c.pane = ctx.Value(paneKey{})
	if c.wait != nil {
		close(c.wait)
		select {}
	}
	return c.text, c.err
}

func withClipboard(t *testing.T) (*Shell, *fakeClipboard) {
	c := &fakeClipboard{}
	RegisterClipboard(c)
	t.Cleanup(func() {
		UnregisterBuiltin("pbcopy")
		UnregisterBuiltin("pbpaste")
	})
	return inDir(t, tempDir(t)), c
}

func TestClipboard(t *testing.T) {
	sh, c := withClipboard(t)
	for _, tc := range []struct{ src, before, after, want string }{
		{"echo one | pbcopy; echo $?", "old", "one\n", "0\n"},
		{"printf 'Grüße\\n\\n' | pbcopy", "old", "Grüße\n\n", ""},
		{"printf 'a\\0b' | pbcopy", "old", "a\x00b", ""},
		{"pbcopy </dev/null", "old", "", ""},
		{"pbpaste; echo $?", "no new line", "no new line", "no new line0\n"},
		{"pbpaste | wc -c | tr -d ' '", "", "", "0\n"},
		{"pbpaste | tr a-z A-Z | pbcopy", "abc", "ABC", ""},
		{"printf '\\377' | pbcopy; echo $?", "old", "old", "pbcopy: not UTF-8 text\n1\n"},
		{"pbcopy file; echo $?", "old", "old", "pbcopy: usage: pbcopy\n2\n"},
		{"pbpaste file; echo $?", "old", "old", "pbpaste: usage: pbpaste\n2\n"},
	} {
		c.text = tc.before
		if got := output(sh, tc.src); got != tc.want || c.text != tc.after {
			t.Errorf("%s\n got %q, clipboard %q\nwant %q, clipboard %q", tc.src, got, c.text, tc.want, tc.after)
		}
	}

	c.text = "old"
	var out lockedBuilder
	sh.Run("pbcopy", NewIO(strings.NewReader(strings.Repeat("a", clipboardLimit+1)), &out, &out))
	if out.String() != "pbcopy: more than 16 MB\n" || sh.Status() != 1 || c.text != "old" {
		t.Errorf("too much: %q, status %d", out.String(), sh.Status())
	}
	sh.Run("pbcopy", NewIO(strings.NewReader(strings.Repeat("a", clipboardLimit)), &out, &out))
	if sh.Status() != 0 || len(c.text) != clipboardLimit {
		t.Errorf("as much as it takes: status %d, %d bytes", sh.Status(), len(c.text))
	}

	sh.SetContext(context.WithValue(context.Background(), paneKey{}, "pane 1"))
	for _, src := range []string{"echo a | pbcopy", "pbpaste"} {
		c.pane = nil
		if output(sh, src); c.pane != "pane 1" {
			t.Errorf("%s: the context is of pane %v", src, c.pane)
		}
	}

	c.err = errors.New("not allowed")
	if got := output(sh, "echo a | pbcopy; echo $?; pbpaste; echo $?"); got != "pbcopy: not allowed\n1\npbpaste: not allowed\n1\n" {
		t.Errorf("refused: %q", got)
	}
}

func TestPasteInterrupt(t *testing.T) {
	sh, c := withClipboard(t)
	c.wait = make(chan struct{})
	go func() {
		<-c.wait
		sh.Interrupt()
	}()
	done := make(chan string)
	go func() { done <- output(sh, "pbpaste; echo more") }()
	select {
	case got := <-done:
		if got != "" || sh.Status() != 130 {
			t.Errorf("%q, status %d", got, sh.Status())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("^C does not end it")
	}
}

// What was read before the ^C is not what was to be copied.
func TestCopyInterrupt(t *testing.T) {
	sh, c := withClipboard(t)
	c.text = "old"
	time.AfterFunc(200*time.Millisecond, func() { sh.Interrupt() })
	output(sh, "{ echo part; sleep 30; } | pbcopy")
	if sh.Status() != 130 || c.text != "old" {
		t.Errorf("status %d, clipboard %q", sh.Status(), c.text)
	}
}
