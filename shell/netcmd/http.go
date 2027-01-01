package netcmd

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// A network says how to get to the servers.
type network struct {
	v4, v6    bool          // only this version of IP
	connect   time.Duration // the most time to connect, or 0
	idle      time.Duration // the most time in which nothing comes, or 0
	insecure  bool          // do not check certificates
	cacert    string        // a file of certificates to trust in place of the system's, or ""
	gzip      bool          // ask for compressed documents
	http1     bool          // no HTTP/2
	proxy     text          // in place of those in the variables; an empty one is none
	noProxy   text          // in place of $no_proxy
	noProxies bool
}

// dial connects to addr.
func (n *network) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	kind := "tcp"
	switch {
	case n.v4:
		kind = "tcp4"
	case n.v6:
		kind = "tcp6"
	}
	conn, err := (&net.Dialer{Timeout: n.connect}).DialContext(ctx, kind, addr)
	if err != nil || n.idle == 0 {
		return conn, err
	}
	return &idleConn{conn, n.idle}, nil
}

// An idleConn fails if for some time nothing can be read or written.
type idleConn struct {
	net.Conn
	most time.Duration
}

func (c *idleConn) Read(p []byte) (int, error) {
	c.SetDeadline(time.Now().Add(c.most))
	return c.Conn.Read(p)
}

func (c *idleConn) Write(p []byte) (int, error) {
	c.SetDeadline(time.Now().Add(c.most))
	return c.Conn.Write(p)
}

// variable returns the first of the shell variables that is set.
func (c *command) variable(names ...string) string {
	for _, name := range names {
		if v, _ := c.sh.Var(name); v != "" {
			return v
		}
	}
	return ""
}

// transport returns what carries out HTTP requests.
func (c *command) transport(n *network) (*http.Transport, error) {
	conf := &tls.Config{InsecureSkipVerify: n.insecure}
	if n.cacert != "" {
		pem, err := os.ReadFile(c.sh.Path(n.cacert))
		if err != nil {
			return nil, fmt.Errorf("%s: %s", n.cacert, reason(err))
		}
		conf.RootCAs = x509.NewCertPool()
		if !conf.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("%s: no certificates in it", n.cacert)
		}
	}
	t := &http.Transport{
		DialContext:         n.dial,
		TLSClientConfig:     conf,
		TLSHandshakeTimeout: n.connect,
		ForceAttemptHTTP2:   !n.http1,
		DisableCompression:  !n.gzip,
	}
	// The variables are those of the shell, which the process does not have.
	// $HTTP_PROXY does not count, as for curl: a web server sets it for a CGI
	// script from what the client sends.
	all := c.variable("all_proxy", "ALL_PROXY")
	proxies := httpproxy.Config{
		HTTPProxy:  firstOf(c.variable("http_proxy"), all),
		HTTPSProxy: firstOf(c.variable("https_proxy", "HTTPS_PROXY"), all),
		NoProxy:    c.variable("no_proxy", "NO_PROXY"),
	}
	if n.noProxy.given {
		proxies.NoProxy = n.noProxy.value
	}
	if n.proxy.given {
		proxies.HTTPProxy, proxies.HTTPSProxy = n.proxy.value, n.proxy.value
	}
	for _, p := range []string{proxies.HTTPProxy, proxies.HTTPSProxy} {
		if p == "" {
			continue
		}
		// What is no proxy must not make the request go out without one.
		u, err := parseURL(p)
		if err != nil {
			return nil, fmt.Errorf("proxy %s: %v", p, err)
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, fmt.Errorf("proxy %s: unsupported kind of proxy", p)
		}
		if n.proxy.given {
			find := proxies.ProxyFunc()
			t.Proxy = func(r *http.Request) (*url.URL, error) {
				// It is for local servers too, for which find never returns it.
				if host := r.URL.Hostname(); !n.noProxy.given || local(host) && !listed(host, n.noProxy.value) {
					return u, nil
				}
				return find(r.URL)
			}
		}
	}
	if t.Proxy == nil && !n.noProxies {
		find := proxies.ProxyFunc()
		t.Proxy = func(r *http.Request) (*url.URL, error) { return find(r.URL) }
	}
	return t, nil
}

