package netcmd

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goexvi-ctrl/smsh/shell"
)

func newIO(k *keyboard) *shell.IO { return shell.NewIO(k.in, k, k) }

// An ftpServer is a server for the tests, with all its files in memory.
type ftpServer struct {
	addr string
	epsv bool
	mute string // a command at which it ends the connection

	mu    sync.Mutex
	files map[string]string // by their absolute names
	list  string            // the answer to NLST, or "" for the files
	log   []string
	data  chan struct{} // gets one when a RETR of /endless has begun
}

func newFTPServer(t *testing.T) *ftpServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &ftpServer{addr: l.Addr().String(), epsv: true, data: make(chan struct{}, 1), files: map[string]string{
		"/a.txt": "one\r\ntwo\r\n", "/doc": document, "/pub/b c": "bc", "/pub/empty": "", "/pub/.hidden": "h",
	}}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *ftpServer) port() string { return s.addr[strings.LastIndexByte(s.addr, ':')+1:] }

func (s *ftpServer) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	say := func(text string) { io.WriteString(conn, text+"\r\n") }
	say("220-Welcome\r\n 220 is not the end\r\n220 Ready")
	dir, from, offset := "/", "", 0
	var passive net.Listener
	defer func() {
		if passive != nil {
			passive.Close()
		}
	}()
	send := func(text string) {
		say("150 Here it comes")
		c, err := passive.Accept()
		if err != nil {
			return
		}
		io.WriteString(c, text)
		c.Close()
		say("226 Done")
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd, arg, _ := strings.Cut(line, " ")
		name := arg
		if !path.IsAbs(name) {
			name = path.Join(dir, arg)
		}
		if cmd == s.mute {
			return
		}
		s.mu.Lock()
		s.log = append(s.log, line)
		text, there := s.files[name]
		s.mu.Unlock()
		switch cmd {
		case "USER":
			say("331 Password?")
		case "PASS":
			if arg == "wrong" {
				say("530 No")
				continue
			}
			say("230 Hello")
		case "TYPE", "NOOP":
			say("200 OK")
		case "HELP":
			say("214-These:\r\n PWD\r\n214 End")
		case "PWD":
			say(fmt.Sprintf("257 %q", dir))
		case "CWD", "CDUP":
			if cmd == "CDUP" {
				name = path.Dir(dir)
			}
			if name != "/" && name != "/pub" {
				say("550 No such directory")
				continue
			}
			dir = name
			say("250 OK")
		case "EPSV", "PASV":
			if cmd == "EPSV" && !s.epsv {
				say("500 What?")
				continue
			}
			if passive != nil {
				passive.Close()
			}
			passive, _ = net.Listen("tcp", "127.0.0.1:0")
			port := passive.Addr().(*net.TCPAddr).Port
			if cmd == "EPSV" {
				say(fmt.Sprintf("229 Extended (|||%d|)", port))
				continue
			}
			// The address is that of some other computer.
			say(fmt.Sprintf("227 Passive (192,0,2,1,%d,%d)", port>>8, port&255))
		case "REST":
			offset, _ = strconv.Atoi(arg)
			say("350 OK")
		case "SIZE":
			if !there {
				say("550 No such file")
				continue
			}
			say(fmt.Sprintf("213 %d", len(text)))
		case "MDTM":
			say("213 20240305100000")
		case "RETR":
			if name == "/endless" {
				say("150 Here it comes")
				c, _ := passive.Accept()
				defer c.Close()
				s.data <- struct{}{}
				continue
			}
			if !there {
				say("550 No such file")
				continue
			}
			send(text[min(offset, len(text)):])
			offset = 0
		case "NLST", "LIST":
			s.mu.Lock()
			list := s.list
			if list == "" {
				for f := range s.files {
					if path.Dir(f) == name {
						list += path.Base(f) + "\r\n"
					}
				}
				lines := strings.SplitAfter(list, "\n")
				slices.Sort(lines)
				list = strings.Join(lines, "")
			}
			s.mu.Unlock()
			send(list)
		case "STOR", "APPE":
			if arg == "denied" {
				say("553 No")
				continue
			}
			say("150 Go on")
			c, err := passive.Accept()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(c)
			if arg == "later" {
				say("451 Later")
				continue
			}
			s.mu.Lock()
			if cmd == "STOR" {
				text = ""
			}
			s.files[name] = text + string(data)
			s.mu.Unlock()
			say("226 Done")
		case "DELE", "RNFR":
			if !there {
				say("550 No such file")
				continue
			}
			if from = name; cmd == "RNFR" {
				say("350 To what?")
				continue
			}
			s.mu.Lock()
			delete(s.files, name)
			s.mu.Unlock()
			say("250 Gone")
		case "RNTO":
			s.mu.Lock()
			s.files[name] = s.files[from]
			delete(s.files, from)
			s.mu.Unlock()
			say("250 Renamed")
		case "QUIT":
			say("221 Bye")
			return
		default:
			say("502 What?")
		}
	}
}

