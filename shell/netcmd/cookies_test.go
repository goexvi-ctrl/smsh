package netcmd

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// What a site sets, and what another URL gets of it.
func TestCookieRules(t *testing.T) {
	const a = "https://www.example.com/dir/doc"
	for _, tc := range []struct{ from, set, to, want string }{
		{a, "n=v", a, "n=v"},
		{a, "n=v", "https://www.example.com/dir", "n=v"},
		{a, "n=v", "https://www.example.com/dir/sub/x", "n=v"},
		{a, "n=v", "https://www.example.com/direct", ""},
		{a, "n=v", "https://www.example.com/", ""},
		{a, "n=v", "https://WWW.Example.com.:8443/dir/", "n=v"},
		{a, "n=v; path=/", "https://www.example.com", "n=v"},
		{a, "n=v; path=/", "http://www.example.com", "n=v"},
		{a, "n=v; path=dir", a, "n=v"},
		{"https://www.example.com", "n=v", "https://www.example.com/x", "n=v"},

		// The domain.
		{a, "n=v; path=/", "https://example.com/", ""},
		{a, "n=v; path=/", "https://x.www.example.com/", ""},
		{a, "n=v; path=/; domain=www.example.com", "https://x.www.example.com/", "n=v"},
		{a, "n=v; path=/; domain=example.com", "https://example.com/", "n=v"},
		{a, "n=v; path=/; Domain=.EXAMPLE.com", "https://other.example.com/", "n=v"},
		{a, "n=v; path=/; domain=example.com", "https://badexample.com/", ""},
		{a, "n=v; path=/; domain=", "https://x.www.example.com/", ""},
		{a, "n=v; path=/; domain=other.com", "https://other.com/", ""},
		{a, "n=v; path=/; domain=x.www.example.com", "https://x.www.example.com/", ""},
		{a, "n=v; path=/; domain=ample.com", a, ""},
		{a, "n=v; path=/; domain=com", a, ""},
		{"https://shop.co.uk/", "n=v; domain=co.uk", "https://shop.co.uk/", ""},
		{"https://me.github.io/", "n=v; domain=github.io", "https://me.github.io/", ""},
		{"https://github.io/", "n=v; domain=github.io", "https://github.io/", "n=v"},
		{"https://github.io/", "n=v; domain=github.io", "https://me.github.io/", ""},
		{"http://10.0.0.1/", "n=v; domain=0.0.1", "http://10.0.0.1/", ""},
		{"http://10.0.0.1/", "n=v; domain=10.0.0.1", "http://10.0.0.1/", "n=v"},
		{"http://[fe80::1]/", "n=v", "http://[fe80::1]:80/", "n=v"},
		{"https://bücher.example/", "n=v", "https://xn--bcher-kva.example/", "n=v"},
		{"http://ipad.local/", "n=v; domain=local", "http://other.local/", ""},

		// Encryption.
		{a, "n=v; secure", "http://www.example.com/dir/", ""},
		{a, "n=v; secure", a, "n=v"},
		{"http://www.example.com/", "n=v; secure", "https://www.example.com/", ""},
		{"http://localhost/", "n=v; secure", "http://localhost/", "n=v"},
		{a, "__Secure-n=v", a, ""},
		{a, "__Secure-n=v; secure", a, "__Secure-n=v"},
		{a, "__Host-n=v; secure; path=/", a, "__Host-n=v"},
		{a, "__Host-n=v; secure; path=/dir", a, ""},
		{a, "__Host-n=v; secure; path=/; domain=www.example.com", a, ""},

		// The name and the value.
		{a, `n={"a":1, "b"}`, a, `n={"a":1, "b"}`},
		{a, `n="q"`, a, `n="q"`},
		{a, " n = a=b ; path=/", a, "n=a=b"},
		{a, "n=", a, "n="},
		{a, "n", a, ""},
		{a, "=v", a, ""},
		{a, "", a, ""},
		{a, "n=a\tb", a, ""},
		{a, "n=" + strings.Repeat("v", 4096), a, ""},

		// The time.
		{a, "n=v; max-age=0", a, ""},
		{a, "n=v; max-age=-5", a, ""},
		{a, "n=v; max-age=60; expires=Thu, 01 Jan 1970 00:00:00 GMT", a, "n=v"},
		{a, "n=v; expires=Fri, 31 Dec 2100 23:59:59 GMT; max-age=0", a, ""},
		{a, "n=v; max-age=99999999999999999999", a, "n=v"},
		{a, "n=v; max-age=soon", a, "n=v"},
		{a, "n=v; expires=Thu, 01 Jan 1970 00:00:00 GMT", a, ""},
		{a, "n=v; expires=never", a, "n=v"},
	} {
		j := &cookieJar{}
		j.receive(mustURL(t, tc.from), []string{tc.set})
		if got := j.header(mustURL(t, tc.to)); got != tc.want {
			t.Errorf("%.60q from %s: %s gets %q, not %q", tc.set, tc.from, tc.to, got, tc.want)
		}
	}
}

