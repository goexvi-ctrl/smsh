package main

import (
	"bytes"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/goexvi-ctrl/smsh/shell"
)

// openPTY returns the two ends of a new terminal.
func openPTY(t *testing.T) (master, tty *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { master.Close() })
	fd := int(master.Fd())
	name := make([]byte, 128)
	for _, req := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if err := unix.IoctlSetInt(fd, req, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := ptsname(fd, name); err != nil {
		t.Fatal(err)
	}
	tty, err = os.OpenFile(string(name[:bytes.IndexByte(name, 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tty.Close() })
	return master, tty
}

// A session is smsh at a terminal of its own.
type session struct {
	t           *testing.T
	cmd         *exec.Cmd
	master, tty *os.File
	scr         *screen
}

func newSession(t *testing.T) *session {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "smsh")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	master, tty := openPTY(t)
	unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: 80})
	cmd := exec.Command(bin)
	cmd.Dir, cmd.Env = t.TempDir(), []string{"TERM=xterm", "HOME=" + t.TempDir(), "PS1=$ "}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill() })
	s := &session{t, cmd, master, tty, &screen{}}
	go io.Copy(s.scr, master)
	return s
}

// shows waits until text is at the end of the screen, and clears it.
func (s *session) shows(text string) {
	s.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		s.scr.mu.Lock()
		if strings.HasSuffix(s.scr.b.String(), text) {
			s.scr.b.Reset()
			s.scr.mu.Unlock()
			return
		}
		s.scr.mu.Unlock()
	}
	s.scr.mu.Lock()
	defer s.scr.mu.Unlock()
	s.t.Fatalf("the screen shows %q, want %q", s.scr.b.String(), text)
}

// types sends keys.
func (s *session) types(keys string) { io.WriteString(s.master, keys) }

// manTrue is what man true prints at a terminal.
func manTrue(t *testing.T) string {
	var out strings.Builder
	if shell.New().Run("man true", shell.NewIO(nil, &out, &out)) != 0 {
		t.Fatal(out.String())
	}
	return strings.ReplaceAll(out.String(), "\n", "\r\n")
}

// man asks a terminal that can show pages, and one that cannot.
func TestManAtTerminal(t *testing.T) {
	s := newSession(t)
	const question = "\x1b]7717;man;ls\a\x1b[c"
	s.shows("$ ")
	before, _ := unix.IoctlGetTermios(int(s.tty.Fd()), getTermios)
	s.types("man true\r") // without asking, unless told to
	s.shows("man true\r\n" + manTrue(t) + "$ ")
	s.types("set -o manview\r")
	s.shows("$ ")
	s.types("man ls; echo hello world\r")
	s.shows(question)
	s.types("#MAN OK NAM#\r\x1b[?65;1c")
	s.shows("hello world\r\n$ ")

	// A pasted text goes on after the answer.
	s.types("man ls\recho one\recho two\r")
	s.shows(question)
	s.types("#MAN OK NAM#\r\x1b[?65;1cecho three\r")
	s.shows("$ one\r\n$ two\r\n$ three\r\n$ ")

	s.types("man ls\r")
	s.shows(question)
	s.types("\x1b[?1;2c")
	s.shows("--More--\x1b[m")
	s.types("q")
	s.shows("$ ")

	s.types("man ls\r")
	s.shows(question)
	s.types("\x03")
	s.shows("$ ")
	s.types("echo $?\r")
	s.shows("130\r\n$ ")
	after, _ := unix.IoctlGetTermios(int(s.tty.Fd()), getTermios)
	if before.Lflag != after.Lflag || before.Cc != after.Cc {
		t.Errorf("the terminal was %+v, and is %+v", before, after)
	}
	s.types("exit\r")
	s.cmd.Wait()
}

// telnet at a real terminal, whose kernel does what a host's ModeTerminal does.
func TestTelnetAtTerminal(t *testing.T) {
	s := newSession(t)
	cmd, master, tty, shows := s.cmd, s.master, s.tty, s.shows
	before, _ := unix.IoctlGetTermios(int(tty.Fd()), getTermios)
	types := s.types
	lflag := func(on, off uint64) {
		t.Helper()
		for range 1000 {
			if now, _ := unix.IoctlGetTermios(int(tty.Fd()), getTermios); now.Lflag&on == on && now.Lflag&off == 0 {
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
		t.Fatal("the terminal is not in that mode")
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var conn net.Conn
	connect := func() {
		t.Helper()
		types("telnet " + strings.Replace(l.Addr().String(), ":", " ", 1) + "\r")
		if conn, err = l.Accept(); err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(20 * time.Second))
		shows("Escape character is '^]'.\r\n")
	}
	gets := func(want string) {
		t.Helper()
		b := make([]byte, len(want))
		if n, err := io.ReadFull(conn, b); err != nil || string(b) != want {
			t.Fatalf("got %q (%v), want %q", b[:n], err, want)
		}
	}
	says := func(s string) { io.WriteString(conn, s) }

	shows("$ ")
	connect()
	types("HELP\x7fO\r")
	gets("HELO\r\n")
	types("half\x1d")
	shows("^]\r\ntelnet> ")
	types("\r")
	shows("\r\n")
	// The password is not shown, and then keys go as they are.
	says("Password: \xff\xfb\x01")
	gets("\xff\xfd\x01")
	lflag(unix.ICANON, unix.ECHO)
	types("sesame\r")
	gets("sesame\r\n")
	says("\xff\xfb\x03\xff\xfd\x1f")
	gets("\xff\xfd\x03\xff\xfb\x1f\xff\xfa\x1f\x00\x50\x00\x18\xff\xf0")
	lflag(0, unix.ICANON|unix.ISIG|unix.ECHO)
	says(" ok\n-")
	shows("Password:  ok\n-")
	types("\x03\x1a\r\x1b[A")
	gets("\x03\x1a\r\x00\x1b[A")
	unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 100})
	gets("\xff\xfa\x1f\x00\x64\x00\x1e\xff\xf0")
	types("\x1d")
	shows("\r\ntelnet> ")
	types("send ayt\r")
	gets("\xff\xf6")
	shows("send ayt\r\n")
	lflag(0, unix.ICANON)

	// The other end hangs up while telnet waits for a key: the next line is the
	// shell's, all of it.
	conn.Close()
	shows("Connection closed by foreign host.\r\n$ ")
	after, _ := unix.IoctlGetTermios(int(tty.Fd()), getTermios)
	if before.Lflag != after.Lflag || before.Iflag != after.Iflag || before.Oflag != after.Oflag || before.Cc != after.Cc {
		t.Errorf("the terminal was %+v, and is %+v", before, after)
	}
	types("echo $? mi\x7fine\r")
	shows("\r\n0 mine\r\n$ ")

	// So with a password that was begun: its rest is gone.
	connect()
	says("\xff\xfb\x01")
	gets("\xff\xfd\x01")
	lflag(unix.ICANON, unix.ECHO)
	types("secr")
	time.Sleep(50 * time.Millisecond)
	conn.Close()
	shows("foreign host.\r\n$ ")
	types("echo mine\r")
	shows("echo mine\r\nmine\r\n$ ")

	connect()
	types("\x03")
	shows("\r\n$ ")
	types("echo $?\r")
	shows("130\r\n$ ")
	types("exit\r")
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
}

// ptsname is the name of the terminal behind a master.
func ptsname(fd int, name []byte) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0])))
	if errno != 0 {
		return errno
	}
	return nil
}
