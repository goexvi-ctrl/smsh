package shell

import (
	"context"
	"fmt"
	"math/big"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSort(t *testing.T) {
	ones := strings.Repeat("1", 600) // more digits than a rank can count
	for _, tc := range []struct{ src, in, want string }{
		{"sort", "b\na\n\n_\nB\n\xff\né\na", "\nB\n_\na\na\nb\né\n\xff\n"},
		{"sort -r", "a\nc\nb\na\n", "c\nb\na\na\n"},
		{"sort -u", "b\na\nb\nB\n", "B\na\nb\n"},
		{"sort -ru", "a\nb\na\n", "b\na\n"},
		{"sort", "a\x00b\na\na\x00\n", "a\na\x00\na\x00b\n"},

		// Numbers.
		{"sort -n", "10\n9\n-1\n 2\nx\n", "-1\nx\n 2\n9\n10\n"},
		{"sort -n", "1.2.3\n1.10\n1-2\n1e3\n0.5\n.25\n", ".25\n0.5\n1-2\n1e3\n1.10\n1.2.3\n"},
		{"sort -n", "+5\n1,000\n2\n- 7\n--7\n", "+5\n- 7\n--7\n1,000\n2\n"},
		{"sort -nu", "0\n-0\n-\n\n00.0\n-.0\nx\n", "0\n"},
		{"sort -nu", "1\n01\n1.\n1.0\n 1x\n2\n", "1\n2\n"},
		{"sort -n", "12345678901234567891\n12345678901234567890\n9\n-12345678901234567891\n-12345678901234567890\n",
			"-12345678901234567891\n-12345678901234567890\n9\n12345678901234567890\n12345678901234567891\n"},
		{"sort -n", ".00000000000000000002\n0\n-.00000000000000000002\n-.0000000000000000001\n.00000000000000000001\n",
			"-.0000000000000000001\n-.00000000000000000002\n0\n.00000000000000000001\n.00000000000000000002\n"},
		{"sort -n", ones + "2\n" + ones + "1.5\n" + ones + "\n" + ones + "1\n-" + ones + "\n-" + ones + "1\n",
			"-" + ones + "1\n-" + ones + "\n" + ones + "\n" + ones + "1\n" + ones + "1.5\n" + ones + "2\n"},
		{"sort -nr", "1 a\n1 b\n2\n", "2\n1 b\n1 a\n"},

		// Case and blanks.
		{"sort -f", "b\nB\na\n_\nA\n", "A\na\nB\nb\n_\n"},
		{"sort -f", "éb\nÉa\nÉc\nz\n", "z\nÉa\néb\nÉc\n"},
		{"sort -fu", "é\nÉ\na\nA\n\xe9\n\xc9\n", "a\né\n\xc9\n\xe9\n"},
		{"sort -fu", "abcdefghI\nABCDEFGHi\nabcdefghj\n", "abcdefghI\nabcdefghj\n"},
		{"sort -b", "b\n  a\n\tc\n", "  a\nb\n\tc\n"},

		// Keys.
		{"sort -k 2", "a c\nb b\nc a\n", "c a\nb b\na c\n"},
		{"sort -k2,2 -k1,1", "b x\na y\na x\n", "a x\nb x\na y\n"},
		{"sort -k 2,2", "b x 1\na x 2\n", "a x 2\nb x 1\n"},
		{"sort -k 2,2n -k 1,1r", "a 10\nb 9\nc 10\n", "b 9\nc 10\na 10\n"},
		{"sort -k 2", "a  x\nb a\n", "a  x\nb a\n"}, // the blanks belong to the field
		{"sort -k 2b", "a  x\nb a\n", "b a\na  x\n"},
		{"sort -b -k 2", "a  x\nb a\n", "b a\na  x\n"},
		{"sort -k 1.2,1.2", "ab\nba\nc\n", "c\nba\nab\n"},
		{"sort -k 1.2,1.2", "éb1\nab0\nb\xffa\nxa\n", "xa\nab0\néb1\nb\xffa\n"},
		{"sort -k 1.2,1.0", "ab z\nbb a\n", "ab z\nbb a\n"},
		{"sort -t, -k1.3", "a,z\nb,y\n", "b,y\na,z\n"}, // beyond the field
		{"sort -k 3 -u", "b\na\nc c\n", "b\n"},         // no line has the key
		{"sort -k 2,1", "b 1\na 2\n", "a 2\nb 1\n"},    // the key is empty
		{"sort -k 99999999999999999999.99999999999999999999,99999999999999999999", "b\na\n", "a\nb\n"},
		{"sort -r -k 1,1n", "1 a\n1 b\n0 c\n", "0 c\n1 b\n1 a\n"}, // -r only for equal keys
		{"sort -r -k 1,1", "a 1\nb 1\na 2\n", "b 1\na 2\na 1\n"},
		{"sort -n -k 2,2f", "a 10\na 9\n", "a 10\na 9\n"}, // -n does not apply
		{"sort -u -k 1,1", "b 2\na 2\nb 1\na 1\n", "a 2\nb 2\n"},
		{"sort -ru -k 1,1", "b 2\na 2\nb 1\na 1\n", "b 2\na 2\n"},

		// Separators.
		{"sort -t , -k 2,2n", "a,10\nb,9\nc\nd,,1\n", "c\nd,,1\nb,9\na,10\n"},
		{"sort -t: -k2", "a:b\nb:a\n", "b:a\na:b\n"},
		{"sort -t ' ' -k 3", "a  2\nb  1\nc 0 3\n", "b  1\na  2\nc 0 3\n"},
		{"sort -t é -k 2", "aéz\nbéy\nc\xc3y\n", "c\xc3y\nbéy\naéz\n"},
		{`sort -t "$(printf '\t')" -k 2`, "a b\t2\nb a\t1\n", "b a\t1\na b\t2\n"},
		{"sort -t '\t' -k 2", "a b\t2\nb a\t1\n", "b a\t1\na b\t2\n"},
		{"sort -t - -k 2", "a-2\nb-1\n", "b-1\na-2\n"},
	} {
		if got, status := runIn(t, tc.src, tc.in); got != tc.want || status != 0 {
			t.Errorf("%s of %.80q: status %d\n got %.200q\nwant %.200q", tc.src, tc.in, status, got, tc.want)
		}
	}
}

func TestSortUsage(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"sort -t ''", "the separator is empty"},
		{"sort -t xy", `more than one character: "xy"`},
		{`sort -t '\t'`, `for a tab write -t "$(printf '\t')"`},
		{"sort -k ''", "a field number is missing"},
		{"sort -k x", "a field number is missing"},
		{"sort -k -1", "a field number is missing"},
		{"sort -k 1,", "a field number is missing"},
		{"sort -k 0", "fields are counted from 1"},
		{"sort -k 1,0", "fields are counted from 1"},
		{"sort -k 1.", "a character number is missing"},
		{"sort -k 1.0", "characters are counted from 1"},
		{"sort -k 1d", `'d' is not one of the letters`},
		{"sort -k 1,2,3", `',' is not one of the letters`},
		{"sort -c", "unknown option: -c"},
		{"sort -s", "unknown option: -s"},
	} {
		got, status := runIn(t, tc.src, "b\na\n")
		if status != 2 || !strings.HasPrefix(got, "sort: ") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: status %d, output %q", tc.src, status, got)
		}
	}
}