func (s *ftpServer) file(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	text, ok := s.files[name]
	return text, ok
}

// got reports whether the server was sent this line.
func (s *ftpServer) got(line string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.log, line)
}

func TestFTPURLs(t *testing.T) {
	for _, epsv := range []bool{true, false} {
		s := newFTPServer(t)
		s.epsv = epsv
		sh, dir := newShell(t)
		write(t, dir, "up", "new\n")
		runCases(t, sh, "ftp://"+s.addr, []testCase{
			{"curl URL/a.txt", "one\r\ntwo\r\n0\n"},
			{"curl URL/pub/b%20c", "bc0\n"},
			{"curl URL//pub/b%20c", "bc0\n"},
			{"curl -o e URL/pub/empty; cat e", "0\n"},
			{"curl URL/pub/", ".hidden\nb c\nempty\n0\n"},
			{"curl -I URL/doc", "Last-Modified: Tue, 05 Mar 2024 10:00:00 GMT\nContent-Length: 20\n0\n"},
			{"curl -C 15 URL/doc", "fghij0\n"},
			{"curl -s URL/none", "78\n"},
			{"curl -s URL/none/x", "9\n"},
			{"curl -s -u joe:wrong URL/doc", "67\n"},
			{"curl -T up URL/", "0\n"},
			{"curl -a -T up URL/up; curl URL/up", "new\nnew\n0\n"},
			{"curl -s -T up URL/denied", "25\n"},
			{"echo in | curl -sS --retry 2 --retry-delay 0.001 -T - URL/later",
				"curl: (65) The server says: 451 Later; what was read from standard input cannot be sent again\n65\n"},
			{"curl 'URL/a%0D%0ADELE%20doc'", "curl: (3) the URL has a control character\n3\n"},

			{"wget URL/doc", "URL/doc\nsaving to doc\ndoc: saved 20 bytes\n\n0\n"},
			{"ls -l doc | grep -c 'Mar  5  2024'", "1\n0\n"},
			{"wget -nv -N URL/doc; printf 01 >doc; wget -q -c URL/doc; cat doc", document + "0\n"},
			{"wget -qO- URL/pub/b%20c", "bc0\n"},
			{"wget -q URL/none", "8\n"},
			{"wget -q --user joe --password wrong URL/doc", "6\n"},

			{"ftp URL/pub/b%20c; cat 'b c'", "bc0\n"},
			{"ftp -o - URL/doc", document + "0\n"},
			{"ftp URL/none", "ftp: none: 550 No such file\n1\n"},
			{"ftp http://x/y", "ftp: one ftp:// URL is all that ftp takes; for others there is curl\n2\n"},
		})
		if s.got("DELE doc") {
			t.Error("a URL can send commands")
		}
		if s.got("PASV") == epsv {
			t.Errorf("EPSV %v, but PASV sent %v", epsv, !epsv)
		}
	}
}

