package shell

import (
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"
)

func TestXargs(t *testing.T) {
	for _, tc := range []struct {
		src, in, want string
		status        int
	}{
		{"xargs", "a b\nc", "a b c\n", 0},
		{"xargs echo x", "a\n", "x a\n", 0},
		{"xargs -- echo x", "a\n", "x a\n", 0},
		{"xargs -r", "a\n", "a\n", 0},
		{"xargs -n 2", "1 2 3\n4 5", "1 2\n3 4\n5\n", 0},
		{"xargs -n1 -r echo", "1 2", "1\n2\n", 0},
		{"xargs -t -n 1 echo x", "1 2", "echo x 1\nx 1\necho x 2\nx 2\n", 0},

		{"xargs echo no", "", "", 0},
		{"xargs echo no", " \n\t\n", "", 0},
		{"xargs -r echo no", "", "", 0},
		{"xargs -0 echo no", "", "", 0},
		{"xargs -I x echo no", "\n \n", "", 0},
		{"xargs nope", "", "", 0},

		{"xargs -n 1 echo =", "'a b' \"c 'd\" 'e \"f' g\\ h", "= a b\n= c 'd\n= e \"f\n= g h\n", 0},
		{"xargs -n 1 echo =", `a"b c"'d e'f`, "= ab cd ef\n", 0},
		{"xargs -n 1 echo =", `"a\b" 'c\d' \e \\ \' \"`, "= a\\b\n= c\\d\n= e\n= \\\n= '\n= \"\n", 0},
		{"xargs -n 1 echo =", "a\\\nb '' c", "= a\nb\n= \n= c\n", 0},
		{"xargs -n 1 echo =", "a\r\nb\vc\xff\u00a0d", "= a\r\n= b\vc\xff\u00a0d\n", 0},
		{"xargs -n 1 echo =", "a\t\t b  \n\n  c  ", "= a\n= b\n= c\n", 0},

		{"xargs -0 -n 1 echo =", "a b\x00'c\n\x00\\d", "= a b\n= 'c\n\n= \\d\n", 0},
		{"xargs -0 -n 1 echo =", "\x00a\x00\x00b\x00", "= \n= a\n= \n= b\n", 0},
		{"xargs -0 -n 1 echo =", "a\n", "= a\n\n", 0},

		{"xargs -I {} echo '[{}]'", "a b\n\n\t  c  \nd", "[a b]\n[c  ]\n[d]\n", 0},
		{"xargs -I{} echo {}{} x{}y z", "a\nb\n", "aa xay z\nbb xby z\n", 0},
		{"xargs -I x echo y", "a\nb\n", "y\ny\n", 0},
		{"xargs -I echo echo echo", "a\n", "a\n", 0}, // but not the name
		{"xargs -I {} echo {}", "\"a b\"c\\\nd\n{}\n", "a bc\nd\n{}\n", 0},
		{"xargs -0 -I {} echo {}", " a\nb\x00c", " a\nb\nc\n", 0},
		{"xargs -n 1 -I {} echo {}.", "a b\nc", "a b.\nc.\n", 0},
		{"xargs -I , echo ,.", "a\n", "a.\n", 0},

		{"xargs", "a 'b", "xargs: unmatched ' in the input (-0 takes it as it is)\n", 1},
		{"xargs", "a \"b\n\"", "xargs: unmatched \" in the input (-0 takes it as it is)\n", 1},
		{"xargs -n 1", "a b\nit's\nc", "a\nb\nxargs: unmatched ' in the input (-0 takes it as it is)\n", 1},
		{"xargs -I {} echo {}", "a\nit's\nc", "a\nxargs: unmatched ' in the input (-0 takes it as it is)\n", 1},
		{"xargs", "a\\", "xargs: nothing follows the \\ at the end of the input\n", 1},
		{"xargs -n 0", "a", "xargs: -n: 0: not a number of items\n", 1},
		{"xargs -n x", "a", "xargs: -n: x: not a number of items\n", 1},
		{"xargs -n ''", "a", "xargs: -n: : not a number of items\n", 1},
		{"xargs -I '' echo", "a", "xargs: -I: the text to replace is empty\n", 1},

		{"xargs -n 1 test b =", "a b c", "", 123},
		{"xargs -n 1 sh -c 'echo $0; exit $0'", "0 3 0", "0\n3\n0\n", 123},
		{"xargs -n 1 sh -c 'echo $0; exit $0'", "0 255 0",
			"0\n255\nxargs: sh: exited with status 255, which stops xargs\n", 123},
		{"xargs -n 1 nope x", "a b",
			"xargs: nope: command not found (external commands are disabled)\n", 127},
		{"f() { echo f; }; xargs f", "a",
			"xargs: f: command not found (external commands are disabled)\n", 127},
		{"xargs -n 1 sh -c 'exit 127'", "a b", "", 123},
		{"xargs -n 1 exit", "0 3 0", "", 123},
		{"xargs -n 1 return", "0 0", "", 0},
		{"xargs -n 1 return", "1 0", "", 123},
		{"false; xargs exit </dev/null; echo a | xargs -I x exit", "", "", 0},
		{"xargs -n 1 eval 'while :; do break 2; done; echo'", "a b", "a\nb\n", 0},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q\n got %q, status %d\nwant %q, status %d", tc.src, tc.in, got, status, tc.want, tc.status)
		}
	}
	if got, status := runIn(t, "xargs -P 2 echo", "a"); !strings.HasPrefix(got, "xargs: unknown option: -P\n") || status != 1 {
		t.Errorf("unknown option: %q, status %d", got, status)
	}
}

