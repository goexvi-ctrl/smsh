package netcmd

import (
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const document = "0123456789abcdefghij"

// told writes what the server got: the method, the path, some headers, the body.
func told(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	fmt.Fprintf(w, "%s %s", r.Method, r.URL.RequestURI())
	for _, name := range []string{"Authorization", "Content-Type", "Cookie", "X-A"} {
		if v := r.Header.Values(name); len(v) > 0 {
			fmt.Fprintf(w, " %s=%s", name, strings.Join(v, "|"))
		}
	}
	fmt.Fprintf(w, " <%s>\n", body)
}

var modified = time.Date(2024, 3, 5, 10, 0, 0, 0, time.UTC)

// webServer is a server for the tests. Another one is at /other.
func webServer(t *testing.T) (server string, waiting chan struct{}) {
	t.Helper()
	other := httptest.NewServer(http.HandlerFunc(told))
	t.Cleanup(other.Close)
	waiting = make(chan struct{}, 10)
	var busyFor, cutAt atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", told)
	mux.HandleFunc("/doc", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		http.ServeContent(w, r, "", modified, strings.NewReader(document))
	})
	mux.HandleFunc("/whole", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, document) })
	mux.HandleFunc("/empty", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/binary", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "a\x00b") })
	mux.HandleFunc("/none", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nothing", 404) })
	mux.HandleFunc("/to/{code}", func(w http.ResponseWriter, r *http.Request) {
		var code int
		fmt.Sscan(r.PathValue("code"), &code)
		w.Header().Set("Location", "/end")
		w.WriteHeader(code)
	})
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/end", 302)
	})
	mux.HandleFunc("/spaces", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/the end?a=b c")
		w.WriteHeader(302)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", 302) })
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "file:///etc/passwd")
		w.WriteHeader(302)
	})
	mux.HandleFunc("/cookie", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
		http.Redirect(w, r, "/end", 302)
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "ann" || password != "p:q" {
			w.WriteHeader(401)
			return
		}
		io.WriteString(w, "welcome\n")
	})
	// Two of three answers are bad.
	mux.HandleFunc("/busy", func(w http.ResponseWriter, r *http.Request) {
		if busyFor.Add(1)%3 != 0 {
			http.Error(w, "later", 503)
			return
		}
		io.WriteString(w, "now\n")
	})
	// Of each answer come only 7 bytes, and then the connection ends.
	mux.HandleFunc("/cut", func(w http.ResponseWriter, r *http.Request) {
		cutAt.Add(1)
		w.Header().Set("ETag", `"1"`)
		http.ServeContent(&cutter{w, 7}, r, "", time.Time{}, strings.NewReader(document))
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "begin\n")
		w.(http.Flusher).Flush()
		waiting <- struct{}{}
		<-r.Context().Done()
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL, waiting
}

type cutter struct {
	http.ResponseWriter
	left int
}

func (c *cutter) Write(p []byte) (int, error) {
	if len(p) <= c.left {
		c.left -= len(p)
		return c.ResponseWriter.Write(p)
	}
	c.ResponseWriter.Write(p[:c.left])
	c.ResponseWriter.(http.Flusher).Flush()
	panic(http.ErrAbortHandler)
}

