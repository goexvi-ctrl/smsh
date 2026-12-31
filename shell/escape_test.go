package shell

import "testing"

func TestEscapes(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`printf '\012'`, "\n"},
		{`printf '\101\x42\x4a!\n'`, "ABJ!\n"},
		{`printf '\0101'`, "\b1"},
		{`printf '\1018\7'`, "A8\a"},
		{`printf '\0'`, "\x00"},
		{`printf 'a\tb\e\\\q\x\xg'`, "a\tb\x1b\\\\q\\x\\xg"},
		{`printf '\303\251\n'`, "\u00e9\n"},
		{`printf '%s\054' a b`, "a,b,"},
		{`printf 'a\cb'`, "a"},
		{`printf 'a\'`, "a\\"},
		{`printf %b '\0101\101\x41\ta\cb'`, "AAA\ta"},
		{`echo -e '\0101\101\x41\n\'`, "A\\101A\n\\\n"},
		{`printf 'a\nb\n' | tr '\012' ,`, "a,b,"},
		{`echo a-b_c | tr '\055_' '\x41\102'`, "aAbBc\n"},
	} {
		if got, status := runIn(t, tc.src, ""); got != tc.want || status != 0 {
			t.Errorf("%s: got %q status %d, want %q", tc.src, got, status, tc.want)
		}
	}
}
