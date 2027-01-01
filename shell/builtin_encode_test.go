package shell

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
)

func TestBase64(t *testing.T) {
	const bad = "base64: standard input: not valid base64\n"
	for _, tc := range []struct {
		cmd, in, want string
		status        int
	}{
		{"base64", "", "\n", 0},
		{"base64", "a", "YQ==\n", 0},
		{"base64", "a\xff\x00\n", "Yf8ACg==\n", 0},
		{"base64 -", "abc", "YWJj\n", 0},
		{"base64 -w 0", "abcabc", "YWJjYWJj\n", 0},
		{"base64 -w4", "abcabc", "YWJj\nYWJj\n", 0},
		{"base64 -w 3", "abcabc", "YWJ\njYW\nJj\n", 0},
		{"base64 -w 100", "abc", "YWJj\n", 0},
		{"base64 -w 4", "", "", 0},
		{"base64 -w -1", "", "base64: the width cannot be negative: -1\n", 2},
		{"base64 -w 010", "abcabcabc", "YWJjYWJjYW\nJj\n", 0},
		{"base64 a b", "", "base64: usage: base64 [-d] [-w width] [file]\n", 1},
		{"base64 nope", "", "base64: nope: no such file or directory\n", 1},
		{"base64 .", "", "base64: .: is a directory\n", 1},
		{"base64 -i f 2>/dev/null", "", "", 2},

		{"base64 -d", "", "", 0},
		{"base64 -d", " \r\n\t", "", 0},
		{"base64 -D", "YWJj\n", "abc", 0},
		{"base64 -d -w 7", "Y W\r\nJ\tj\n\nYQ=\n=\n", "abca", 0},
		{"base64 -d", "+/+/", "\xfb\xff\xbf", 0},
		// Without all or part of the padding.
		{"base64 -d", "YWJjYQ", "abca", 0},
		{"base64 -d", "YWJjYWI\n", "abcab", 0},
		{"base64 -d", "YQ=", "a", 0},
		// The bits that padding leaves over do not matter.
		{"base64 -d", "YR==", "a", 0},
		// Two files, one after the other.
		{"base64 -d", "YQ==\nYWI=\nYWJj\n", "aababc", 0},

		{"base64 -d", "Y", bad, 1},
		{"base64 -d", "YWJjY\n", "abc" + bad, 1},
		{"base64 -d", "=", bad, 1},
		{"base64 -d", "Y===", bad, 1},
		{"base64 -d", "YWJj=", "abc" + bad, 1},
		{"base64 -d", "YQ===", "a" + bad, 1},
		{"base64 -d", "YQ=x", "a" + bad, 1},
		{"base64 -d", "YWJjYW!JjYWJj", "abca" + bad, 1},
		{"base64 -d", "YWJj\x00", "abc" + bad, 1},
		{"base64 -d", "YW-_", "a" + bad, 1},
		{"base64 -d", "YWJj\xc3\xa9", "abc" + bad, 1},
	} {
		if got, status := runIn(t, tc.cmd, tc.in); got != tc.want || status != tc.status {
			t.Errorf("%s of %q: status %d, output %q, want %q", tc.cmd, tc.in, status, got, tc.want)
		}
	}
}

// Whatever sizes it is read in, the text is that of the library, and decodes
// to what it was.
func TestBase64Random(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := range 300 {
		size := rnd.Intn(200)
		if i%10 == 0 {
			size = rnd.Intn(100000)
		}
		data := make([]byte, size)
		rnd.Read(data)
		width := rnd.Intn(80)
		text := base64.StdEncoding.EncodeToString(data)
		var want strings.Builder
		for width > 0 && len(text) > width {
			want.WriteString(text[:width] + "\n")
			text = text[width:]
		}
		want.WriteString(text)
		if width == 0 || text != "" {
			want.WriteString("\n")
		}
		var out, back, errs bytes.Buffer
		in := iotest.HalfReader(bytes.NewReader(data))
		status := New().Run(fmt.Sprint("base64 -w ", width), NewIO(in, &out, &errs))
		if status != 0 || out.String() != want.String() {
			t.Fatalf("width %d, %d bytes: status %d, wrong output", width, size, status)
		}
		status = New().Run("base64 -d", NewIO(iotest.DataErrReader(&out), &back, &errs))
		if status != 0 || !bytes.Equal(back.Bytes(), data) || errs.Len() > 0 {
			t.Fatalf("width %d, %d bytes: status %d, errors %q, decodes to something else", width, size, status, errs.String())
		}
	}
}