func TestCurl(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	write(t, dir, "f.txt", "one\r\ntwo\n")
	write(t, dir, ".netrc", "machine 127.0.0.1 login ann password p:q\n")
	const form = " Content-Type=application/x-www-form-urlencoded"
	runCases(t, sh, server, []testCase{
		{"curl URL/doc", document + "0\n"},
		{"curl URL/a URL/b", "GET /a <>\nGET /b <>\n0\n"},
		{"curl " + strings.TrimPrefix(server, "http://") + "/a", "GET /a <>\n0\n"},
		{"curl URL/a -H 'X-A: 1, 2' --header 'X-A: 3'", "GET /a X-A=1, 2|3 <>\n0\n"},
		{"curl 'URL/a?b=c d'", "curl: (3) URL/a?b=c d: there is a space in the URL; write it as %20\n3\n"},
		{"curl -G -d 'b=c d' URL/a", "curl: (3) -G: there is a space in the data; use --data-urlencode\n3\n"},
		{"curl -G --data-urlencode 'b=c d' URL/a", "GET /a?b=c+d <>\n0\n"},
		{"curl -b 'a=b; c=d' URL/a", "GET /a Cookie=a=b; c=d <>\n0\n"},

		{"curl -d a=1 -d 'b=2, 3' URL/", "POST /" + form + " <a=1&b=2, 3>\n0\n"},
		{"curl -d '' URL/", "POST /" + form + " <>\n0\n"},
		{"curl -d @f.txt URL/", "POST /" + form + " <onetwo>\n0\n"},
		{"curl --data-binary @f.txt URL/", "POST /" + form + " <one\r\ntwo\n>\n0\n"},
		{"curl --data-raw @f.txt URL/", "POST /" + form + " <@f.txt>\n0\n"},
		{"echo in | curl -d @- URL/", "POST /" + form + " <in>\n0\n"},
		{"echo in | curl -d @- URL/a URL/b", "POST /a" + form + " <in>\nPOST /b" + form + " <in>\n0\n"},
		{"echo in | curl -T - URL/a URL/b",
			"PUT /a <in\n>\ncurl: (65) what was read from standard input cannot be sent again\n65\n"},
		{"curl --data-urlencode 'q=a b&é' --data-urlencode '=x/' --data-urlencode n@f.txt URL/",
			"POST /" + form + " <q=a+b%26%C3%A9&x%2F&n=one%0D%0Atwo%0A>\n0\n"},
		{"curl -G -d a=1 -d b=2 'URL/?z=0'", "GET /?z=0&a=1&b=2 <>\n0\n"},
		{"curl --json '{\"a\":[1,2]}' URL/", "POST / Content-Type=application/json <{\"a\":[1,2]}>\n0\n"},
		{"curl -X PUT -d x -H 'Content-Type: a/b' URL/", "PUT / Content-Type=a/b <x>\n0\n"},
		{"curl -XDELETE URL/a", "DELETE /a <>\n0\n"},
		{"curl -T f.txt URL/up/", "PUT /up/f.txt <one\r\ntwo\n>\n0\n"},
		{"echo in | curl -T - URL/up", "PUT /up <in\n>\n0\n"},
		{"curl -d @none URL/", "curl: (26) none: no such file or directory\n26\n"},

		{"curl -u ann:p:q URL/login", "welcome\n0\n"},
		{"curl http://ann:p%3Aq@" + strings.TrimPrefix(server, "http://") + "/login", "welcome\n0\n"},
		{"curl -n URL/login", "welcome\n0\n"},
		{"curl -f URL/login", "curl: (22) The requested URL returned error: 401\n22\n"},
		{"curl -u ann URL/login", "curl: (67) no password: there is no terminal on which to ask for the password\n67\n"},

		{"curl URL/none", "nothing\n0\n"},
		{"curl -f URL/none", "curl: (22) The requested URL returned error: 404\n22\n"},
		{"curl -sf URL/none", "22\n"},
		{"curl -sSf URL/none", "curl: (22) The requested URL returned error: 404\n22\n"},
		{"curl -s --fail-with-body URL/none", "nothing\n22\n"},
		{"curl -s URL/cut", document[:7] + "18\n"},
		{"curl", "curl: (2) no URL given\n2\n"},
		{"curl foo://x", "curl: (1) Protocol \"foo\" not supported\n1\n"},
		{"curl --proto =https URL/a", "curl: (1) Protocol \"http\" not supported\n1\n"},
		{"curl 'http://a b/'", "curl: (3) http://a b/: there is a space in the URL; write it as %20\n3\n"},
		{"curl -s http://127.0.0.1:1/", "7\n"},
		{"curl -I -d x URL/", "curl: (2) only one of -I, -d, -F and -T can be used\n2\n"},
		{"curl -G -d a=1 -F b=2 URL/", "curl: (2) only one of -I, -d, -F and -T can be used\n2\n"},
		{"curl -G -d a=1 -T f.txt URL/", "curl: (2) only one of -I, -d, -F and -T can be used\n2\n"},
		{"curl -G -I -d a=1 URL/none | head -n 1", "HTTP/1.1 404 Not Found\n0\n"},
		{"curl --proto =HTTPS,Http URL/a", "GET /a <>\n0\n"},

		{"curl -r 2-4 URL/doc", "2340\n"},
		{"curl -C 15 URL/doc", "fghij0\n"},
		{"curl -C 15 URL/whole", "curl: (33) The server does not go on at byte 15. Cannot resume\n33\n"},
		{"curl -C 5 URL/none", "curl: (22) The requested URL returned error: 404\n22\n"},
		{"curl -C - URL/doc", "curl: (2) -C - needs a file, with -o or -O\n2\n"},

		{"curl -w '%{http_code} %{size_download} %{content_type} 1%%\\n' URL/doc", document + "200 20 text/plain 1%\n0\n"},
		{"echo '%{http_code}' >w; curl -w @w URL/a", "GET /a <>\n200\n0\n"},
		{"echo '%{http_code}' | curl -w @- URL/a URL/b", "GET /a <>\n200\nGET /b <>\n200\n0\n"},
		{"curl -w @none URL/a", "curl: (26) -w: none: no such file or directory\n26\n"},
		{"curl -L -d abc -w '%{num_redirects} %{url_effective} %{method} %{size_upload}\\n' URL/to/307",
			"POST /end" + form + " <abc>\n1 URL/end POST 3\n0\n"},
		{"curl -w '%{redirect_url}\\n' URL/to/301", "URL/end\n0\n"},
		{"curl -s -w '%{http_code} %{exitcode}\\n' http://127.0.0.1:1/", "000 7\n7\n"},
		{"curl -i URL/doc | grep -v Date", "HTTP/1.1 200 OK\nAccept-Ranges: bytes\nContent-Length: 20\nContent-Type: text/plain\n" +
			"Last-Modified: Tue, 05 Mar 2024 10:00:00 GMT\n\n" + document + "\n0\n"},
		{"curl -I URL/doc | grep -c -e '^HTTP/1.1 200' -e '^Content-Length: 20$' -e 0123", "2\n0\n"},
		{"curl --retry 2 --retry-delay 0.001 URL/busy 2>/dev/null", "now\n0\n"},
		{"curl -s --retry 1 --retry-delay 0.001 URL/busy; curl -s URL/busy", "later\nnow\n0\n"},
	})
}