// A run is like a process of its own.
func TestXargsIsolated(t *testing.T) {
	dir := tempDir(t)
	os.Mkdir(filepath.Join(dir, "d"), 0o777)
	for name, text := range map[string]string{
		"s.sh": "#!/bin/sh\necho \"$# $1 [$x]\"; x=$1; cd d; trap 'echo bye' EXIT; read y; echo \"[$y]\"; exit 4\n",
		"exec": "#!/bin/sh\nexec >out; echo $1\n",
		"text": "no script\n",
		"deep": "#!/bin/sh\necho x | xargs ./deep\n",
	} {
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o777)
	}
	for _, tc := range []struct{ src, want string }{
		{"x=1; echo a b | xargs -n 1 s; echo $? $x; pwd", "1 a [1]\n[]\nbye\n1 b [1]\n[]\nbye\n123 1\n" + dir + "\n"},
		{"echo d d | xargs -n 1 cd; echo $?; pwd", "0\n" + dir + "\n"},
		{"echo x=1 | xargs export; echo \"[$x]\"", "[]\n"},
		{"echo a b | xargs set --; echo $#", "0\n"},
		{"echo -e | xargs set -e; echo a | xargs set -e; false; echo on", "on\n"},
		{"echo 3 | xargs exit; echo on", "on\n"},
		{"for i in 1 2; do echo 1 | xargs break; echo $i; done", "1\n2\n"},
		{"echo a | xargs -I {} eval 'exec >f; echo {}'; echo on; cat f", "on\na\n"},
		{"echo a b | xargs -n 1 exec; echo a b | xargs -n 1 ./exec; echo on; cat out",
			"exec: a: external command execution is disabled in this shell\n" +
				"exec: b: external command execution is disabled in this shell\non\nb\n"},
		{"echo a | xargs -I x eval 'trap \"echo x\" EXIT'; echo on", "a\non\n"},
		{"echo a | xargs text; echo $?", "xargs: text: ./text: not a shell script (external commands are disabled)\n126\n"},
		{"printf 'a\\nb\\n' | { xargs -n 1 cat; cat; }; echo $?", "cat: a: no such file or directory\ncat: b: no such file or directory\n0\n"},
		{"echo a | xargs -I x cat; echo $?", "0\n"},
		{"echo a | env x=2 xargs s", "1 a [2]\n[]\nbye\n"},
	} {
		sh := inDir(t, dir)
		sh.SetVar("PATH", ".")
		got := output(sh, tc.src)
		if got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}

	// A script that runs itself unwinds to the prompt, as without xargs.
	got := output(inDir(t, dir), "./deep; echo no")
	if !strings.HasPrefix(got, "./deep: ") || !strings.HasSuffix(got, ": nested too deeply\n") {
		t.Errorf("deep: got %q", got)
	}

	// The directory in a shell that moves the process.
	t.Chdir(dir)
	if got := output(New(), "echo d | xargs cd; echo d | xargs -I x eval 'cd x; pwd'; pwd"); got != dir+"/d\n"+dir+"\n" {
		t.Errorf("got %q", got)
	}
}