func TestFTP(t *testing.T) {
	s := newFTPServer(t)
	sh, dir := newShell(t)
	write(t, dir, "l1.txt", "x\ny\n")
	write(t, dir, "l2.txt", "z")
	session := func(options, commands string) string {
		t.Helper()
		got := printed(sh, "ftp "+options+" 127.0.0.1 "+s.port()+" <<'END'\n"+commands+"\nEND\necho $?")
		return got
	}
	for _, tc := range []struct{ options, commands, want string }{
		// The name and the password are the first lines.
		{"", "joe\npw d\npwd", "\"/\"\n0\n"},
		{"", "joe\nwrong\npwd", "ftp: Login failed: 530 No\n1\n"},
		{"-n", "user joe \"pw d\"\npwd", "\"/\"\n0\n"},
		{"-a", "cd pub\nls\ncdup\npwd\nquit\npwd", ".hidden\nb c\nempty\n\"/\"\n0\n"},
		{"-a", "get doc -\nsize doc\nmodtime doc", document + "20\n20240305100000\n0\n"},
		{"-a", "get none\nget a.txt\nget doc pub/x", "ftp: 550 No such file\nftp: pub/x: no such file or directory\n1\n"},
		{"-a", "ascii\nget a.txt asc\nput l1.txt asc", "0\n"},
		{"-a", "mput l*.txt\nappend l2.txt\nren l2.txt l3.txt", "0\n"},
		{"-a", "mdel l*.txt\nmdel l*.txt", "ftp: l*.txt: no such file\n1\n"},
		{"-a", "mget pub/*", "0\n"},
		{"-a", "lcd /none\nfoo\nm\nget\nput none\n\n# x\nget \"a",
			"ftp: /none: no such file or directory\nftp: foo: no such command; help lists them\n" +
				"ftp: m: this can be mdelete, mget, mkdir, modtime, mput\nftp: usage: get name [file]\n" +
				"ftp: none: no such file or directory\nftp: a \" has no end\n1\n"},
		{"-a", "quote HELP\nquote PWD", "These:\n PWD\nEnd\n\"/\"\n0\n"},
		{"-a", "close\npwd\nopen 127.0.0.1 " + s.port() + "\npwd", "ftp: pwd: not connected; open comes first\n\"/\"\n1\n"},
		{"-av", "pwd", "220-Welcome\n 220 is not the end\n220 Ready\n331 Password?\n230 Hello\n257 \"/\"\n221 Bye\n0\n"},
	} {
		if tc.commands[:3] == "mde" {
			if x, _ := s.file("/l3.txt"); x != "zz" {
				t.Errorf("l3.txt is %q", x)
			}
			if x, _ := s.file("/l1.txt"); x != "x\ny\n" {
				t.Errorf("l1.txt is %q", x)
			}
		}
		if got := session(tc.options, tc.commands); got != tc.want {
			t.Errorf("%s %q\nprints %q\n   not %q", tc.options, tc.commands, got, tc.want)
		}
	}
	if got := read(t, dir, "asc"); got != "one\ntwo\n" {
		t.Errorf("as text: %q", got)
	}
	if got, _ := s.file("/asc"); got != "x\r\ny\r\n" {
		t.Errorf("text sent: %q", got)
	}
	// Without the .hidden one.
	if got := names(t, dir); got != "a.txt asc b c empty l1.txt l2.txt" {
		t.Errorf("files: %s", got)
	}

	// The rest of a file.
	write(t, dir, "doc", document[:5])
	if got := session("-a", "reget doc\nreget doc"); got != "0\n" || read(t, dir, "doc") != document {
		t.Errorf("reget prints %q, doc is %q", got, read(t, dir, "doc"))
	}

	// lcd is for ftp alone.
	if got := session("-a", "lcd /\nlpwd") + printed(sh, "ls l1.txt"); got != "/\n0\nl1.txt\n" {
		t.Errorf("lcd: %q", got)
	}
}

// The server chooses the names for mget, but not the directory.
func TestFTPHostileNames(t *testing.T) {
	s := newFTPServer(t)
	s.list = "../../evil\r\n/etc/evil2\r\n..\r\n\r\n-\r\n"
	for _, f := range []string{"/evil", "/evil2", "/-"} {
		s.files[f] = "x"
	}
	sh, dir := newShell(t)
	got := printed(sh, "mkdir d; cd d; ftp -a 127.0.0.1 "+s.port()+" <<END\nmget *\nEND")
	if got != "" || names(t, dir) != "d" || names(t, dir+"/d") != "- evil evil2" {
		t.Errorf("prints %q, files %s, %s", got, names(t, dir), names(t, dir+"/d"))
	}
	for _, name := range []string{"", ".", "..", "/", "a/..", "x\x00"} {
		if got, err := localName(name); err == nil {
			t.Errorf("%q is %q here", name, got)
		}
	}
}

// Escape sequences of a server do not get to the terminal.
func TestFTPControlCharacters(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		conn, err := l.Accept()
		if err == nil {
			io.WriteString(conn, "530 \x1b[2Jno\r\n")
			conn.Close()
		}
	}()
	sh, _ := newShell(t)
	_, port, _ := net.SplitHostPort(l.Addr().String())
	if got := printed(sh, "ftp -nv 127.0.0.1 "+port); got != "530 ?[2Jno\nftp: 530 ?[2Jno\n" {
		t.Errorf("prints %q", got)
	}
}

func TestFTPLost(t *testing.T) {
	s := newFTPServer(t)
	s.mute = "NOOP"
	sh, _ := newShell(t)
	got := printed(sh, "ftp -a 127.0.0.1 "+s.port()+" <<END\nquote NOOP\npwd\nEND\necho $?")
	want := "ftp: The connection ended before all of it had come\nftp: pwd: not connected; open comes first\n1\n"
	if got != want {
		t.Errorf("prints %q, not %q", got, want)
	}
}

func TestFTPStops(t *testing.T) {
	s := newFTPServer(t)
	for _, src := range []string{
		"curl -s ftp://ADDR/endless", "wget -q ftp://ADDR/endless", "ftp -o x ftp://ADDR/endless",
	} {
		sh, _ := newShell(t)
		stops(t, sh, strings.ReplaceAll(src, "ADDR", s.addr), s.data)
	}
}