func TestCurlRedirects(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	write(t, dir, "f.txt", "file")
	const form = " Content-Type=application/x-www-form-urlencoded"
	const ann = " Authorization=Basic YW5uOnA="
	runCases(t, sh, server, []testCase{
		{"curl URL/to/302", "0\n"},
		{"curl -L URL/to/302", "GET /end <>\n0\n"},
		{"curl -L -d x URL/to/301", "GET /end <>\n0\n"},
		{"curl -L -d x URL/to/303", "GET /end <>\n0\n"},
		{"curl -L -d x URL/to/308", "POST /end" + form + " <x>\n0\n"},
		{"curl -L -X POST -d x URL/to/302", "POST /end <>\n0\n"},
		{"curl -L -T f.txt URL/to/302", "PUT /end <file>\n0\n"},
		{"echo in | curl -L -T - URL/to/307", "curl: (65) what was read from standard input cannot be sent again\n65\n"},
		{"curl -L --max-redirs 0 -w '%{http_code} %{num_redirects} %{redirect_url}\n' URL/to/302",
			"curl: (47) Maximum (0) redirects followed\n302 0 URL/end\n47\n"},
		{"curl -L --max-redirs 0 URL/a", "GET /a <>\n0\n"},
		{"curl --max-redirs 0 URL/to/302", "0\n"},
		{"curl -L --max-redirs 2 URL/loop", "curl: (47) Maximum (2) redirects followed\n47\n"},
		{"curl -L URL/file", "curl: (1) redirected to file:///etc/passwd: unsupported protocol\n1\n"},

		// A login is only for the server that it was given for, and that includes
		// the port.
		{"curl -L -u ann:p -b a=b URL/to/302", "GET /end" + ann + " Cookie=a=b <>\n0\n"},
		{"curl -L -u ann:p -b a=b -H 'X-A: 1' URL/other", "GET /end X-A=1 <>\n0\n"},
		{"curl -L URL/spaces", "GET /the%20end?a=b%20c <>\n0\n"},
		{"curl -L -H 'Authorization: Bearer t' -H 'Cookie: a=b' URL/other", "GET /end <>\n0\n"},
		{"curl --location-trusted -u ann:p URL/other", "GET /end" + ann + " <>\n0\n"},
	})
}

