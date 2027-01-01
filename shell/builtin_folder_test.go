package shell

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeFolders are the folders of a host whose user always chooses /var/real/NAME.
type fakeFolders struct {
	mu    sync.Mutex
	home  string
	list  []Folder
	asked []string
	err   error
	wait  chan struct{} // closed when a dialog is open that nobody answers
	pane  any           // what the context says of paneKey
}

type paneKey struct{}

func (f *fakeFolders) Add(ctx context.Context, name string) (Folder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, "<"+name+">")
	f.pane = ctx.Value(paneKey{})
	if f.wait != nil {
		close(f.wait)
		<-ctx.Done()
		return Folder{}, ctx.Err()
	}
	if f.err != nil {
		return Folder{}, f.err
	}
	if name == "" {
		name = "Chosen"
	}
	folder := Folder{Name: name, Path: "/private/var/real/" + name, Link: f.home + "/" + name}
	f.list = append(f.list, folder)
	return folder, nil
}

func (f *fakeFolders) Release(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, folder := range f.list {
		if folder.Name == name {
			if name == "Stuck" {
				return errors.New("the link is not one")
			}
			f.list = append(f.list[:i:i], f.list[i+1:]...)
			return nil
		}
	}
	return errors.New("no such folder")
}

func (f *fakeFolders) List() []Folder {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Folder(nil), f.list...)
}

func (f *fakeFolders) Dir() string { return f.home }

func withFolders(t *testing.T, list ...Folder) (*Shell, *fakeFolders) {
	home := tempDir(t)
	f := &fakeFolders{home: home}
	for _, folder := range list {
		folder.Link = home + "/" + folder.Name
		f.list = append(f.list, folder)
	}
	RegisterFolders(f)
	t.Cleanup(func() {
		UnregisterBuiltin("addfolder")
		folders = nil
	})
	sh := inDir(t, home)
	sh.Export("HOME", home)
	return sh, f
}

func TestAddFolder(t *testing.T) {
	sh, f := withFolders(t)
	for _, tc := range []struct{ src, asked, want string }{
		{"addfolder", "<>", "~/Chosen -> /private/var/real/Chosen\n0\n"},
		{"addfolder Work", "<Work>", "~/Work -> /private/var/real/Work\n0\n"},
		{"addfolder 'My Work'", "<My Work>", "~/My Work -> /private/var/real/My Work\n0\n"},
		{"HOME=/elsewhere; addfolder Work", "<Work>", "$FOLDERS/Work -> /private/var/real/Work\n0\n"},
		{"HOME=/elsewhere; FOLDERS=; addfolder Work", "<Work>", "HOME/Work -> /private/var/real/Work\n0\n"},
		// The dialog does not open.
		{"addfolder a/b", "", "addfolder: a/b: a name cannot have a / in it\n1\n"},
		{"addfolder ..", "", "addfolder: ..: not a name for a folder\n1\n"},
		{"addfolder ''", "", "addfolder: : not a name for a folder\n1\n"},
		{"addfolder $'a\\nb'", "", "addfolder: a\nb: a name cannot have control characters in it\n1\n"},
		{"addfolder a b", "", "addfolder: usage: addfolder [name] | addfolder -l | addfolder -r folder...\n2\n"},
	} {
		f.list, f.asked = nil, nil
		got := output(sh, "(cd ~; "+tc.src+"; echo $?)")
		if got = strings.ReplaceAll(got, f.home, "HOME"); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
		if got := strings.ReplaceAll(strings.Join(f.asked, ","), f.home, "HOME"); got != tc.asked {
			t.Errorf("%s asked for %q, want %q", tc.src, got, tc.asked)
		}
	}

	f.list, f.asked = []Folder{{Name: "Work"}}, nil
	if got := output(sh, "addfolder Work"); !strings.Contains(got, "there is a folder with this name") || f.asked != nil {
		t.Errorf("a name in use: %q, asked %q", got, f.asked)
	}
	f.err = ErrNoFolder
	if got := output(sh, "addfolder; echo $?"); got != "addfolder: no folder was chosen\n1\n" {
		t.Errorf("no choice: %q", got)
	}
}