// local reports whether host is this one, by the names that the package httpproxy
// makes an exception for.
func local(host string) bool {
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}

// listed reports whether a local host is in the list of --noproxy.
func listed(host, list string) bool {
	ip := net.ParseIP(host)
	for _, name := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		_, block, err := net.ParseCIDR(name)
		switch {
		case name == "*", ip == nil && strings.EqualFold(strings.Trim(name, "."), host),
			ip != nil && ip.Equal(net.ParseIP(strings.Trim(name, "[]"))),
			ip != nil && err == nil && block.Contains(ip):
			return true
		}
	}
	return false
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var hasScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// parseURL makes a URL of what the user typed, where the http:// can be missing.
func parseURL(arg string) (*url.URL, error) {
	if !hasScheme.MatchString(arg) {
		scheme := "http://"
		if strings.HasPrefix(strings.ToLower(arg), "ftp.") {
			scheme = "ftp://"
		}
		arg = scheme + arg
	}
	u, err := url.Parse(arg)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, err
	}
	if u.Hostname() == "" {
		return nil, errors.New("no host in the URL")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}

// A body is what a request sends.
type body struct {
	open func() (io.ReadCloser, error)
	size int64 // or -1
	once bool  // it cannot be read a second time, as standard input
	kind string

	used atomic.Bool // reading has begun, which counts with once
}

var errOnce = errors.New("what was read from standard input cannot be sent again")

func (b *body) reader() (io.ReadCloser, error) {
	if !b.once {
		return b.open()
	}
	if b.used.Load() {
		return nil, errOnce
	}
	r, err := b.open()
	if err != nil {
		return nil, err
	}
	return &onceReader{ReadCloser: r, b: b}, nil
}

// A onceReader reads a body that cannot be read twice. If there are several, as
// the package http can still hold that of an earlier request, only the first
// that begins gets it.
type onceReader struct {
	io.ReadCloser
	b     *body
	begun bool
}

func (r *onceReader) Read(p []byte) (int, error) {
	if !r.begun && !r.b.used.CompareAndSwap(false, true) {
		return 0, errOnce
	}
	r.begun = true
	return r.ReadCloser.Read(p)
}

func textBody(data, kind string) *body {
	return &body{
		open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(data)), nil },
		size: int64(len(data)),
		kind: kind,
	}
}

// fileBody sends a file, or for "-" standard input.
func (c *command) fileBody(name, kind string) (*body, error) {
	if name == "-" {
		return &body{
			open: func() (io.ReadCloser, error) { return io.NopCloser(c.in), nil },
			size: -1, once: true, kind: kind,
		}, nil
	}
	fi, err := os.Stat(c.sh.Path(name))
	if err != nil {
		return nil, fmt.Errorf("%s: %s", name, reason(err))
	}
	b := &body{
		open: func() (io.ReadCloser, error) { return os.Open(c.sh.Path(name)) },
		size: fi.Size(), kind: kind,
	}
	switch {
	case fi.IsDir():
		return nil, fmt.Errorf("%s: is a directory", name)
	case !fi.Mode().IsRegular():
		b.size, b.once = -1, true
	}
	return b, nil
}

// A request is one that may be redirected.
type request struct {
	method string
	keep   bool // the method, whatever a redirection would make of it
	url    *url.URL
	header http.Header
	body   *body // or nil

	// login returns the user and the password for a URL. original says that it
	// is on the server of the first one.
	login   func(u *url.URL, original bool) (user, password string, ok bool)
	trusted bool // the login is for all servers
	follow  bool // redirections
	most    int  // so many of them; -1 is no limit
	allowed func(scheme string) bool
	jar     *cookieJar // or nil

	sent func(*http.Request)               // called for each request, or nil
	got  func(r *http.Response, last bool) // and for each answer
}