func TestCurlFiles(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	runCases(t, sh, server, []testCase{
		{"curl URL/doc -o a; cat a", document + "0\n"},
		{"curl -O URL/doc?x=1; cat doc", document + "0\n"},
		{"curl -s -o b -O URL/whole URL/doc; cat b", document + "0\n"},
		{"curl -o no/a URL/doc", "curl: (23) no/a: no such file or directory\n23\n"},
		{"curl --create-dirs -o new/a URL/doc; cat new/a", document + "0\n"},
		{"curl --output-dir new -O URL/doc; cat new/doc", document + "0\n"},
		{"curl -O URL/", "curl: (23) The URL has no name of a file at its end, for -O\n23\n"},
		{"curl -O URL/a/..", "curl: (23) The URL has no name of a file at its end, for -O\n23\n"},
		{"curl -o e URL/empty; cat e", "0\n"},
		// What fails does not touch the file that is there.
		{"curl -s -f -o a URL/none; curl -s -o a http://127.0.0.1:1/; cat a", document + "0\n"},
		{"printf 01234 >p; curl -C - -o p URL/doc; cat p", document + "0\n"},
		{"curl -C - -o p URL/doc; cat p", document + "0\n"},
		{"printf 01234 >p; curl -s -C - -o p URL/whole; curl -s -C - -o p URL/none; cat p", "012340\n"},
		{"curl -R -o t URL/doc; ls -l t | grep -c 'Mar  5  2024'", "1\n0\n"},
		{"curl -D h -o a URL/doc; head -n 1 h", "HTTP/1.1 200 OK\n0\n"},
		{"curl -L -D h -o a -o b URL/to/302 URL/none; grep HTTP h", "HTTP/1.1 302 Found\nHTTP/1.1 200 OK\nHTTP/1.1 404 Not Found\n0\n"},
		{"curl -o 1 -o 2 URL/1 --url URL/2 --url URL/3 -- URL/4; cat 1 2", "GET /3 <>\nGET /4 <>\nGET /1 <>\nGET /2 <>\n0\n"},
		{"curl -s -o a -w '%{filename_effective}\\n' URL/doc", "a\n0\n"},
	})
	if got := names(t, filepath.Join(dir, "new")); got != "a doc" {
		t.Errorf("files: %s", got)
	}
}

func TestCurlForm(t *testing.T) {
	var got []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength <= 0 {
			t.Error("no Content-Length")
		}
		m, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		for {
			p, err := m.NextPart()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(p)
			got = append(got, fmt.Sprintf("%s|%s|%s|%s", p.FormName(), p.FileName(), p.Header.Get("Content-Type"), data))
		}
	}))
	defer s.Close()
	sh, dir := newShell(t)
	write(t, dir, "a.txt", "text")
	write(t, dir, "b", "bytes")
	if out := printed(sh, "curl -F 'n=1, 2' -F f=@a.txt -F g=@b -F 'h=@b;type=x/y;filename=c d' -F 'i=<a.txt' -F 'j=a;b' --form-string 'k=@b;type=x' "+
		`-F 'l=@b;type=x/y;filename="q;r\"s"' -F 'm=@a.txt; filename="q;r" ; type=text/plain' -F 'n=a;b' `+s.URL); out != "" {
		t.Errorf("prints %q", out)
	}
	want := []string{"n|||1, 2", "f|a.txt|text/plain|text", "g|b|application/octet-stream|bytes", "h|c d|x/y|bytes",
		"i|||text", "j|||a;b", "k|||@b;type=x",
		"l|q;r%22s|x/y|bytes", "m|q;r|text/plain|text", "n|||a;b"}
	if !slices.Equal(got, want) {
		t.Errorf("sent %q\n not %q", got, want)
	}
}

