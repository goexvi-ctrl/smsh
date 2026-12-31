package shell

import "testing"

// Text that is not ASCII, or not even UTF-8, comes through as it is, however
// it is quoted.
func TestNonASCII(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"echo \u00e9 \"\u00e9\" '\u00e9' \\\u00e9 a\\\u00e9\"\u6f22\"", "\u00e9 \u00e9 \u00e9 \u00e9 a\u00e9\u6f22\n"},
		{"x=\u6f22\u5b57; echo $x ${y:-\u00e9} \"${y:-\u00e9}\" ${x#\u6f22} ${#x}", "\u6f22\u5b57 \u00e9 \u00e9 \u5b57 2\n"},
		{"cat <<END\n\u00e9 $((1+1))\nEND", "\u00e9 2\n"},
		{"case \u00e9 in ?) echo one;; esac; case \u00e9 in \u00e9) echo same;; esac", "one\nsame\n"},
		{"[ \u00e9 = '\u00e9' ] && echo \U0001f44d", "\U0001f44d\n"},
		{"echo \xff\"\xfe\"", "\xff\xfe\n"},
	} {
		if got, status := runIn(t, tc.src, ""); got != tc.want || status != 0 {
			t.Errorf("%s: got %q status %d, want %q", tc.src, got, status, tc.want)
		}
	}
	const files = "mkdir \u00e9 && echo a >\u00e9/\u6f22.txt && echo * */* \u00e9/\u6f22* && cat '\u00e9/\u6f22.txt'"
	if got, _ := timedRun(t, tempDir(t), files); got != "\u00e9 \u00e9/\u6f22.txt \u00e9/\u6f22.txt\na\n" {
		t.Errorf("file names: got %q", got)
	}
}