var (
	errRedirects = errors.New("too many redirections")
	errScheme    = errors.New("unsupported protocol")
)

// origin is what a login is for.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

// redirected returns where the answer leads, or nil.
func redirected(resp *http.Response) (*url.URL, error) {
	where := resp.Header.Get("Location")
	switch resp.StatusCode {
	case 301, 302, 303, 307, 308:
	default:
		where = ""
	}
	if where == "" {
		return nil, nil
	}
	u, err := resp.Request.URL.Parse(where)
	if err != nil {
		return nil, fmt.Errorf("redirected to what is no URL: %s", where)
	}
	if u.Fragment = ""; u.Host == "" && strings.HasPrefix(u.Scheme, "http") {
		return nil, fmt.Errorf("redirected to a URL without a host: %s", where)
	}
	return u, nil
}

// do sends the request, follows the redirections, and returns the last answer
// and how many there were before it. The package http would do this too, but it
// tells nothing of what is in between, and passes a login on to another port.
func (r *request) do(ctx context.Context, t http.RoundTripper) (resp *http.Response, hops int, err error) {
	method, body, at := r.method, r.body, r.url
	for ; ; hops++ {
		if strings.Contains(at.RawQuery, " ") {
			// The package url encodes those in the path, but not these, which
			// would end the URL in the request.
			to := *at
			to.RawQuery = strings.ReplaceAll(at.RawQuery, " ", "%20")
			at = &to
		}
		req, err := http.NewRequestWithContext(ctx, method, at.String(), nil)
		if err != nil {
			return nil, hops, err
		}
		req.Header = r.header.Clone()
		original := origin(at) == origin(r.url)
		if original {
			req.Host = req.Header.Get("Host") // or "", for that of the URL
		} else if !r.trusted {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
		}
		req.Header.Del("Host")
		if r.login != nil && req.Header.Get("Authorization") == "" {
			if user, password, ok := r.login(at, original || r.trusted); ok {
				req.SetBasicAuth(user, password)
			}
		}
		if r.jar != nil {
			if line := r.jar.header(at); line != "" {
				// One header, where the real curl sends a second one for that of -H.
				given := req.Header.Values("Cookie")
				req.Header.Set("Cookie", strings.Join(append([]string{line}, given...), "; "))
			}
		}
		switch {
		case body == nil:
			if r.body != nil {
				req.Header.Del("Content-Type") // of the body that is no longer sent
			}
		case body.size == 0:
			req.Body = http.NoBody
		default:
			if req.Body, err = body.reader(); err != nil {
				return nil, hops, err
			}
			req.ContentLength = body.size
			if !body.once {
				req.GetBody = body.open
			}
		}
		if body != nil && body.kind != "" && req.Header.Get("Content-Type") == "" {
			req.Header.Set("Content-Type", body.kind)
		}
		if r.sent != nil {
			r.sent(req)
		}
		resp, err := t.RoundTrip(req)
		if err != nil {
			return nil, hops, err
		}
		if r.jar != nil {
			r.jar.receive(at, resp.Header.Values("Set-Cookie"))
		}
		var next *url.URL
		if r.follow {
			if next, err = redirected(resp); err != nil {
				resp.Body.Close()
				return nil, hops, err
			}
		}
		if r.got != nil {
			r.got(resp, next == nil)
		}
		if next == nil {
			return resp, hops, nil
		}
		// Read, the connection can be used again.
		io.CopyN(io.Discard, resp.Body, 64<<10)
		resp.Body.Close()
		if r.most >= 0 && hops >= r.most {
			return nil, hops, errRedirects
		}
		if next.Scheme != "http" && next.Scheme != "https" || !r.allowed(next.Scheme) {
			return nil, hops, fmt.Errorf("redirected to %s: %w", next.Redacted(), errScheme)
		}
		code := resp.StatusCode
		if code == 303 && method != "HEAD" || (code == 301 || code == 302) && r.method == "POST" {
			if body = nil; !r.keep {
				method = "GET"
			}
		}
		at = next
	}
}