// busyServer answers 503 to the first request for a path, and tells of the next
// one. After that for /gone it takes no more connections.
func busyServer(t *testing.T) *httptest.Server {
	seen := map[string]bool{}
	var mu sync.Mutex
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		again := seen[r.URL.Path]
		seen[r.URL.Path] = true
		mu.Unlock()
		if again {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
				told(w, r)
				return
			}
			n := r.FormValue("n")
			if file, _, err := r.FormFile("n"); err == nil {
				data, _ := io.ReadAll(file)
				n = "file " + string(data)
			}
			fmt.Fprintf(w, "n=%s m=%s\n", n, r.FormValue("m"))
			return
		}
		io.Copy(io.Discard, r.Body)
		if r.URL.Path == "/gone" {
			s.Listener.Close()
			w.Header().Set("Connection", "close")
		}
		w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
		http.Error(w, "later", 503)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestCurlRetry(t *testing.T) {
	s := busyServer(t)
	sh, dir := newShell(t)
	write(t, dir, "f.txt", "file")
	const again = "curl -s -S --retry 2 --retry-delay 0.001 "
	const form = " Content-Type=application/x-www-form-urlencoded"
	runCases(t, sh, s.URL, []testCase{
		// Standard input is sent again, or that fails.
		{"printf in | " + again + "-d @- URL/1", "POST /1" + form + " <in>\n0\n"},
		{"printf in | " + again + "-F n=@- -F 'm=<f.txt' URL/2", "n=file in m=file\n0\n"},
		{"printf in | " + again + "-F 'n=<-' -F 'm=<-' URL/3", "n=in m=\n0\n"},
		{again + "-T f.txt URL/4", "PUT /4 <file>\n0\n"},
		{"printf in | " + again + "-w '%{http_code}\n' -T - URL/5",
			"curl: (65) The requested URL returned error: 503; what was read from standard input cannot be sent again\n503\n65\n"},
		{"printf in | " + again + "--retry-all-errors -T - URL/5 URL/6",
			"PUT /5 <in>\ncurl: (65) what was read from standard input cannot be sent again\n65\n"},

		{again + "-D h URL/7; grep HTTP h", "GET /7 <>\n" + "HTTP/1.1 503 Service Unavailable\nHTTP/1.1 200 OK\n0\n"},
		// What -w prints is of the last try.
		{again + "-w '%{size_header}\n' URL/8; curl -s -D h URL/8; wc -c <h | tr -d ' '", "GET /8 <>\n112\nGET /8 <>\n112\n0\n"},
		{again + "-R -o t URL/9; ls -l t | grep -c 'Mar  5  2024'", "0\n1\n"},
		{"curl -s --retry 1 --retry-connrefused --retry-delay 0.001 -w '%{http_code} %{size_header} %{time_starttransfer}" +
			" %{time_connect} <%{remote_ip}> <%{remote_port}>\n' URL/gone", "000 0 0.000000 0.000000 <> <>\n7\n"},
	})
}

// As long as nothing has been read, standard input can be sent in the next try.
func TestCurlRetryUnread(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	s := &http.Server{Addr: addr, Handler: http.HandlerFunc(told)}
	defer s.Close()
	go func() {
		time.Sleep(50 * time.Millisecond)
		s.ListenAndServe()
	}()
	sh, _ := newShell(t)
	runCases(t, sh, "http://"+addr, []testCase{
		{"printf in | curl -s --retry 100 --retry-delay 0.02 --retry-connrefused -T - URL/a", "PUT /a <in>\n0\n"},
	})
}

func TestOnce(t *testing.T) {
	sh, _ := newShell(t)
	b, err := (&command{sh: sh, in: strings.NewReader("in")}).fileBody("-", "")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := b.reader()
	second, _ := b.reader()
	if data, err := io.ReadAll(second); string(data) != "in" || err != nil {
		t.Errorf("read %q, %v", data, err)
	}
	if _, err := first.Read(make([]byte, 1)); err != errOnce {
		t.Errorf("the other one: %v", err)
	}
	if _, err := b.reader(); err != errOnce {
		t.Errorf("a third one: %v", err)
	}
}