func TestCookieJar(t *testing.T) {
	j := &cookieJar{}
	at, plain := mustURL(t, "https://example.com/a/b"), mustURL(t, "http://example.com/a/b")
	j.receive(at, []string{"one=1; path=/", "two=2; path=/a", "three=3; path=/", "key=good; path=/; secure"})
	j.receive(at, []string{"one=new; path=/"})
	if got, want := j.header(at), "two=2; one=new; three=3; key=good"; got != want {
		t.Errorf("sent %q, not %q", got, want)
	}
	// Anybody on the way can answer for http.
	j.receive(plain, []string{"key=bad; path=/", "key=bad; path=/a", "key=bad; path=/; domain=example.com",
		"key=; path=/; max-age=0", "one=; path=/; max-age=0"})
	if got, want := j.header(at), "two=2; three=3; key=good"; got != want {
		t.Errorf("after http sent %q, not %q", got, want)
	}
	// Too many, or too long.
	var many []string
	for i := range 60 {
		many = append(many, "n"+strconv.Itoa(i)+"="+strings.Repeat("v", 1000))
	}
	j = &cookieJar{}
	j.receive(at, many)
	if got := j.header(at); len(j.all) != 50 || len(got) > 8190 || !strings.HasSuffix(got, "v") {
		t.Errorf("%d cookies kept, %d bytes sent", len(j.all), len(got))
	}
}

func TestCookieTime(t *testing.T) {
	for text, want := range map[string]string{
		"Wed, 09 Jun 2027 10:18:14 GMT":     "2027-06-09 10:18:14",
		"Wed, 09-Jun-27 10:18:14 GMT":       "2027-06-09 10:18:14",
		"Wednesday, 9-June-2027 1:8:4 GMT":  "2027-06-09 01:08:04",
		"Wed Jun  9 10:18:14 2027":          "2027-06-09 10:18:14",
		"Sun, 06 Nov 1994 08:49:37 GMT":     "1994-11-06 08:49:37",
		"06-Nov-94 08:49:37":                "1994-11-06 08:49:37",
		"Fri, 31 Dec 9999 23:59:59 GMT":     "9999-12-31 23:59:59",
		"Tue, 30 Feb 2027 10:00:00 GMT":     "",
		"Tue, 02 Feb 2027 24:00:00 GMT":     "",
		"Tue, 02 Feb 2027":                  "",
		"02 2027 10:00:00":                  "",
		"Feb 2027 10:00:00":                 "",
		"02 Feb 10:00:00":                   "",
		"2027-02-02T10:00:00Z":              "",
		"":                                  "",
		"99999999999999999999 Feb 10:00:00": "",
	} {
		got := ""
		if at, ok := cookieTime(text); ok {
			got = at.Format(time.DateTime)
		}
		if got != want {
			t.Errorf("%q is %q, not %q", text, got, want)
		}
	}
}

func TestCookieLines(t *testing.T) {
	for line, want := range map[string]string{
		"example.com\tFALSE\t/\tTRUE\t0\tn\tv\n":               "example.com\tFALSE\t/\tTRUE\t0\tn\tv\n",
		".Example.com\tTRUE\t/\tFALSE\t1700000000.5\tn\tv\r\n": ".example.com\tTRUE\t/\tFALSE\t1700000000\tn\tv\n",
		"#HttpOnly_.example.com\tTRUE\t/\tFALSE\t5\tn\ta b=c":  "#HttpOnly_.example.com\tTRUE\t/\tFALSE\t5\tn\ta b=c\n",
		"example.com\tTRUE\t/\tFALSE\t-1\tn\n":                 ".example.com\tTRUE\t/\tFALSE\t0\tn\t\n",
		"# example.com\tFALSE\t/\tTRUE\t0\tn\tv\n":             "",
		"example.com\tFALSE\t/\tTRUE\tsoon\tn\tv\n":            "",
		"example.com FALSE / TRUE 0 n v\n":                     "",
		"example.com\tFALSE\t/\tTRUE\t0\tn\tv\x01\n":           "",
		"example.com\tFALSE\t/\tTRUE\t0\tn\tv\tw\n":            "",
		"\n": "",
	} {
		got := ""
		if c := parseCookieLine(line); c != nil {
			got = c.line()
		}
		if got != want {
			t.Errorf("%q is %q, not %q", line, got, want)
		}
	}
}