func TestAddFolderInterrupt(t *testing.T) {
	sh, f := withFolders(t)
	f.wait = make(chan struct{})
	sh.SetContext(context.WithValue(context.Background(), paneKey{}, "pane 1"))
	go func() {
		<-f.wait
		sh.Interrupt()
	}()
	done := make(chan string)
	go func() { done <- output(sh, "addfolder; echo more") }()
	select {
	case got := <-done:
		if got != "" || sh.Status() != 130 {
			t.Errorf("%q, status %d", got, sh.Status())
		}
		if f.pane != "pane 1" {
			t.Errorf("the context is of pane %v", f.pane)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("addfolder did not stop")
	}
}

func TestReleaseFolder(t *testing.T) {
	not := func(arg string) string { return "addfolder: " + arg + ": not an added folder\n" }
	const allBut = "My Docs,Café,Stuck"
	for _, tc := range []struct {
		src, left, errs string
		status          int
	}{
		{"addfolder -r Work", allBut, "", 0},
		{"addfolder --release Work/ 'My Docs'", "Café,Stuck", "", 0},
		{"addfolder -r ~/Work", allBut, "", 0},
		{"addfolder -r ./Work//", allBut, "", 0},
		{"cd sub; addfolder -r ../Work", allBut, "", 0},
		{"addfolder -r /private/var/real/work", allBut, "", 0},
		{"addfolder -r /var/real/work/", allBut, "", 0},
		{"addfolder -r Cafe\u0301", "Work,My Docs,Café,Stuck", not("Cafe\u0301"), 1}, // but see below
		{"addfolder -r cloud/docs", "Work,Café,Stuck", "", 0},                        // by where a link leads
		// A name is one in $FOLDERS, and not one in the current directory.
		{"cd real; addfolder -r docs", "Work," + allBut, not("docs"), 1},
		{"cd real/docs; addfolder -r .", "Work," + allBut, not("."), 1},
		{"cd real; addfolder -r ./docs", "Work,Café,Stuck", "", 0},
		{"cd real; ln -s /s Work; addfolder -r Work", allBut, "", 0},
		{"HOME=/x; cd real; addfolder -r $FOLDERS/Work", allBut, "", 0},
		{"addfolder -r Work/sub", "Work," + allBut, not("Work/sub"), 1},
		{"addfolder -r / '' ~ no Work", allBut, not("/") + not("") + not("HOME") + not("no"), 1},
		{"addfolder -r Stuck Work", allBut, "addfolder: Stuck: the link is not one\n", 1},
	} {
		if strings.Contains(tc.src, "Cafe") && typedForm("e\u0301") == "é" {
			tc.left, tc.errs, tc.status = "Work,My Docs,Stuck", "", 0 // as the file system there has it
		}
		sh, f := withFolders(t, Folder{Name: "Work", Path: "/private/var/real/work"},
			Folder{Name: "My Docs"}, Folder{Name: "Café", Path: "/c", Missing: true}, Folder{Name: "Stuck", Path: "/s"})
		output(sh, "mkdir -p sub real/docs; ln -s real cloud")
		f.list[1].Path = f.home + "/real/docs"
		got := strings.ReplaceAll(output(sh, tc.src), f.home, "HOME")
		if got != tc.errs || sh.Status() != tc.status {
			t.Errorf("%s: %q, status %d, want %q, %d", tc.src, got, sh.Status(), tc.errs, tc.status)
		}
		var left []string
		for _, folder := range f.List() {
			left = append(left, folder.Name)
		}
		if got := strings.Join(left, ","); got != tc.left {
			t.Errorf("%s left %s, want %s", tc.src, got, tc.left)
		}
	}
}

func TestListFolders(t *testing.T) {
	sh, f := withFolders(t, Folder{Name: "Work", Path: "/w"}, Folder{Name: "Old", Path: "/o", Missing: true})
	if got, want := output(sh, "addfolder -l; HOME=/x; addfolder --list | head -n 1"), "~/Work -> /w\n~/Old -> /o (cannot be reached)\n$FOLDERS/Work -> /w\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, src := range []string{"addfolder -l x", "addfolder -l -r", "addfolder -r"} {
		if got := output(sh, src); !strings.HasPrefix(got, "addfolder: usage:") || sh.Status() != 2 {
			t.Errorf("%s: %q, status %d", src, got, sh.Status())
		}
	}
	if f.asked != nil || len(f.List()) != 2 {
		t.Errorf("asked %q, left %v", f.asked, f.List())
	}
	if got, want := output(sh, "sh -c 'echo $FOLDERS'"), f.home+"\n"; got != want {
		t.Errorf("FOLDERS is %q, want %q", got, want)
	}
	UnregisterBuiltin("addfolder")
	if got := output(New(), "addfolder; echo $?"); !strings.HasSuffix(got, "127\n") {
		t.Errorf("without folders: %q", got)
	}
}

func TestCompleteFolder(t *testing.T) {
	sh, f := withFolders(t, Folder{Name: "Work", Path: "/private/var/real/work"},
		Folder{Name: "My Docs", Path: "/other/docs"}, Folder{Name: "More", Path: "/more"})
	os.WriteFile(f.home+"/Word", nil, 0o666)
	for i := range f.list {
		f.list[i].Link = "/home/" + f.list[i].Name
	}
	for _, tc := range []struct{ line, insert, names string }{
		{"addfolder W", "", ""},
		{"addfolder ", "", ""},
		{"addfolder -r ", "", "More,My Docs,Work"},
		{"addfolder -r W", "ork ", "Work"},
		{"addfolder -r More W", "ork ", "Work"},
		{"addfolder --release My", `\ Docs `, "My Docs"},
		{`addfolder -r "My`, ` Docs" `, "My Docs"},
		{"addfolder -r /o", "ther/docs ", "/other/docs"},
		{"addfolder -r /var/", "real/work ", "/var/real/work"},
		{"addfolder -r /private/", "var/real/work ", "/private/var/real/work"},
		{"addfolder -r /home/W", "ork ", "/home/Work"},
		{"addfolder -l; cat Wo", "rd ", "Word"},
	} {
		got := sh.Complete(tc.line)
		if names := strings.Join(got.Names, ","); got.Insert != tc.insert || names != tc.names {
			t.Errorf("%q\n got %q %q\nwant %q %q", tc.line, got.Insert, names, tc.insert, tc.names)
		}
	}
}