func TestTLS(t *testing.T) {
	s := httptest.NewUnstartedServer(http.HandlerFunc(told))
	s.Config.ErrorLog = nil
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()
	sh, dir := newShell(t)
	write(t, dir, "ca.pem", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})))
	write(t, dir, "bad.pem", "nothing")
	runCases(t, sh, s.URL, []testCase{
		{"curl -s URL/a", "60\n"},
		{"wget -q URL/a", "5\n"},
		{"curl -k -w '%{http_version}\\n' URL/a", "GET /a <>\n2\n0\n"},
		{"curl --http1.1 -k -w '%{http_version}\\n' URL/a", "GET /a <>\n1.1\n0\n"},
		{"curl --cacert ca.pem URL/a", "GET /a <>\n0\n"},
		{"curl --cacert bad.pem URL/a", "curl: (2) bad.pem: no certificates in it\n2\n"},
		{"wget -qO- --no-check-certificate URL/a", "GET /a <>\n0\n"},
	})
}

// The proxies are in the variables of the shell, and not in those of the process.
func TestProxy(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "proxy for", r.URL)
	}))
	defer proxy.Close()
	sh, _ := newShell(t)
	runCases(t, sh, proxy.URL, []testCase{
		{"http_proxy=URL; curl http://a.test/x", "proxy for http://a.test/x\n0\n"},
		{"wget -qO- http://a.test/x", "proxy for http://a.test/x\n0\n"},
		{"wget -t 1 -q --no-proxy http://127.0.0.1:1/", "4\n"},
		{"no_proxy=127.0.0.1; curl -s http://127.0.0.1:1/", "7\n"},
		{"unset http_proxy; HTTP_PROXY=URL; curl -s http://127.0.0.1:1/", "7\n"},
		{"ALL_PROXY=URL; curl http://a.test/x", "proxy for http://a.test/x\n0\n"},
		{"unset ALL_PROXY; curl -x URL http://127.0.0.1:1/x", "proxy for http://127.0.0.1:1/x\n0\n"},
		{"http_proxy=URL; curl -s -x '' http://127.0.0.1:1/", "7\n"},
		{"curl -s -x URL --noproxy '' http://127.0.0.1:1/x http://localhost:1/y",
			"proxy for http://127.0.0.1:1/x\nproxy for http://localhost:1/y\n0\n"},
		{"curl -s -x URL --noproxy 'a.test, 127.0.0.0/8' http://localhost:1/x http://a.test:1/y http://127.0.0.1:1/", "proxy for http://localhost:1/x\n7\n"},
		{"curl -s -x URL --noproxy .localhost http://127.0.0.1:1/x http://localhost:1/", "proxy for http://127.0.0.1:1/x\n7\n"},
		{"curl -s -x URL --noproxy '*' http://127.0.0.1:1/", "7\n"},
		{"curl -x ftp://x http://a.test/", "curl: (2) proxy ftp://x: unsupported kind of proxy\n2\n"},
	})
}

func TestStopping(t *testing.T) {
	server, waiting := webServer(t)
	for _, src := range []string{"curl URL/slow", "curl -o f URL/slow", "wget -q URL/slow", "curl --retry 5 URL/slow"} {
		sh, _ := newShell(t)
		stops(t, sh, strings.ReplaceAll(src, "URL", server), waiting)
	}
	sh, _ := newShell(t)
	runCases(t, sh, server, []testCase{
		{"curl -s -m 0.2 URL/slow", "begin\n28\n"},
		{"wget -q -t 2 -T 0.2 -O f URL/slow; echo $?; cat f", "4\nbegin\n0\n"},
	})
}

// A reader that has enough ends the transfer, without a word.
func TestPipe(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for {
			if _, err := io.WriteString(w, strings.Repeat("line\n", 1000)); err != nil {
				return
			}
		}
	}))
	defer s.Close()
	sh, _ := newShell(t)
	runCases(t, sh, s.URL, []testCase{
		{"curl URL | head -n 1", "line\n0\n"},
		{"wget -qO- URL | head -n 1", "line\n0\n"},
	})
}