func TestXargsStops(t *testing.T) {
	const yes = "while :; do echo y; done"
	for _, tc := range []struct{ src, want string }{
		{yes + " | xargs -n 1 | head -n 1", "y\n"},
		{yes + " | xargs -I x echo x | head -n 1", "y\n"},
		{yes + " | xargs | cut -c 1-3 | head -n 1", "y y\n"},
		{yes + " | xargs nope; echo $?", "xargs: nope: command not found (external commands are disabled)\n127\n"},
		{yes + " | xargs -n 1 sh -c 'exit 255' 2>/dev/null; echo $?", "123\n"},
		{"xargs -0 echo </dev/zero | head -n 0; echo z", "z\n"},
		{"tr '\\0' a </dev/zero | xargs; echo $?", "xargs: an item in the input is too long\n1\n"},
		{"tr '\\0' a </dev/zero | xargs -0; echo $?", "xargs: an item in the input is too long\n1\n"},
		// The command is run before more input is waited for.
		{"{ echo a; while [ ! -s f ]; do sleep 0.01; done; echo b; } | xargs -n 1 | tee f", "a\nb\n"},
	} {
		if got, _ := timedRun(t, tempDir(t), tc.src); got != tc.want {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
	for _, src := range []string{
		"while :; do echo; done | xargs",
		"xargs -0 true </dev/zero",
		"echo 60 60 | xargs -n 1 sleep; echo no",
		"echo a b | xargs -n 1 sh -c 'sleep 60; echo no'; echo no",
		"echo a | xargs -I x eval 'while :; do :; done'",
	} {
		dir := tempDir(t)
		if got, status := interruptRun(t, dir, src); got != "" || status != 130 {
			t.Errorf("%s: status %d, output %q", src, status, got)
		}
	}
}

// After an error in reading, the items read so far may be cut short: the
// command must not get them.
func TestXargsReadError(t *testing.T) {
	for _, src := range []string{"xargs", "xargs -0", "xargs -I x echo x"} {
		var out, errs strings.Builder
		sh := New()
		in := iotest.TimeoutReader(iotest.OneByteReader(strings.NewReader("ab\n")))
		sh.Run(src, NewIO(in, &out, &errs))
		if out.String() != "" || errs.String() != "xargs: standard input: timeout\n" || sh.Status() != 1 {
			t.Errorf("%s: %q, %q, status %d", src, out.String(), errs.String(), sh.Status())
		}
	}
	sh := inDir(t, tempDir(t))
	if got := output(sh, "xargs <."); got != "xargs: standard input: "+syscall.EISDIR.Error()+"\n" || sh.Status() != 1 {
		t.Errorf("directory: %q, status %d", got, sh.Status())
	}
}

// Many items are split among runs, and are not all in memory at a time.
func TestXargsBatches(t *testing.T) {
	want := output(New(), "seq 100000")
	got, _ := timedRun(t, tempDir(t), "seq 100000 | xargs")
	if strings.ReplaceAll(got, " ", "\n") != want {
		t.Error("not the same items")
	}
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	for i, l := range lines {
		if len(l) >= xargsBatch || i < len(lines)-1 && len(l) < xargsBatch-10 {
			t.Errorf("run %d has %d bytes", i, len(l))
		}
	}

	long := strings.Repeat("x", 2*xargsBatch) // more than a run gets otherwise
	in := "a " + long + " b c\n"
	if got, status := runIn(t, "xargs", in); got != "a\n"+long+"\nb c\n" || status != 0 {
		t.Errorf("long item: %d bytes, status %d", len(got), status)
	}
	want = "xargs: the arguments would be too long\n"
	if got, status := runIn(t, "xargs -I x echo xxxxx", long); got != want || status != 1 {
		t.Errorf("long replacement: %.100q, status %d", got, status)
	}

	in = strings.Repeat("0123456789\n", 1<<20)
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	peak := &heapPeak{base: before.HeapAlloc}
	New().Run("xargs", NewIO(strings.NewReader(in), peak, nil))
	if peak.max > 4<<20 {
		t.Errorf("%d bytes in use", peak.max)
	}
}

// heapPeak notes how much of the heap is in use at each write.
type heapPeak struct{ base, max uint64 }

func (h *heapPeak) Write(p []byte) (int, error) {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	if m.HeapAlloc > h.base+h.max {
		h.max = m.HeapAlloc - h.base
	}
	return len(p), nil
}

// readItems returns the items of input, and the error that ended it if any.
func readItems(input string, null, lines bool) ([]string, error) {
	sio := NewIO(iotest.HalfReader(strings.NewReader(input)), nil, nil)
	in := newItemReader(sio.in, null, lines)
	var items []string
	for {
		item, err := in.next()
		if err != nil {
			if err.Error() == "EOF" {
				err = nil
			}
			return items, err
		}
		items = append(items, item)
	}
}

// Items quoted in any way are read back as they were.
func TestXargsRandomQuoting(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		lines := i%2 == 0
		var items []string
		var in strings.Builder
		for n := r.Intn(5); n > 0; n-- {
			in.WriteString([]string{"", " ", "\t "}[r.Intn(3)])
			item := ""
			if r.Intn(4) == 0 {
				in.WriteString([]string{`''`, `""`}[r.Intn(2)])
			}
			for m := 1 + r.Intn(6); m > 0; m-- {
				c := []string{"a", "b", "\xff", "\u00e9", " ", "\t", "'", `"`, `\`, "\n"}[r.Intn(10)]
				item += c
				switch k := r.Intn(3); {
				case k == 0 && c != "'" && c != "\n":
					in.WriteString("'" + c + "'")
				case k == 1 && c != `"` && c != "\n":
					in.WriteString(`"` + c + `"`)
				default:
					in.WriteString(`\` + c)
				}
			}
			items = append(items, item)
			if lines {
				in.WriteString([]string{"\n", "\n\n", "\n \n"}[r.Intn(3)])
			} else {
				in.WriteString([]string{" ", "\t", "\n", " \n "}[r.Intn(4)])
			}
		}
		got, err := readItems(in.String(), false, lines)
		if err != nil || !slices.Equal(got, items) {
			t.Fatalf("%q, lines %v: %v\n got %q\nwant %q", in.String(), lines, err, got, items)
		}
	}
}

func FuzzXargs(f *testing.F) {
	f.Add("a 'b c'\\ d\n\"e\"\n")
	f.Add("a\x00\x00 'b")
	f.Fuzz(func(t *testing.T, in string) {
		items, err := readItems(in, true, false)
		text := strings.Join(items, "\x00")
		if err != nil || text != in && text+"\x00" != in {
			t.Errorf("-0 of %q: %q, %v", in, items, err)
		}
		for _, lines := range []bool{false, true} {
			items, err := readItems(in, false, lines)
			if !strings.ContainsAny(in, `'"\`) {
				want := strings.FieldsFunc(in, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
				if lines {
					want = nil
					for _, l := range strings.Split(in, "\n") {
						if l = strings.TrimLeft(l, " \t"); l != "" {
							want = append(want, l)
						}
					}
				}
				if err != nil || !slices.Equal(items, want) {
					t.Errorf("%q, lines %v: %v\n got %q\nwant %q", in, lines, err, items, want)
				}
			}
		}
	})
}

// Results come as they are made.
func TestXargsPrintsAtOnce(t *testing.T) {
	var out lockedBuilder
	sh := New()
	done := make(chan bool)
	go func() {
		sh.Run("echo 0 60 | xargs -n 1 -t sleep", NewIO(nil, &out, &out))
		close(done)
	}()
	for end := time.Now().Add(5 * time.Second); out.String() != "sleep 0\nsleep 60\n"; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("output %q", out.String())
		}
	}
	sh.Interrupt()
	<-done
}