// contentRange reads the header of a part of a document. total is -1 if the
// server does not know it, and start is -1 in the answer to a bad range.
func contentRange(h http.Header) (start, total int64, ok bool) {
	rest, ok := strings.CutPrefix(h.Get("Content-Range"), "bytes ")
	part, all, ok2 := strings.Cut(rest, "/")
	if !ok || !ok2 {
		return 0, 0, false
	}
	start, total = -1, -1
	var err error
	if all != "*" {
		if total, err = strconv.ParseInt(all, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	if part != "*" {
		first, _, _ := strings.Cut(part, "-")
		if start, err = strconv.ParseInt(first, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	return start, total, true
}

// failure says in what way the network failed.
type failure int

const (
	failOther failure = iota
	failResolve
	failConnect
	failTimeout
	failTLS
	failCertificate
	failPartial // the connection ended too early
	failEmpty   // and before any answer
	failRedirects
	failScheme
	failOnce
)

// explain returns the kind of an error and what to tell the user.
func explain(err error) (failure, string) {
	var (
		ue     *url.Error
		dns    *net.DNSError
		op     *net.OpError
		cert   *tls.CertificateVerificationError
		record tls.RecordHeaderError
		alert  tls.AlertError
		ne     net.Error
	)
	if errors.As(err, &ue) {
		err = ue.Err
	}
	switch {
	case errors.Is(err, errRedirects):
		return failRedirects, err.Error()
	case errors.Is(err, errScheme):
		return failScheme, err.Error()
	case errors.Is(err, errOnce):
		return failOnce, err.Error()
	case errors.As(err, &dns) && !dns.IsTimeout:
		return failResolve, "Could not resolve host: " + dns.Name
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return failTimeout, "Timed out"
	case errors.As(err, &cert):
		return failCertificate, "The certificate of the server is not valid: " + cert.Err.Error()
	case errors.As(err, &record), errors.As(err, &alert), errors.Is(err, http.ErrSchemeMismatch):
		return failTLS, "TLS: " + err.Error()
	case errors.As(err, &op) && (op.Op == "dial" || op.Op == "proxyconnect" || op.Op == "socks connect"):
		for errors.As(op.Err, &op) { // that of a proxy has the one of the connection in it
		}
		to := ""
		if op.Addr != nil {
			to = " to " + op.Addr.String()
		}
		return failConnect, fmt.Sprintf("Failed to connect%s: %s", to, systemReason(op.Err))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return failPartial, "The connection ended before all of it had come"
	case errors.Is(err, io.EOF):
		return failEmpty, "Empty reply from server"
	case errors.As(err, &op):
		return failOther, "The connection was lost: " + systemReason(op.Err)
	}
	return failOther, err.Error()
}

// systemReason is what the system says of an error of the network, without the name of
// the call.
func systemReason(err error) string {
	var number syscall.Errno
	if !errors.As(err, &number) {
		return err.Error()
	}
	if number == syscall.EHOSTUNREACH && runtime.GOOS == "ios" {
		// Also what iOS says when the user does not let the app.
		return "no route to host. If it is on your own network, see that access is " +
			"allowed in Settings > Privacy & Security > Local Network."
	}
	return number.Error()
}

// protocol is the version as curl writes it.
func protocol(r *http.Response) string {
	if r.ProtoMajor == 2 {
		return "HTTP/2"
	}
	return r.Proto
}

// statusLine is the first line of an answer.
func statusLine(r *http.Response) string {
	return protocol(r) + " " + r.Status
}