func TestTerminal(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	k := &keyboard{typed: "p:q\r"}
	sh.SetTerminal(k)
	run := func(src, want string) {
		t.Helper()
		k.b.Reset()
		sh.Run(strings.ReplaceAll(src, "URL", server), newIO(k))
		if got := k.String(); got != want {
			t.Errorf("%s: the screen has %q, not %q", src, got, want)
		}
	}
	run("curl -s -u ann URL/login", "Password for ann: \nwelcome\n")
	run("curl URL/binary", "curl: (23) "+errBinary.Error()+"\n")
	run("curl -o - URL/binary", "a\x00b")
	k.b.Reset()
	sh.Run("curl -O "+server+"/doc", newIO(k))
	if got := k.String(); !strings.HasPrefix(got, "\r100%  20B of 20B") || !strings.HasSuffix(got, "\x1b[K\n") {
		t.Errorf("progress: %q", got)
	}
	if read(t, dir, "doc") != document {
		t.Error("the document is not whole")
	}
}

func TestWget(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	write(t, dir, ".netrc", "machine 127.0.0.1 login ann password p:q\n")
	const form = " Content-Type=application/x-www-form-urlencoded"
	runCases(t, sh, server, []testCase{
		{"wget URL/doc", "URL/doc\nsaving to doc\ndoc: saved 20 bytes\n\n0\n"},
		{"wget -nv URL/doc", "URL/doc -> doc.1 [20]\n0\n"},
		{"wget -q URL/doc; cat doc.2", document + "0\n"},
		{"wget -nc URL/doc", "doc: is there already\n0\n"},
		{"ls -l doc | grep -c 'Mar  5  2024'", "1\n0\n"},
		{"wget -N URL/doc", "URL/doc\ndoc: is not older than on the server\n0\n"},
		{"echo old >doc; wget -q -N URL/doc; cat doc", document + "0\n"}, // newer, but another size
		{"printf 01234 >doc; wget -nv -c URL/doc; cat doc", "URL/doc -> doc [20]\n" + document + "0\n"},
		{"wget -c URL/doc", "URL/doc\ndoc: is complete\n0\n"},
		{"printf 01234 >whole; wget -q -c URL/whole; cat whole", document + "0\n"},
		{"wget -qO- URL/a", "GET /a Authorization=Basic YW5uOnA6cQ== <>\n0\n"},
		{"wget -q -O two URL/doc URL/whole; cat two", document + document + "0\n"},
		{"wget -q -P new/er URL/doc; cat new/er/doc", document + "0\n"},
		{"echo URL/doc >list; wget -q -i list -O -", document + "0\n"},

		{"wget -q --post-data a=1 -O- URL/login; wget -q --user x --post-data a=1 -O- URL/", "welcome\n" +
			"POST / Authorization=Basic eDo=" + form + " <a=1>\n0\n"},
		{"wget -q --user x --method PUT --body-file two --header 'X-A: 1, 2' -O- URL/",
			"PUT / Authorization=Basic eDo=" + form + " X-A=1, 2 <" + document + document + ">\n0\n"},
		{"wget -q --user x -O- 'URL/a b?c=d e'", "GET /a%20b?c=d%20e Authorization=Basic eDo= <>\n0\n"},
		{"wget -q -O- URL/cookie", "GET /end Authorization=Basic YW5uOnA6cQ== Cookie=seen=1 <>\n0\n"},

		{"wget URL/none", "URL/none\nwget: URL/none: the server says 404 Not Found\n8\n"},
		{"wget -q -O two URL/none; cat two", document + document + "0\n"},
		{"wget -nv --user x URL/login", "wget: URL/login: the server wants a user and a password (401)\n6\n"},
		{"wget -q http://127.0.0.1:1/ URL/none URL/doc", "4\n"},
		{"wget -q --max-redirect 2 URL/loop", "8\n"},
		{"wget -q --max-redirect 0 URL/to/302", "8\n"},
		{"wget -q URL/file", "1\n"},
		{"wget --spider URL/doc", "URL/doc\nit is there: 20B text/plain\n0\n"},
		{"wget -q --spider URL/none", "8\n"},
		{"wget", "wget: no URL given\n2\n"},
		{"wget -nc -c URL/doc", "wget: -nc cannot be used with -N or -c\n2\n"},
	})
}

// A connection that ends too early is no reason to begin again, or to give up.
func TestWgetGoesOn(t *testing.T) {
	server, _ := webServer(t)
	sh, _ := newShell(t)
	const cut = "wget: The connection ended before all of it had come; trying again\n"
	runCases(t, sh, server, []testCase{
		{"wget -nv URL/cut; cat cut", cut + cut + "URL/cut -> cut [20]\n" + document + "0\n"},
		{"wget -q -O- URL/cut", document + "0\n"},
		{"wget -q -t 2 -O part URL/cut; echo $?; cat part", "4\n" + document[:14] + "0\n"},
	})
}