func TestSortFiles(t *testing.T) {
	dir := tempDir(t)
	os.WriteFile(filepath.Join(dir, "f"), []byte("b,2\na,10"), 0o666)
	os.WriteFile(filepath.Join(dir, "g"), []byte("c,1\n"), 0o666)
	for _, tc := range []struct {
		src, want string
		status    int
	}{
		{"sort -t, -k2n f g", "c,1\nb,2\na,10\n", 0},
		{"echo d,3 | sort -t, -k2n f - g", "c,1\nb,2\nd,3\na,10\n", 0},
		{"sort -k 1 nope f", "sort: nope: no such file or directory\na,10\nb,2\n", 1},
		{"sort -k 1 . g", "sort: .: is a directory\nc,1\n", 1},
		{"sort -k 1 f g | head -n 1", "a,10\n", 0},
		{"seq 100000 | sort -nr | head -n 1", "100000\n", 0},
		{"sort -n f >f; cat f", "", 0}, // the shell empties it first
	} {
		if got, status := timedRun(t, dir, tc.src); got != tc.want || status != tc.status {
			t.Errorf("%s: status %d\n got %q\nwant %q", tc.src, status, got, tc.want)
		}
	}
}

// An interrupt ends the sorting itself, not only the reading before it.
func TestSortInterrupt(t *testing.T) {
	for _, keys := range []sortKeys{nil, {{start: sortPos{field: 1}, numeric: true}}} {
		ctx, cancel := context.WithCancel(context.Background())
		l := &sortLines{ctx: ctx, keys: keys}
		for range 300000 {
			l.lines = append(l.lines, fmt.Sprint(rand.Int()))
		}
		cancel()
		if len(keys) == 0 {
			l.sortText()
		} else {
			l.sortByKeys()
		}
		// It looks for the interrupt every 4096 steps, and then calls all
		// lines equal, which the sort notices after a few looks at each. To
		// sort this many takes it some 20.
		if !l.halted || l.steps > 4*len(l.lines) {
			t.Errorf("keys %v: halted %v after %d steps", keys, l.halted, l.steps)
		}
	}

	// While it compares.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l := &sortLines{ctx: ctx, keys: sortKeys{{start: sortPos{field: 1}, numeric: true}}}
	for range 2000000 {
		l.lines = append(l.lines, fmt.Sprint(rand.Int()))
	}
	done := make(chan bool)
	go func() {
		l.sortByKeys()
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still sorting")
	}
	if !l.halted {
		t.Error("over before the interrupt")
	}
}