func TestFTPTyping(t *testing.T) {
	s := newFTPServer(t)
	sh, dir := newShell(t)
	k := &keyboard{typed: "pw d\r", in: strings.NewReader("joe\nmget *\ny\nn\nbye\n")}
	sh.SetTerminal(k)
	if status := sh.Run("USER=me; ftp 127.0.0.1 "+s.port(), newIO(k)); status != 0 {
		t.Errorf("status %d", status)
	}
	for _, want := range []string{"Name (127.0.0.1:me): ", "Password: \n230 Hello\n", "ftp> ", "mget a.txt [y]es", "mget doc [y]es", "221 Bye"} {
		if !strings.Contains(k.String(), want) {
			t.Errorf("the screen %q has no %q", k.String(), want)
		}
	}
	if !s.got("USER joe") || !s.got("PASS pw d") || strings.Contains(k.String(), "pw d") {
		t.Error("the password is not as typed, or is on the screen")
	}
	if got := names(t, dir); got != "a.txt" {
		t.Errorf("files: %s", got)
	}
}

func TestPassivePorts(t *testing.T) {
	for _, tc := range []struct{ text, epsv, pasv string }{
		{"Entering Extended Passive Mode (|||6446|)", "6446", ""},
		{"x (!!!80!)", "80", ""},
		{"x (|||0|)", "", ""}, {"x (|||70000|)", "", ""}, {"x (|||", "", ""}, {"x (||1|80|)", "", ""},
		{"Entering Passive Mode (192,0,2,1,25,46).", "", "6446"},
		{"=192,0,2,1,25,46", "", "6446"},
		{"(1,2,3,4,256,1)", "", ""}, {"(1,2,3,4,0,0)", "", ""}, {"(1,2,3)", "", ""},
	} {
		if port, ok := epsvPort(tc.text); ok != (tc.epsv != "") || ok && port != tc.epsv {
			t.Errorf("EPSV %q: %q %v", tc.text, port, ok)
		}
		if port, ok := pasvPort(tc.text); ok != (tc.pasv != "") || ok && port != tc.pasv {
			t.Errorf("PASV %q: %q %v", tc.text, port, ok)
		}
	}
}

func TestFTPPath(t *testing.T) {
	for _, tc := range []struct{ url, want string }{
		{"ftp://h", "[] "},
		{"ftp://h/a", "[] a"},
		{"ftp://h/a/b/", "[a b] "},
		{"ftp://h//a/b", "[/ a] b"},
		{"ftp://h/%2Fa/b;type=i", "[/a] b"},
		{"ftp://h/a//b", "[a] b"},
	} {
		u, err := url.Parse(tc.url)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ftpURLPath(u)
		if got := fmt.Sprint(p.dirs, " ", p.name); err != nil || got != tc.want {
			t.Errorf("%s: %q %v", tc.url, got, err)
		}
	}
}

func TestLineEnds(t *testing.T) {
	// However the text is cut.
	for cut := range 8 {
		var b strings.Builder
		w := &fromCRLF{w: &b}
		const text = "a\r\nb\rc\r"
		io.WriteString(w, text[:cut])
		io.WriteString(w, text[cut:])
		w.flush()
		if b.String() != "a\nb\rc\r" {
			t.Errorf("cut at %d: %q", cut, b.String())
		}
	}
	got, err := io.ReadAll(&toCRLF{r: strings.NewReader("a\nb\r\n\nc")})
	if string(got) != "a\r\nb\r\n\r\nc" || err != nil {
		t.Errorf("%q %v", got, err)
	}
}

func TestFindFTP(t *testing.T) {
	for typed, want := range map[string]string{
		"by": "quit", "ex": "quit", "di": "this can be dir, disconnect", "dir": "ls", "de": "delete", "disc": "close",
		"d": "this can be delete, dir, disconnect", "i": "binary", "b": "this can be bi, binary, bye", "se": "put",
		"get": "get", "REC": "get", "bi": "binary", "x": "no such command",
	} {
		name, cmd, err := findFTP(typed)
		if err == nil && (name != want || cmd != ftpCommands[want]) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %s, %v, not %s", typed, name, err, want)
		}
	}
}

// A server that takes the connection and then says nothing.
func TestFTPSilent(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sh, _ := newShell(t)
	done := make(chan string, 1)
	go func() {
		done <- printed(sh, "curl --connect-timeout 0.1 ftp://"+l.Addr().String()+"/; echo $?; wget -q -t 1 -T 0.1 ftp://"+l.Addr().String()+"/a; echo $?")
	}()
	select {
	case got := <-done:
		if got != "curl: (28) Timed out\n28\n4\n" {
			t.Errorf("prints %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("still waiting")
	}
}