func TestWgetName(t *testing.T) {
	for _, tc := range [][2]string{
		{"http://h", "index.html"},
		{"http://h/a/", "index.html"},
		{"http://h/a/b.c", "b.c"},
		{"http://h/a%20b", "a b"},
		{"http://h/a?x=/y", "a?x=%2Fy"},
		// Nothing leads out of the directory.
		{"http://h/..", "index.html"},
		{"http://h/%2e%2e", "index.html"},
		{"http://h/..%2f..%2fetc%2fx", "..%2F..%2Fetc%2Fx"},
		{"http://h/a%0ab%00", "a%0Ab%00"},
		{"ftp://h/a;type=i", "a"},
	} {
		u, err := url.Parse(tc[0])
		if err != nil {
			t.Fatal(err)
		}
		if got := wgetName(u); got != tc[1] {
			t.Errorf("%s: %q, not %q", tc[0], got, tc[1])
		}
	}
}

// Two shells at once must not write to the same file.
func TestWgetAtOnce(t *testing.T) {
	server, _ := webServer(t)
	sh, dir := newShell(t)
	printed(sh, strings.Repeat("wget -q "+server+"/doc & ", 5)+"wait")
	if got := names(t, dir); got != "doc doc.1 doc.2 doc.3 doc.4" {
		t.Errorf("files: %s", got)
	}
	for _, name := range strings.Fields(names(t, dir)) {
		if got := read(t, dir, name); got != document {
			t.Errorf("%s has %q", name, got)
		}
	}
}

func TestParseURL(t *testing.T) {
	for _, tc := range [][2]string{
		{"a.com/x#part", "http://a.com/x"},
		{"a.com:8080?to=http://b.com", "http://a.com:8080?to=http://b.com"},
		{"FTP.a.com/x", "ftp://FTP.a.com/x"},
		{"HTTPS://a.com", "https://a.com"},
		{"http://[::1]:80/", "http://[::1]:80/"},
		{"", ""}, {"http:///x", ""}, {"http://a.com:x/", ""},
	} {
		got := ""
		if u, err := parseURL(tc[0]); err == nil {
			got = u.String()
		}
		if got != tc[1] {
			t.Errorf("%q: %q, not %q", tc[0], got, tc[1])
		}
	}
}

// What fails without a word, such as a server that hangs, is for -T.
func TestIdleConn(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sh, _ := newShell(t)
	runCases(t, sh, "http://"+l.Addr().String(), []testCase{
		{"wget -nv -t 1 -T 0.1 URL/", "wget: URL/: Timed out\n4\n"},
	})
}

// The name of a file can be "-", which elsewhere is standard output.
func TestWgetDash(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "dash") }))
	defer s.Close()
	sh, dir := newShell(t)
	if got := printed(sh, "wget -q "+s.URL+"/-; echo $?"); got != "0\n" || read(t, dir, "-") != "dash" {
		t.Errorf("prints %q, and the file has %q", got, read(t, dir, "-"))
	}
}

func TestFormParameters(t *testing.T) {
	for value, want := range map[string][3]string{
		"a":                              {"a", "", "-"},
		"a;b":                            {"a;b", "", "-"},
		"a;type=x/y":                     {"a", "x/y", "-"},
		`a;type=x/y;filename="q;r"`:      {"a", "x/y", "q;r"},
		`a; filename="q;type=z" ;type=x`: {"a", "x", "q;type=z"},
		`a;filename="\"\\"`:              {"a", "", `"\`},
		"a;filename=":                    {"a", "", ""},
		"a;type=x;b":                     {"a;type=x;b", "", "-"},
		`a;filename=b c`:                 {"a", "", "b c"},
	} {
		rest, kind, filename, named := formParameters(value)
		if !named {
			filename = "-"
		}
		if got := [3]string{rest, kind, filename}; got != want {
			t.Errorf("%s: %q, not %q", value, got, want)
		}
	}
}