// decode64 agrees with the library about what is base64, but for what it
// allows on purpose: blanks, missing padding and padding between groups.
func FuzzBase64Decode(f *testing.F) {
	for _, s := range []string{"", "YWJj", "YQ==", "YQ", "Y", "YQ=x", "=", "Y Q\n==", "YQ==YWI=", "YW\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		var got bytes.Buffer
		out := &textOut{sio: &IO{out: &got}}
		err := decode64(out, iotest.OneByteReader(strings.NewReader(text)))

		plain := strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(text)
		var want []byte
		var wantErr error
		for len(plain) > 0 && wantErr == nil {
			group := plain[:min(4, len(plain))]
			plain = plain[len(group):]
			if len(group) > 1 && len(group) < 4 {
				group = (group + "==")[:4]
			}
			var data []byte
			data, wantErr = base64.StdEncoding.DecodeString(group)
			if wantErr == nil {
				want = append(want, data...)
			}
		}
		if (err != nil) != (wantErr != nil) {
			t.Fatalf("%q: error %v, want %v", text, err, wantErr)
		}
		// After an error there may be the bytes of an unfinished group.
		if !bytes.HasPrefix(got.Bytes(), want) || err == nil && got.Len() != len(want) || got.Len() > len(want)+2 {
			t.Fatalf("%q: %q, want %q", text, got.Bytes(), want)
		}
	})
}

func TestSha256sum(t *testing.T) {
	const (
		empty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
		abc   = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	)
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "a b"), []byte("abc"), 0o666)
	os.WriteFile(filepath.Join(dir, "e"), nil, 0o666)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"sha256sum </dev/null", empty + "  -\n", 0},
		{"printf abc | sha256sum", abc + "  -\n", 0},
		{"printf abc | sha256sum ./e - 'a b'", empty + "  ./e\n" + abc + "  -\n" + abc + "  a b\n", 0},
		{"sha256sum nope . e", "sha256sum: nope: no such file or directory\nsha256sum: .: is a directory\n" + empty + "  e\n", 1},
		{"sha256sum -c e 2>/dev/null", "", 2},
	} {
		sh := inDir(t, dir)
		if got := output(sh, tc.src); got != tc.want || sh.Status() != tc.status {
			t.Errorf("%s: status %d, output %q, want %q", tc.src, sh.Status(), got, tc.want)
		}
	}
	data := make([]byte, 100001)
	rand.New(rand.NewSource(1)).Read(data)
	if got, _ := runIn(t, "sha256sum", string(data)); got != fmt.Sprintf("%x  -\n", sha256.Sum256(data)) {
		t.Errorf("wrong sum: %s", got)
	}
}

// All of them work with constant memory.
func TestEncodeMemory(t *testing.T) {
	const size = 32 << 20
	for _, cmd := range []string{"base64", "base64 -w 76", "base64 -d", "sha256sum"} {
		var before runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		in := &heapReader{r: io.LimitReader(&repeater{text: "abcdefg\n"}, size), left: size}
		var errs strings.Builder
		if status := New().Run(cmd, NewIO(in, io.Discard, &errs)); status != 0 && cmd != "base64 -d" {
			t.Errorf("%s: status %d, errors %q", cmd, status, errs.String())
		}
		if in.left != 0 {
			t.Errorf("%s: %d bytes unread", cmd, in.left)
		}
		if in.most > before.HeapAlloc+4<<20 {
			t.Errorf("%s: %d MB in use", cmd, (in.most-before.HeapAlloc)>>20)
		}
	}
}

func TestEncodeStops(t *testing.T) {
	dir := tempDir(t)
	for _, src := range []string{
		"base64 /dev/zero >/dev/null",
		"base64 -w 1 /dev/zero >/dev/null",
		"base64 </dev/zero >/dev/null",
		"base64 /dev/zero | base64 -d >/dev/null",
		"sha256sum /dev/zero",
		"sha256sum </dev/zero",
	} {
		if out, status := interruptRun(t, dir, src); status != 130 || out != "" {
			t.Errorf("%s: status %d, output %q", src, status, out)
		}
	}
	for _, tc := range []struct{ src, want string }{
		{"base64 -w 4 /dev/zero | head -n 1", "AAAA\n"},
		{"while :; do echo YQo=; done | base64 -d | head -n 1", "a\n"},
		{"while :; do sha256sum /dev/null; done | head -n 1 | cut -c 1-4", "e3b0\n"},
	} {
		if out, status := timedRun(t, dir, tc.src); out != tc.want || status != 0 {
			t.Errorf("%s: status %d, output %q", tc.src, status, out)
		}
	}
	// Both ways the text before an error in reading or writing counts, and a
	// failed write ends the reading.
	for _, cmd := range []string{"base64", "base64 -w 5", "base64 -d"} {
		in := &countReader{r: &repeater{text: "abcd"}}
		var errs strings.Builder
		status := New().Run(cmd, NewIO(in, &fullDisk{room: 100000, err: errors.New("disk full")}, &errs))
		if status != 1 || errs.String() != "base64: write error: disk full\n" || in.total > 1<<20 {
			t.Errorf("%s: status %d, errors %q, %d bytes read", cmd, status, errs.String(), in.total)
		}
		var out strings.Builder
		errs.Reset()
		broken := io.MultiReader(strings.NewReader("abcdabcd"), iotest.ErrReader(errors.New("bad disk")))
		status = New().Run(cmd, NewIO(broken, &out, &errs))
		if status != 1 || errs.String() != "base64: standard input: bad disk\n" || out.Len() < 6 {
			t.Errorf("%s: status %d, output %q, errors %q", cmd, status, out.String(), errs.String())
		}
	}
}
