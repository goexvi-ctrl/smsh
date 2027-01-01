package shell

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// fakeOpener can show all but what has "bad" in its name.
type fakeOpener struct {
	opened []string
	wait   chan struct{} // closed when Open waits for what never comes
	pane   any
}

func (o *fakeOpener) Open(ctx context.Context, items []Opened) error {
	o.pane = ctx.Value(paneKey{})
	if o.wait != nil {
		close(o.wait)
		<-ctx.Done()
		return ctx.Err()
	}
	var errs []error
	for _, i := range items {
		if strings.Contains(i.Name, "bad") {
			errs = append(errs, fmt.Errorf("%s: cannot show it", i.Name))
			continue
		}
		o.opened = append(o.opened, fmt.Sprintf("<%s|%s|%s>", i.Name, i.Path, i.Link))
	}
	return errors.Join(errs...)
}

func withOpener(t *testing.T) (*Shell, *fakeOpener, string) {
	o := &fakeOpener{}
	RegisterOpener(o)
	t.Cleanup(func() { UnregisterBuiltin("open") })
	dir := tempDir(t)
	return inDir(t, dir), o, dir
}

func TestOpen(t *testing.T) {
	sh, o, dir := withOpener(t)
	if got := output(sh, "mkdir sub; echo >a.pdf; echo >'b c.md'; echo >mailto:x; echo >bad.png; echo >-x; ln -s ../a.pdf sub/link.pdf"); got != "" {
		t.Fatal(got)
	}
	for _, tc := range []struct{ src, opened, want string }{
		{"open a.pdf", "<a.pdf|DIR/a.pdf|>", "0\n"},
		{"open a.pdf 'b c.md'", "<a.pdf|DIR/a.pdf|><b c.md|DIR/b c.md|>", "0\n"},
		{"open -- -x", "<-x|DIR/-x|>", "0\n"},
		{"cd sub; open link.pdf ../sub", "<link.pdf|DIR/a.pdf|><../sub|DIR/sub|>", "0\n"},
		{"open https://go.dev/a?b=c", "<https://go.dev/a?b=c||https://go.dev/a?b=c>", "0\n"},
		{"open mailto:y a.pdf", "<mailto:y||mailto:y><a.pdf|DIR/a.pdf|>", "0\n"},
		{"open mailto:x", "<mailto:x|DIR/mailto:x|>", "0\n"},
		{"open file://" + dir + "/b%20c.md", "<file://DIR/b%20c.md|DIR/b c.md|>", "0\n"},
		{"open file:///none", "", "open: file:///none: no such file or directory\n1\n"},
		// The others open.
		{"open none a.pdf", "<a.pdf|DIR/a.pdf|>", "open: none: no such file or directory\n1\n"},
		{"open bad.png a.pdf bad:link", "<a.pdf|DIR/a.pdf|>", "open: bad.png: cannot show it\nopen: bad:link: cannot show it\n1\n"},
		{"open ''", "", "open: : no such file or directory\n1\n"},
		{"open", "", "open: usage: open file|link...\n2\n"},
	} {
		o.opened = nil
		got := strings.ReplaceAll(output(sh, "("+tc.src+"; echo $?)"), dir, "DIR")
		opened := strings.ReplaceAll(strings.Join(o.opened, ""), dir, "DIR")
		if got != tc.want || opened != tc.opened {
			t.Errorf("%s\n got %q, opened %q\nwant %q, opened %q", tc.src, got, opened, tc.want, tc.opened)
		}
	}
	if got := output(sh, "open -a Preview a.pdf"); !strings.HasPrefix(got, "open: unknown option: -a\n") || sh.Status() != 2 {
		t.Errorf("-a: %q, status %d", got, sh.Status())
	}
}

func TestOpenInterrupt(t *testing.T) {
	sh, o, _ := withOpener(t)
	o.wait = make(chan struct{})
	sh.SetContext(context.WithValue(context.Background(), paneKey{}, "pane 1"))
	go func() {
		<-o.wait
		sh.Interrupt()
	}()
	done := make(chan string)
	go func() { done <- output(sh, "open x:y; echo more") }()
	select {
	case got := <-done:
		if got != "" || sh.Status() != 130 {
			t.Errorf("%q, status %d", got, sh.Status())
		}
		if o.pane != "pane 1" {
			t.Errorf("the context is of pane %v", o.pane)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("^C does not end it")
	}
}