// randomNumber returns the text of a number, which may have no digits, or up to
// longest of them on each side of the point.
func randomNumber(r *rand.Rand, longest int) string {
	digits := func(max int) string {
		b := make([]byte, r.Intn(max+1))
		for i := range b {
			b[i] = "00019"[r.Intn(5)]
		}
		return string(b)
	}
	text := []string{"", "", "-"}[r.Intn(3)] + digits(longest)
	if r.Intn(2) == 0 {
		text += "." + digits(longest)
	}
	return text
}

// Numbers compare as their exact values do.
func TestSortNumbers(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	exact := func(text string) *big.Rat {
		sign := ""
		if rest, ok := strings.CutPrefix(text, "-"); ok {
			sign, text = "-", rest
		}
		v, ok := new(big.Rat).SetString(sign + "0" + strings.TrimSuffix(text, "."))
		if !ok {
			t.Fatalf("not a number: %q", text)
		}
		return v
	}
	key := sortKey{start: sortPos{field: 1}, numeric: true}
	for range 50000 {
		longest := []int{2, 5, 25, 25, 700}[r.Intn(5)]
		a, b := randomNumber(r, longest), randomNumber(r, longest)
		if r.Intn(3) == 0 { // close to each other
			b = a + "1"
		}
		want := exact(a).Cmp(exact(b))
		if got := key.compare(key.value(a, ""), key.value(b, "")); got != want {
			t.Fatalf("%q and %q: %d, want %d", a, b, got, want)
		}
	}
}

func randomSortArgs(r *rand.Rand) []string {
	pos := func(first int) string {
		text := fmt.Sprint(1 + r.Intn(4))
		if r.Intn(2) == 0 {
			text += fmt.Sprintf(".%d", first+r.Intn(5))
		}
		for _, c := range "bfnr" {
			if r.Intn(6) == 0 {
				text += string(c)
			}
		}
		return text
	}
	var args []string
	for _, o := range []string{"-b", "-f", "-n", "-r", "-u"} {
		if r.Intn(4) == 0 {
			args = append(args, o)
		}
	}
	if r.Intn(2) == 0 {
		args = append(args, "-t", string(", :\t0"[r.Intn(5)]))
	}
	for range r.Intn(4) {
		key := pos(1)
		if r.Intn(3) > 0 {
			key += "," + pos(0)
		}
		args = append(args, "-k", key)
	}
	return args
}

func randomSortLine(r *rand.Rand) string {
	var b strings.Builder
	for range r.Intn(5) {
		b.WriteString([]string{"", " ", " ", ",", ",", "  ", "\t", ":"}[r.Intn(8)])
		if r.Intn(2) == 0 {
			b.WriteString(randomNumber(r, []int{2, 5, 25}[r.Intn(3)]))
		} else {
			for range r.Intn(5) {
				b.WriteByte("abAB_[+"[r.Intn(7)])
			}
		}
	}
	return b.String()
}

// The system's sort is the measure, on input that is ASCII and has no numbers
// of hundreds of digits, which that of macOS gets wrong.
func TestSortLikeSystem(t *testing.T) {
	const system = "/usr/bin/sort"
	if runtime.GOOS != "darwin" {
		t.Skip("compared only with the sort of macOS")
	}
	for seed := range int64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(seed))
			for range 100 {
				args := randomSortArgs(r)
				var in strings.Builder
				for range r.Intn(15) {
					in.WriteString(randomSortLine(r) + "\n")
				}
				cmd := exec.Command(system, args...)
				cmd.Env = []string{"LC_ALL=C"}
				cmd.Stdin = strings.NewReader(in.String())
				want, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s %q: %v: %s", system, args, err, want)
				}
				got, _ := runIn(t, "sort '"+strings.Join(args, "' '")+"'", in.String())
				if len(args) == 0 {
					got, _ = runIn(t, "sort", in.String())
				}
				if got != string(want) {
					t.Fatalf("sort %q of %q\n got %q\nwant %q", args, in.String(), got, want)
				}
			}
		})
	}
}

// No key and no input makes it panic, and what comes out is what went in.
func FuzzSort(f *testing.F) {
	f.Add("2,2n", ",", "a,1\nb,-2\n")
	f.Add("1.2b,3.0fr", "", " é \xff\t x\n")
	f.Add("2.3,1.1", "é", "éé\xc3\n0.0\n")
	f.Fuzz(func(t *testing.T, key, sep, in string) {
		var keys sortKeys
		var separator sortSep
		if keys.Set(key, nil) != nil || sep != "" && separator.Set(sep, nil) != nil {
			return
		}
		l := &sortLines{ctx: context.Background(), sep: string(separator), keys: keys, lines: strings.Split(in, "\n")}
		l.sortByKeys()
		seen := make([]bool, len(l.lines))
		for i, item := range l.order {
			if seen[item.line] {
				t.Fatalf("line %d is there twice", item.line)
			}
			seen[item.line] = true
			if i > 0 && l.compareKeys(l.order[i-1], item) > 0 {
				t.Fatalf("%q before %q", l.lines[l.order[i-1].line], l.lines[item.line])
			}
		}
		if len(l.order) != len(l.lines) {
			t.Fatalf("%d of %d lines", len(l.order), len(l.lines))
		}
	})
}