// cookieServer sets the cookies in the query, and shows at other paths what it got.
func cookieServer(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", told)
	mux.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		w.Header()["Set-Cookie"] = r.URL.Query()["c"]
		if to := r.URL.Query().Get("to"); to != "" {
			w.Header().Set("Location", to)
			w.WriteHeader(302)
		}
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

const cookieHead = "# Netscape HTTP Cookie File\n# Cookies can be logins: show this file to nobody.\n\n"

func TestCurlCookies(t *testing.T) {
	server := cookieServer(t)
	other := strings.Replace(server, "127.0.0.1", "localhost", 1)
	sh, dir := newShell(t)
	write(t, dir, "notes", "my notes\n")
	runCases(t, sh, server, []testCase{
		// Without a file there are none.
		{"curl -L 'URL/set?c=a=1&to=/end'", "GET /end <>\n0\n"},
		{"curl -L -b '' 'URL/set?c=a=1&to=/end'", "GET /end Cookie=a=1 <>\n0\n"},
		{"curl -b '' 'URL/set?c=a=1' URL/two", "GET /two Cookie=a=1 <>\n0\n"},
		{"ls -a", "notes\n0\n"},

		{"curl -c jar 'URL/set?c=a=1&c=b=2%3Bmax-age=900%3Bpath=/%3Bhttponly'; sed 's/\t[0-9]\\{5,\\}\t/\tT\t/' jar",
			cookieHead + "127.0.0.1\tFALSE\t/\tFALSE\t0\ta\t1\n#HttpOnly_127.0.0.1\tFALSE\t/\tFALSE\tT\tb\t2\n0\n"},
		{"ls -l jar | cut -c1-10", "-rw-------\n0\n"},
		{"curl -b jar URL/x", "GET /x Cookie=a=1; b=2 <>\n0\n"},
		{"curl -j -b jar URL/x", "GET /x Cookie=b=2 <>\n0\n"},
		{"curl -b jar -b c=3 URL/x", "GET /x Cookie=a=1; b=2; c=3 <>\n0\n"},
		{"curl -b c=3 -b 'd=4; e=5' URL/x", "GET /x Cookie=c=3; d=4; e=5 <>\n0\n"},
		{"curl -b jar -b c=3 -H 'Cookie: h=1' URL/x", "GET /x Cookie=a=1; b=2; h=1 <>\n0\n"},
		{"curl -b - URL/x <jar", "GET /x Cookie=a=1; b=2 <>\n0\n"},
		// Those of 127.0.0.1 are not for localhost, nor is what -b says.
		{"curl -L -b jar -b c=3 'URL/set?to=" + other + "/x'", "GET /x <>\n0\n"},
		// A login, as an alias does it, and a logout.
		{"alias c='curl -b ~/.cookies -c ~/.cookies'\nc 'URL/set?c=s=1'; c URL/x; c 'URL/set?c=s=%3Bmax-age=0'; c URL/x",
			"GET /x Cookie=s=1 <>\nGET /x <>\n0\n"},
		{"cat .cookies; rm .cookies", cookieHead + "0\n"},
		{"curl -c - 'URL/set?c=a=1'", cookieHead + "127.0.0.1\tFALSE\t/\tFALSE\t0\ta\t1\n0\n"},
		{"curl -c /dev/null 'URL/set?c=a=1'", "0\n"},
		// -c alone begins anew.
		{"curl -c jar URL/x; cat jar", "GET /x <>\n" + cookieHead + "0\n"},

		{"curl -b none URL/x", "curl: none: no such file or directory; there are no cookies to send\nGET /x <>\n0\n"},
		{"curl -s -b none URL/x", "GET /x <>\n0\n"},
		// What cannot be read must not be written over.
		{"curl -b notes -c notes URL/x; cat notes",
			"curl: (26) notes: is not a file of cookies, in the format cookies.txt\nmy notes\n0\n"},
		{"curl -b . -c . URL/x", "curl: (26) .: is a directory\n26\n"},
		{"curl -c no/jar URL/x", "GET /x <>\ncurl: (23) no/jar: no such file or directory\n23\n"},
		{"curl -s -f -c no/jar http://127.0.0.1:1/", "7\n"},
	})
	if got := names(t, dir); got != "jar notes" {
		t.Errorf("left are %s", got)
	}
}

func TestWgetCookies(t *testing.T) {
	server := cookieServer(t)
	sh, dir := newShell(t)
	write(t, dir, "notes", "my notes\n")
	const set = "'URL/set?c=a=1&c=b=2%3Bmax-age=900%3Bpath=/&to=/end'"
	runCases(t, sh, server, []testCase{
		{"wget -qO- --save-cookies jar " + set + "; cookies -f jar | wc -l", "GET /end Cookie=a=1; b=2 <>\n       1\n0\n"},
		{"wget -qO- --load-cookies jar URL/x", "GET /x Cookie=b=2 <>\n0\n"},
		{"wget -qO- --save-cookies jar --keep-session-cookies " + set, "GET /end Cookie=a=1; b=2 <>\n0\n"},
		{"wget -qO- --load-cookies jar --header 'Cookie: c=3' URL/x", "GET /x Cookie=a=1; b=2; c=3 <>\n0\n"},
		{"wget -nv -O- --load-cookies none URL/x", "wget: none: no such file or directory; there are no cookies to send\n" +
			"GET /x <>\nURL/x -> standard output [10]\n0\n"},
		{"wget -qO- --load-cookies new --save-cookies new URL/x", "GET /x <>\n0\n"},
		{"wget -qO- --load-cookies notes URL/x", "wget: notes: is not a file of cookies, in the format cookies.txt\n3\n"},
		{"wget -qO- --save-cookies no/jar URL/x", "GET /x <>\nwget: no/jar: no such file or directory\n3\n"},
	})
}

func TestCookies(t *testing.T) {
	sh, dir := newShell(t)
	later := time.Now().Add(1000 * time.Hour)
	const head = "# Netscape HTTP Cookie File\n# my own comment\n\n"
	line := func(fields ...string) string { return strings.Join(fields, "\t") + "\n" }
	shop := line(".shop.example", "TRUE", "/", "TRUE", strconv.FormatInt(later.Unix(), 10), "session", "top secret")
	www := line("#HttpOnly_www.shop.example", "FALSE", "/cart", "FALSE", "0", "id", "7")
	old := line("old.example", "FALSE", "/", "FALSE", "1000", "session", "x")
	odd := "a line of another kind\n"
	all := head + shop + www + odd + old
	write(t, dir, ".cookies", all)
	when := later.Format("2006-01-02T15:04")
	const (
		wwwRow = "www.shop.example  /cart  id       session           -\n"
	)
	shopRow := ".shop.example     /      session  " + when + "  https\n"
	runCases(t, sh, "no server", []testCase{
		{"cookies", "old.example       /      session  expired           -\n" + shopRow + wwwRow + "0\n"},
		{"cookies shop.example", shopRow + wwwRow + "0\n"},
		{"cookies https://shop.example:8080/x?y", shopRow + wwwRow + "0\n"},
		{"cookies .Shop.Example session", ".shop.example  /  session  " + when + "  https\n0\n"},
		{"cookies -v old.example", "old.example  /  session  expired  -  x\n0\n"},
		{"cookies old.example -v", "old.example  /  session  expired  -  x\n0\n"},
		{"cookies -v | grep -c secret", "1\n0\n"},
		{"cookies x.shop.example", "cookies: no cookies for x.shop.example; it also gets those of shop.example\n1\n"},
		{"cookies op.example", "cookies: no cookies for op.example\n1\n"},

		// Nothing found leaves the file as it is.
		{"cookies -d shop.example none", "cookies: no cookie none for shop.example\n1\n"},
		{"cookies -x shop.example", "0\n"},
		{"cookies -d", "cookies: -d needs the site whose cookies to delete\n2\n"},
		{"cookies -d -x old.example", "cookies: only one of -d and -x can be used\n2\n"},
		{"cookies a b c", "cookies: too many arguments\n2\n"},
		{"cookies ''", "cookies: : is not the name of a site\n2\n"},
		{"cookies -f none", "cookies: none: no such file or directory\n1\n"},
		{"echo notes >notes; cookies -f notes", "cookies: notes: is not a file of cookies, in the format cookies.txt\n1\n"},
		{"cookies -f - old.example <.cookies", "old.example  /  session  expired  -\n0\n"},
		{"cookies -f - -d old.example <.cookies", "cookies: cannot delete from standard input\n2\n"},
		{"cookies | true", "0\n"},
	})
	if got := read(t, dir, ".cookies"); got != all {
		t.Errorf("the file has become %q", got)
	}

	// Of the rest nothing changes, whatever it is.
	if err := os.Symlink(".cookies", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	runCases(t, sh, "no server", []testCase{
		{"cookies -f link -d www.shop.example id", "www.shop.example  /cart  id  session  -\n0\n"},
		{"ls -l .cookies | cut -c1-10; readlink link", "-rw-------\n.cookies\n0\n"},
		{"cookies -x", "old.example  /  session  expired  -\n0\n"},
	})
	if got, want := read(t, dir, ".cookies"), head+shop+odd; got != want {
		t.Errorf("the file has become %q, not %q", got, want)
	}
	runCases(t, sh, "no server", []testCase{
		{"cookies -d shop.example", ".shop.example  /  session  " + when + "  https\n0\n"},
		{"unset HOME; cookies", "cookies: HOME is not set; name the file with -f\n1\n"},
	})
	if got := names(t, dir); got != ".cookies link notes" {
		t.Errorf("left are %s", got)
	}
}
