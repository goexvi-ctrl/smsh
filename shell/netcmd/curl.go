package netcmd

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	getopt "github.com/pborman/getopt/v2"
)

// The statuses of curl, by which scripts tell what went wrong.
const (
	curlScheme      = 1
	curlUsage       = 2
	curlURL         = 3
	curlResolve     = 6
	curlConnect     = 7
	curlDenied      = 9
	curlPartial     = 18
	curlHTTP        = 22
	curlWrite       = 23
	curlUpload      = 25
	curlRead        = 26
	curlTimeout     = 28
	curlRange       = 33
	curlTLS         = 35
	curlRedirects   = 47
	curlEmpty       = 52
	curlReceive     = 56
	curlCertificate = 60
	curlRewind      = 65
	curlLogin       = 67
	curlNotFound    = 78
)

// A curlError is a failure with its status.
type curlError struct {
	status int
	text   string
	again  bool // it may go better with --retry
}

func (e *curlError) Error() string { return e.text }

func curlErr(status int, format string, args ...any) *curlError {
	return &curlError{status: status, text: fmt.Sprintf(format, args...)}
}

// curlData collects the options for data in their order. Each of them is one
// curlData, of its own kind.
type curlData struct {
	kind string
	to   *[]curlPart
}

type curlPart struct{ kind, value string }

func (d *curlData) Set(value string, _ getopt.Option) error {
	*d.to = append(*d.to, curlPart{d.kind, value})
	return nil
}

func (d *curlData) String() string { return "" }

// curlRemote is -O, which takes its turn with -o.
type curlRemote struct{ to *[]curlPart }

func (r *curlRemote) Set(string, getopt.Option) error {
	*r.to = append(*r.to, curlPart{"remote", ""})
	return nil
}

func (r *curlRemote) String() string { return "" }
func (r *curlRemote) isFlag()        {}

// curlArg is --url, which takes its turn with the URLs alone.
type curlArg struct{ to *[]string }

func (a *curlArg) Set(value string, _ getopt.Option) error {
	*a.to = append(*a.to, value)
	return nil
}

func (a *curlArg) String() string { return "" }

type curlOptions struct {
	Append          bool       `getopt:"--append -a add to the file when uploading with FTP"`
	Agent           text       `getopt:"--user-agent=NAME -A the User-Agent to send"`
	Cookie          list       `getopt:"--cookie=DATA -b send these cookies, NAME=VALUE; ..., or those in the file DATA"`
	CookieJar       string     `getopt:"--cookie-jar=FILE -c write all cookies to FILE at the end"`
	CACert          string     `getopt:"--cacert=FILE trust the certificates in FILE, and not those of the system"`
	Compressed      bool       `getopt:"--compressed ask for a compressed answer, and expand it"`
	ConnectTimeout  float64    `getopt:"--connect-timeout=SECONDS the most time to connect"`
	Continue        string     `getopt:"--continue-at=OFFSET -C go on at OFFSET, or with - where the file ends"`
	CreateDirs      bool       `getopt:"--create-dirs create the directories for -o"`
	Data            curlData   `getopt:"--data=DATA -d send DATA, or with @FILE that file, by POST"`
	DataASCII       curlData   `getopt:"--data-ascii=DATA the same as -d"`
	DataBinary      curlData   `getopt:"--data-binary=DATA the same, with the ends of lines in a file"`
	DataRaw         curlData   `getopt:"--data-raw=DATA the same, but @ is nothing special"`
	DataURLEncode   curlData   `getopt:"--data-urlencode=DATA the same, encoded for a URL: TEXT, NAME=TEXT, @FILE or NAME@FILE"`
	DumpHeader      string     `getopt:"--dump-header=FILE -D write the headers to FILE"`
	Fail            bool       `getopt:"--fail -f fail if the server answers with an error, and print nothing"`
	FailWithBody    bool       `getopt:"--fail-with-body the same, but print the answer"`
	Form            curlData   `getopt:"--form=NAME=VALUE -F send a form; the value can be @FILE or <FILE"`
	FormString      curlData   `getopt:"--form-string=NAME=VALUE the same, but the value is only text"`
	Get             bool       `getopt:"--get -G put the data of -d into the URL"`
	Globoff         bool       `getopt:"--globoff -g take { } and [ ] in a URL as they are (always so)"`
	Header          list       `getopt:"--header=LINE -H send this header; NAME: takes one away"`
	Head            bool       `getopt:"--head -I print only the headers"`
	HTTP1           bool       `getopt:"--http1.1 do not use HTTP/2"`
	Include         bool       `getopt:"--include -i print the headers too"`
	Insecure        bool       `getopt:"--insecure -k do not check the certificate of the server"`
	IPv4            bool       `getopt:"--ipv4 -4 use only IPv4"`
	IPv6            bool       `getopt:"--ipv6 -6 use only IPv6"`
	JSON            curlData   `getopt:"--json=DATA send JSON by POST"`
	ListOnly        bool       `getopt:"--list-only -l list only the names in an FTP directory"`
	Location        bool       `getopt:"--location -L follow redirections"`
	JunkSession     bool       `getopt:"--junk-session-cookies -j leave out the cookies of a session that are in the file of -b"`
	LocationTrusted bool       `getopt:"--location-trusted the same, and give the password to any server"`
	MaxTime         float64    `getopt:"--max-time=SECONDS -m the most time for each transfer"`
	MaxRedirs       int        `getopt:"--max-redirs=NUM how many redirections to follow (50); -1 for any number"`
	Netrc           bool       `getopt:"--netrc -n take the user and the password from ~/.netrc"`
	NoBuffer        bool       `getopt:"--no-buffer -N write at once what comes (always so)"`
	NoProgress      bool       `getopt:"--no-progress-meter do not show the progress"`
	NoProxy         text       `getopt:"--noproxy=LIST the hosts to reach without a proxy"`
	Output          curlData   `getopt:"--output=FILE -o write to FILE and not to standard output"`
	OutputDir       string     `getopt:"--output-dir=DIR where to put the files of -o and -O"`
	ProgressBar     bool       `getopt:"--progress-bar -# show the progress (always so, on a terminal)"`
	Proto           string     `getopt:"--proto=LIST allow only these protocols, as in =https,http"`
	Proxy           text       `getopt:"--proxy=URL -x use this proxy"`
	Range           string     `getopt:"--range=RANGE -r get only these bytes, such as 0-99"`
	Referer         string     `getopt:"--referer=URL -e the Referer to send"`
	RemoteName      curlRemote `getopt:"--remote-name -O write to a file with the name at the end of the URL"`
	RemoteNameAll   bool       `getopt:"--remote-name-all -- -O for all URLs"`
	RemoteTime      bool       `getopt:"--remote-time -R give the file the time it has on the server"`
	Request         string     `getopt:"--request=METHOD -X the method, such as DELETE"`
	Retry           int        `getopt:"--retry=NUM try again so often if the server is busy or does not answer in time"`
	RetryAll        bool       `getopt:"--retry-all-errors try again after any error"`
	RetryConn       bool       `getopt:"--retry-connrefused try again also if there is no server"`
	RetryDelay      float64    `getopt:"--retry-delay=SECONDS how long to wait before that"`
	ShowError       bool       `getopt:"--show-error -S with -s, print errors all the same"`
	Silent          bool       `getopt:"--silent -s print neither progress nor errors"`
	TLS12           bool       `getopt:"--tlsv1.2 -- use TLS 1.2 or later (always so)"`
	Upload          string     `getopt:"--upload-file=FILE -T send FILE, or - for standard input"`
	URL             curlArg    `getopt:"--url=URL the same as URL alone"`
	User            string     `getopt:"--user=USER:PASSWORD -u log in"`
	Verbose         bool       `getopt:"--verbose -v show the headers in both directions"`
	WriteOut        string     `getopt:"--write-out=FORMAT -w print this at the end, such as %{http_code}"`
}

// A curl is one run of the command.
type curl struct {
	*command
	curlOptions
	data    []curlPart
	form    []curlPart
	targets []curlPart
	urls    []string
	posted  string        // what the options for data come to
	format  string        // of -w
	once    map[int]*body // by the part of the form, or -1 for -T: what is kept for the next request
	dump    *output       // for -D, or nil
	network *network
	trans   *http.Transport
	cookies string     // those of -b itself
	jar     *cookieJar // or nil, for no others
	allowed func(scheme string) bool
	user    string
	passwd  string
}

func runCurl(c *command, args []string) int {
	u := &curl{command: c, once: map[int]*body{}}
	u.curlOptions = curlOptions{
		MaxRedirs:     50,
		Data:          curlData{"data", &u.data},
		DataASCII:     curlData{"data", &u.data},
		DataBinary:    curlData{"binary", &u.data},
		DataRaw:       curlData{"raw", &u.data},
		DataURLEncode: curlData{"urlencode", &u.data},
		JSON:          curlData{"json", &u.data},
		Form:          curlData{"form", &u.form},
		FormString:    curlData{"string", &u.form},
		Output:        curlData{"file", &u.targets},
		RemoteName:    curlRemote{&u.targets},
		URL:           curlArg{&u.urls},
	}
	if !c.parseInto(&u.curlOptions, "url ...", args, &u.urls) {
		return curlUsage
	}
	if err := u.prepare(); err != nil {
		return u.failed(err)
	}
	defer u.trans.CloseIdleConnections()
	if u.DumpHeader != "" {
		u.dump = &output{c: c, name: u.DumpHeader, flags: os.O_TRUNC}
		defer u.dump.close(time.Time{})
	}
	status := 0
	for i, arg := range u.urls {
		status = u.one(i, arg)
		if c.ctx.Err() != nil {
			break
		}
	}
	if u.CookieJar != "" && c.ctx.Err() == nil {
		if err := c.saveCookies(u.jar, u.CookieJar, true); err != nil {
			if err := u.failed(curlErr(curlWrite, "%v", err)); status == 0 {
				status = err
			}
		}
	}
	return status
}

// failed reports err and returns its status.
func (u *curl) failed(err *curlError) int {
	if !u.Silent || u.ShowError {
		u.errorf("(%d) %s", err.status, err.text)
	}
	return err.status
}

// prepare checks the options and sets up what all transfers need.
func (u *curl) prepare() *curlError {
	sends := 0
	inURL := u.Get && len(u.data) > 0 // which goes with -I, but not with the others
	for _, given := range []bool{u.Head && !inURL, len(u.data) > 0, len(u.form) > 0, u.Upload != ""} {
		if given {
			sends++
		}
	}
	switch {
	case len(u.urls) == 0:
		return curlErr(curlUsage, "no URL given")
	case sends > 1:
		return curlErr(curlUsage, "only one of -I, -d, -F and -T can be used")
	case u.Continue != "" && (u.Range != "" || u.Upload != ""):
		return curlErr(curlUsage, "-C cannot be used with -r or -T")
	}
	if u.Continue != "" && u.Continue != "-" {
		if n, err := strconv.ParseInt(u.Continue, 10, 64); err != nil || n < 0 {
			return curlErr(curlUsage, "-C: %s is no offset", u.Continue)
		}
	}
	u.allowed = func(scheme string) bool { return true }
	if u.Proto != "" {
		names, ok := strings.CutPrefix(u.Proto, "=")
		if !ok {
			return curlErr(curlUsage, "--proto: write a list with = before it, such as =https")
		}
		only := strings.Split(strings.ToLower(names), ",")
		u.allowed = func(scheme string) bool { return slices.Contains(only, scheme) }
	}
	if u.User != "" {
		var ok bool
		if u.user, u.passwd, ok = strings.Cut(u.User, ":"); !ok {
			var err error
			if u.passwd, err = u.askPassword("Password for " + printable(u.user) + ": "); err != nil {
				return curlErr(curlLogin, "no password: %v", err)
			}
		}
	}
	if err := u.takeCookies(); err != nil {
		return err
	}
	if err := u.takeTexts(); err != nil {
		return err
	}
	u.network = &network{
		v4: u.IPv4, v6: u.IPv6, connect: seconds(u.ConnectTimeout), insecure: u.Insecure, cacert: u.CACert,
		gzip: u.Compressed, http1: u.HTTP1, proxy: u.Proxy, noProxy: u.NoProxy,
	}
	if u.network.connect == 0 {
		u.network.connect = 5 * time.Minute
	}
	var err error
	if u.trans, err = u.transport(u.network); err != nil {
		return curlErr(curlUsage, "%v", err)
	}
	return nil
}

// takeTexts reads the data of -d and the format of -w, which are the same for all
// transfers.
func (u *curl) takeTexts() (err *curlError) {
	if u.posted, err = u.postData(); err != nil {
		return err
	}
	u.format = u.WriteOut
	if name, ok := strings.CutPrefix(u.format, "@"); ok {
		var err error
		if u.format, err = u.contents(name); err != nil {
			return curlErr(curlRead, "-w: %v", err)
		}
	}
	return nil
}

// takeCookies reads what -b names: cookies themselves, files of them, or with an
// empty name nothing, to keep those that the servers set.
func (u *curl) takeCookies() *curlError {
	if u.CookieJar != "" {
		u.jar = &cookieJar{}
	}
	var given []string
	for _, arg := range u.Cookie {
		if strings.Contains(arg, "=") {
			given = append(given, arg)
			continue
		}
		if u.jar == nil {
			u.jar = &cookieJar{}
		}
		if arg == "" {
			continue
		}
		err := u.loadCookies(u.jar, arg, !u.JunkSession)
		switch {
		case err == nil, missing(err) && (u.Silent || arg == u.CookieJar): // which will be there later
		case missing(err):
			u.errorf("%v; there are no cookies to send", err)
		default:
			// Going on could write over the file without what is in it.
			return curlErr(curlRead, "%v", err)
		}
	}
	u.cookies = strings.Join(given, "; ")
	return nil
}

// A curlResult is what -w can print.
type curlResult struct {
	arg    string // the URL as typed
	url    *url.URL
	method string
	out    *output
	err    *curlError
	last   bool // there is no further try after this one
	*curlTry
}

// A curlTry is what there is to know of one try. The next one gets its own.
type curlTry struct {
	resp     *http.Response
	code     int // of HTTP or FTP
	hops     int
	headers  int64
	uploaded atomic.Int64
	modified time.Time // of the document

	start, end time.Time
	first      time.Duration // until the first byte came

	// The package http calls a trace from several goroutines, which can go on
	// after an error.
	mu                          sync.Mutex
	remoteIP, remotePort        string
	resolved, connected, secure time.Duration
}

// one transfers the i-th URL.
func (u *curl) one(i int, arg string) int {
	res := &curlResult{arg: arg, out: &output{c: u.command, name: "-"}, curlTry: &curlTry{}}
	res.err = u.fetch(i, arg, res)
	var modified time.Time
	if u.RemoteTime && res.err == nil {
		modified = res.modified
	}
	if err := res.out.close(modified); err != nil && res.err == nil {
		res.err = u.writeError(res.out, err)
	}
	status := 0
	if res.err != nil {
		status = res.err.status
		if res.err.text != "" {
			u.failed(res.err)
		}
	}
	if u.format != "" {
		u.writeOut(res)
	}
	return status
}

func (u *curl) writeError(o *output, err error) *curlError {
	if errors.Is(err, io.ErrClosedPipe) {
		return curlErr(curlWrite, "") // as with "curl url | head"
	}
	name := o.name
	if o.stdout() {
		name = "standard output"
	}
	return curlErr(curlWrite, "%s: %s", name, reason(err))
}

// fetch transfers one URL, again if it fails and --retry says so.
func (u *curl) fetch(i int, arg string, res *curlResult) *curlError {
	if strings.Contains(arg, " ") {
		return curlErr(curlURL, "%s: there is a space in the URL; write it as %%20", arg)
	}
	at, err := parseURL(arg)
	if err != nil {
		return curlErr(curlURL, "%s: %v", arg, err)
	}
	res.url = at
	if at.Scheme != "http" && at.Scheme != "https" && at.Scheme != "ftp" || !u.allowed(at.Scheme) {
		return curlErr(curlScheme, "Protocol %q not supported", at.Scheme)
	}
	offset, cerr := u.target(i, at, res.out)
	if cerr != nil {
		return cerr
	}
	wait := time.Second
	for try := 0; ; try++ {
		res.curlTry, res.last = &curlTry{start: time.Now()}, try >= u.Retry
		cerr = u.attempt(at, offset, res)
		res.end = time.Now()
		if cerr == nil || res.last || cerr.status == curlRewind || !(cerr.again || u.RetryAll) || u.ctx.Err() != nil || res.out.err != nil {
			return cerr
		}
		if res.out.size > 0 && (res.out.stdout() || offset > 0) {
			return cerr // what is printed cannot be taken back
		}
		for _, b := range u.once {
			if b.used.Load() {
				return curlErr(curlRewind, "%s; %v", cerr.text, errOnce)
			}
		}
		if res.out.size > 0 { // start the file again
			res.out.close(time.Time{})
			*res.out = output{c: u.command, name: res.out.name, flags: res.out.flags, dirs: res.out.dirs}
		}
		delay := wait
		if u.RetryDelay > 0 {
			delay = seconds(u.RetryDelay)
		} else if res.resp != nil {
			if n, err := strconv.Atoi(res.resp.Header.Get("Retry-After")); err == nil && n > 0 {
				delay = min(time.Duration(n)*time.Second, 10*time.Minute)
			}
		}
		if !u.Silent {
			fmt.Fprintf(u.err, "curl: %s; trying again in %v\n", printable(cerr.text), delay)
		}
		if !u.sleep(delay) {
			return cerr
		}
		wait = min(2*wait, 10*time.Minute)
	}
}

// target sets where the i-th URL goes, and returns the offset for -C.
func (u *curl) target(i int, at *url.URL, o *output) (int64, *curlError) {
	o.flags = os.O_TRUNC
	t := curlPart{"file", "-"}
	if i < len(u.targets) {
		t = u.targets[i]
	} else if u.RemoteNameAll {
		t.kind = "remote"
	}
	if t.kind == "remote" {
		t.value = path.Base(at.EscapedPath())
		if strings.HasSuffix(at.EscapedPath(), "/") || t.value == "." || t.value == ".." {
			return 0, curlErr(curlWrite, "The URL has no name of a file at its end, for -O")
		}
	}
	if o.name = t.value; !o.stdout() {
		if u.OutputDir != "" {
			o.name = filepath.Join(u.OutputDir, o.name)
		}
		o.dirs = u.CreateDirs
	}
	var offset int64
	switch u.Continue {
	case "":
		return 0, nil
	case "-":
		if o.stdout() {
			return 0, curlErr(curlUsage, "-C - needs a file, with -o or -O")
		}
		if fi, err := os.Stat(u.sh.Path(o.name)); err == nil {
			offset = fi.Size()
		}
	default:
		offset, _ = strconv.ParseInt(u.Continue, 10, 64)
	}
	if offset > 0 {
		o.flags = os.O_APPEND
	}
	return offset, nil
}

// attempt transfers a URL once.
func (u *curl) attempt(at *url.URL, offset int64, res *curlResult) *curlError {
	ctx := u.ctx
	if u.MaxTime > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, seconds(u.MaxTime))
		defer cancel()
	}
	if at.Scheme == "ftp" {
		return u.ftp(ctx, at, offset, res)
	}
	return u.http(ctx, at, offset, res)
}

// netErr makes a curlError of an error of the network.
func (u *curl) netErr(err error) *curlError {
	kind, text := explain(err)
	e := &curlError{status: curlReceive, text: text}
	switch kind {
	case failResolve:
		e.status = curlResolve
	case failConnect:
		e.status, e.again = curlConnect, u.RetryConn
	case failTimeout:
		e.status, e.again = curlTimeout, true
	case failTLS:
		e.status = curlTLS
	case failCertificate:
		e.status = curlCertificate
	case failPartial:
		e.status = curlPartial
	case failEmpty:
		e.status = curlEmpty
	case failRedirects:
		e.status = curlRedirects
		e.text = fmt.Sprintf("Maximum (%d) redirects followed", u.MaxRedirs)
	case failScheme:
		e.status = curlScheme
	case failOnce:
		e.status = curlRewind
	}
	return e
}

// request makes the HTTP request for a URL.
func (u *curl) request(at *url.URL, offset int64) (*request, *curlError) {
	r := &request{
		method: "GET", url: at, header: http.Header{}, trusted: u.LocationTrusted, allowed: u.allowed,
		jar: u.jar,
	}
	if u.Location || u.LocationTrusted {
		r.follow, r.most = true, u.MaxRedirs
	}
	r.header.Set("Accept", "*/*")
	r.header.Set("User-Agent", "curl/8 (smsh)")
	if u.Agent.given {
		r.header.Set("User-Agent", u.Agent.value)
	}
	if u.Referer != "" {
		r.header.Set("Referer", u.Referer)
	}
	if u.cookies != "" {
		r.header.Set("Cookie", u.cookies)
	}
	switch {
	case u.Range != "":
		r.header.Set("Range", "bytes="+u.Range)
	case offset > 0:
		r.header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	var err *curlError
	switch {
	case len(u.data) > 0:
		data := u.posted
		kind := "application/x-www-form-urlencoded"
		if slices.ContainsFunc(u.data, func(p curlPart) bool { return p.kind == "json" }) {
			kind = "application/json"
			r.header.Set("Accept", kind)
		}
		if u.Get {
			to := *at
			if to.RawQuery != "" && data != "" {
				to.RawQuery += "&"
			}
			if strings.Contains(data, " ") {
				return nil, curlErr(curlURL, "-G: there is a space in the data; use --data-urlencode")
			}
			to.RawQuery += data
			r.url = &to
			break
		}
		r.method, r.body = "POST", textBody(data, kind)
	case len(u.form) > 0:
		r.method = "POST"
		if r.body, err = u.formBody(); err != nil {
			return nil, err
		}
	case u.Upload != "":
		r.method = "PUT"
		if r.body, err = u.upload(); err != nil {
			return nil, err
		}
		if strings.HasSuffix(at.EscapedPath(), "/") && u.Upload != "-" {
			r.url = at.JoinPath(url.PathEscape(path.Base(u.Upload)))
		}
	}
	if u.Head {
		r.method = "HEAD"
	}
	if u.Request != "" {
		r.method, r.keep = u.Request, true
	}

	seen := map[string]bool{}
	for _, line := range u.Header {
		name, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch {
		case ok && value == "":
			// Empty and not missing, for those that Go would add by itself.
			switch r.header.Del(name); http.CanonicalHeaderKey(name) {
			case "User-Agent":
				r.header.Set(name, "")
			case "Content-Type":
				if r.body != nil {
					r.body.kind = ""
				}
			}
			continue
		case !ok:
			if name, ok = strings.CutSuffix(strings.TrimSpace(line), ";"); !ok {
				return nil, curlErr(curlUsage, "-H: %q is not NAME: VALUE", line)
			}
		}
		if key := http.CanonicalHeaderKey(name); !seen[key] {
			seen[key] = true // the first takes the place of what is there
			r.header.Del(name)
		}
		r.header.Add(name, value)
	}

	r.login = func(at *url.URL, original bool) (user, password string, ok bool) {
		switch {
		case u.User != "" && original:
			return u.user, u.passwd, true
		case at.User != nil:
			password, _ = at.User.Password()
			return at.User.Username(), password, true
		case u.Netrc:
			return u.netrc(at.Hostname())
		}
		return "", "", false
	}
	return r, nil
}

// postData joins the data of -d and its relatives.
func (u *curl) postData() (string, *curlError) {
	var all strings.Builder
	for i, p := range u.data {
		value := p.value
		if i > 0 && p.kind != "json" {
			all.WriteByte('&')
		}
		if p.kind == "urlencode" {
			name, rest := "", value
			if at := strings.IndexAny(value, "=@"); at >= 0 {
				name, rest = value[:at], value[at+1:]
				if value[at] == '@' {
					var err error
					if rest, err = u.contents(rest); err != nil {
						return "", curlErr(curlRead, "%v", err)
					}
				}
			}
			if name != "" {
				all.WriteString(name + "=")
			}
			all.WriteString(url.QueryEscape(rest))
			continue
		}
		if name, ok := strings.CutPrefix(value, "@"); ok && p.kind != "raw" {
			var err error
			if value, err = u.contents(name); err != nil {
				return "", curlErr(curlRead, "%v", err)
			}
			if p.kind == "data" {
				value = strings.NewReplacer("\r", "", "\n", "", "\x00", "").Replace(value)
			}
		}
		all.WriteString(value)
	}
	return all.String(), nil
}

// contents reads a file, or for "-" standard input.
func (c *command) contents(name string) (string, error) {
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(c.in)
	} else {
		data, err = os.ReadFile(c.sh.Path(name))
	}
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(data), nil
}

// upload returns what -T sends.
func (u *curl) upload() (*body, *curlError) { return u.source(-1, u.Upload) }

// source is fileBody for -T, or for the i-th part of the form. What can be read
// only once is the same for all requests, so that no second one sends nothing.
func (u *curl) source(i int, name string) (*body, *curlError) {
	b := u.once[i]
	if b == nil {
		var err error
		if b, err = u.fileBody(name, ""); err != nil {
			return nil, curlErr(curlRead, "%v", err)
		}
		if b.once {
			u.once[i] = b
		}
	}
	if b.once && b.used.Load() {
		return nil, u.netErr(errOnce)
	}
	return b, nil
}

// formInput returns standard input for the i-th part of the form. Unlike that
// of -T it is read at once, and can be sent again.
func (u *curl) formInput(i int) (*body, *curlError) {
	if u.once[i] == nil {
		text, err := u.contents("-")
		if err != nil {
			return nil, curlErr(curlRead, "%v", err)
		}
		u.once[i] = textBody(text, "")
	}
	return u.once[i], nil
}

// formBody makes the body of a form. Files are not read before they are sent.
func (u *curl) formBody() (*body, *curlError) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	var parts []*body
	flush := func() {
		parts = append(parts, textBody(buf.String(), ""))
		buf.Reset()
	}
	for i, p := range u.form {
		name, value, ok := strings.Cut(p.value, "=")
		if !ok {
			return nil, curlErr(curlUsage, "-F: %q is not NAME=VALUE", p.value)
		}
		dispo := map[string]string{"name": name}
		head := textproto.MIMEHeader{}
		var file *body
		if p.kind == "form" {
			var kind, filename string
			var named bool
			value, kind, filename, named = formParameters(value)
			sign := ""
			if value != "" && (value[0] == '@' || value[0] == '<') {
				sign, value = value[:1], value[1:]
				var err *curlError
				if value == "-" {
					file, err = u.formInput(i)
				} else {
					file, err = u.source(i, value)
				}
				if err != nil {
					return nil, err
				}
			}
			if sign == "@" {
				if !named {
					filename = path.Base(value)
				}
				if kind == "" {
					kind = formKind(filename)
				}
			}
			if sign == "@" || named {
				dispo["filename"] = filename
			}
			if kind != "" {
				head.Set("Content-Type", kind)
			}
		}
		head.Set("Content-Disposition", formDisposition(dispo))
		part, err := w.CreatePart(head)
		if err != nil {
			return nil, curlErr(curlUsage, "%v", err)
		}
		if file == nil {
			io.WriteString(part, value)
			continue
		}
		flush()
		parts = append(parts, file)
	}
	w.Close()
	flush()

	all := &body{kind: w.FormDataContentType()}
	for _, p := range parts {
		if all.once = all.once || p.once; p.size < 0 || all.size < 0 {
			all.size = -1
		} else {
			all.size += p.size
		}
	}
	all.open = func() (io.ReadCloser, error) { return &chain{parts: parts}, nil }
	return all, nil
}

// formKinds are the types that curl gives files by their names. Those of the
// package mime depend on the system.
var formKinds = map[string]string{
	".gif": "image/gif", ".htm": "text/html", ".html": "text/html", ".jpeg": "image/jpeg", ".jpg": "image/jpeg",
	".pdf": "application/pdf", ".png": "image/png", ".svg": "image/svg+xml", ".txt": "text/plain",
	".xml": "application/xml",
}

func formKind(name string) string {
	if kind := formKinds[strings.ToLower(path.Ext(name))]; kind != "" {
		return kind
	}
	return "application/octet-stream"
}

// formDisposition writes the header by which the server knows a part. Names are
// written as browsers do, in UTF-8.
func formDisposition(p map[string]string) string {
	quote := strings.NewReplacer(`"`, "%22", "\r", "%0D", "\n", "%0A")
	line := `form-data; name="` + quote.Replace(p["name"]) + `"`
	if f, ok := p["filename"]; ok {
		line += `; filename="` + quote.Replace(f) + `"`
	}
	return line
}

// formParameter is the last ;type= or ;filename= of a value. What is between
// quotation marks can have a ; in it, and \" and \\.
var formParameter = regexp.MustCompile(`;\s*(type|filename)=(?:"((?:[^"\\]|\\.)*)"|([^;]*?))\s*$`)

// formParameters takes ;type= and ;filename= off the end of a value.
func formParameters(value string) (rest, kind, filename string, named bool) {
	for {
		m := formParameter.FindStringSubmatchIndex(value)
		if m == nil {
			return value, kind, filename, named
		}
		v := ""
		if m[4] >= 0 {
			v = strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(value[m[4]:m[5]])
		} else {
			v = value[m[6]:m[7]]
		}
		if value[m[2]:m[3]] == "type" {
			kind = v
		} else {
			filename, named = v, true
		}
		value = value[:m[0]]
	}
}

// A chain reads bodies one after another, and opens each when it is its turn.
type chain struct {
	parts []*body
	open  io.ReadCloser
}

func (c *chain) Read(p []byte) (int, error) {
	for {
		if c.open == nil {
			if len(c.parts) == 0 {
				return 0, io.EOF
			}
			r, err := c.parts[0].reader()
			if err != nil {
				return 0, err
			}
			c.open, c.parts = r, c.parts[1:]
		}
		n, err := c.open.Read(p)
		if err == io.EOF {
			c.open.Close()
			if c.open = nil; n == 0 {
				continue
			}
			err = nil
		}
		return n, err
	}
}

func (c *chain) Close() error {
	if c.open != nil {
		return c.open.Close()
	}
	return nil
}

// counted counts what is sent, which a goroutine of the package http does.
type counted struct {
	io.ReadCloser
	n *atomic.Int64
}

func (c counted) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// busy reports whether a server with this answer may have a better one later.
func busy(code int) bool {
	return slices.Contains([]int{408, 429, 500, 502, 503, 504}, code)
}

func (u *curl) http(ctx context.Context, at *url.URL, offset int64, res *curlResult) *curlError {
	r, cerr := u.request(at, offset)
	if cerr != nil {
		return cerr
	}
	r.sent = func(req *http.Request) {
		res.url, res.method = req.URL, req.Method
		res.uploaded.Store(0)
		if req.Body != nil && req.Body != http.NoBody {
			req.Body = counted{req.Body, &res.uploaded}
		}
		if u.Verbose {
			u.showRequest(req)
		}
	}
	// dropped reports whether an answer is not to be printed. With --retry, only
	// the last one is of interest.
	dropped := func(code int) bool { return u.Fail && code >= 400 || busy(code) && !res.last }
	var werr error
	r.got = func(resp *http.Response, last bool) {
		res.resp, res.code = resp, resp.StatusCode
		res.first = time.Since(res.start)
		if u.Verbose {
			for _, line := range headerLines(resp) {
				fmt.Fprintf(u.err, "< %s\n", printable(line))
			}
			io.WriteString(u.err, "<\n")
		}
		head := strings.Join(headerLines(resp), "\n") + "\n\n"
		res.headers += int64(len(head))
		if u.dump != nil && werr == nil {
			_, werr = io.WriteString(u.dump, head)
		}
		if (u.Include || u.Head) && !(last && dropped(resp.StatusCode)) && werr == nil {
			_, werr = io.WriteString(res.out, head)
		}
	}
	resp, hops, err := r.do(httptrace.WithClientTrace(ctx, u.clientTrace(res.curlTry)), u.trans)
	res.hops = hops
	if err != nil {
		return u.netErr(err)
	}
	defer resp.Body.Close()
	if werr != nil {
		if u.dump != nil && u.dump.err != nil {
			return u.writeError(u.dump, werr)
		}
		return u.writeError(res.out, werr)
	}

	if t, err := http.ParseTime(resp.Header.Get("Last-Modified")); err == nil {
		res.modified = t
	}
	code := resp.StatusCode
	var bad *curlError
	if code >= 400 {
		bad = curlErr(curlHTTP, "The requested URL returned error: %d", code)
		bad.again = busy(code)
		if dropped(code) {
			return bad
		}
	}
	if offset > 0 && !u.Head {
		start, total, ok := contentRange(resp.Header)
		switch {
		case code == 416 && ok && total == offset:
			return nil // there is no more
		case code == 206 && ok && start == offset:
		case code == 200 || code == 206:
			return curlErr(curlRange, "The server does not go on at byte %d. Cannot resume", offset)
		default:
			// This is no part of the file.
			return curlErr(curlHTTP, "The requested URL returned error: %d", code)
		}
	}
	if !u.Head {
		if cerr := u.receive(resp, offset, res.out); cerr != nil {
			return cerr
		}
	}
	if u.FailWithBody && bad != nil {
		return bad
	}
	return nil
}

// receive writes the document.
func (u *curl) receive(resp *http.Response, offset int64, o *output) *curlError {
	if err := o.open(); err != nil { // an empty document makes a file too
		return u.writeError(o, err)
	}
	total := resp.ContentLength
	if total >= 0 {
		total += offset
	}
	return u.copy(o, resp.Body, offset, total)
}

// copy writes r to o and shows the progress.
func (u *curl) copy(o *output, r io.Reader, offset, total int64) *curlError {
	var w io.Writer = o
	var m *meter
	if o.stdout() {
		if u.onTerminal(u.out) && !slices.Contains(u.targets, curlPart{"file", "-"}) {
			w = &textOnly{w: o}
		}
	} else if !u.Silent && !u.NoProgress {
		if m = u.newMeter(offset, total); m != nil {
			w = io.MultiWriter(o, m)
			defer m.finish()
		}
	}
	_, err := io.Copy(w, r)
	switch {
	case errors.Is(err, errBinary):
		return curlErr(curlWrite, "%v", err)
	case o.err != nil:
		return u.writeError(o, o.err)
	case err != nil:
		return u.netErr(err)
	}
	return nil
}

var errBinary = errors.New("This is no text, and could garble the terminal. Use -o FILE, or -o - to see it all the same")

// textOnly fails if what is written first has a NUL.
type textOnly struct {
	w      io.Writer
	passed bool
}

func (t *textOnly) Write(p []byte) (int, error) {
	if !t.passed && bytes.IndexByte(p, 0) >= 0 {
		return 0, errBinary
	}
	t.passed = true
	return t.w.Write(p)
}

// clientTrace notes the times and the address, and shows the connections for -v.
func (u *curl) clientTrace(res *curlTry) *httptrace.ClientTrace {
	note := func(at *time.Duration) {
		res.mu.Lock()
		defer res.mu.Unlock()
		*at = time.Since(res.start)
	}
	return &httptrace.ClientTrace{
		DNSDone: func(httptrace.DNSDoneInfo) { note(&res.resolved) },
		ConnectDone: func(_, _ string, err error) {
			if err == nil {
				note(&res.connected)
			}
		},
		TLSHandshakeDone: func(tls.ConnectionState, error) { note(&res.secure) },
		GotConn: func(info httptrace.GotConnInfo) {
			remote := info.Conn.RemoteAddr().String()
			res.mu.Lock()
			res.remoteIP, res.remotePort, _ = net.SplitHostPort(remote)
			res.mu.Unlock()
			if !u.Verbose {
				return
			}
			fmt.Fprintf(u.err, "* Connected to %s\n", remote)
			if conn, ok := info.Conn.(*tls.Conn); ok {
				state := conn.ConnectionState()
				fmt.Fprintf(u.err, "* %s\n", tls.VersionName(state.Version))
				if len(state.PeerCertificates) > 0 {
					cert := state.PeerCertificates[0]
					fmt.Fprintf(u.err, "* Certificate of %s from %s, valid until %s\n", printable(cert.Subject.String()),
						printable(cert.Issuer.String()), cert.NotAfter.Format(time.DateOnly))
				}
			}
		},
	}
}

// showRequest prints the headers that are sent, for -v.
func (u *curl) showRequest(req *http.Request) {
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	fmt.Fprintf(u.err, "> %s %s\n> Host: %s\n", req.Method, printable(req.URL.RequestURI()), host)
	for _, name := range slices.Sorted(maps.Keys(req.Header)) {
		for _, value := range req.Header[name] {
			if name != "User-Agent" || value != "" {
				fmt.Fprintf(u.err, "> %s: %s\n", name, printable(value))
			}
		}
	}
	if req.ContentLength > 0 {
		fmt.Fprintf(u.err, "> Content-Length: %d\n", req.ContentLength)
	}
	io.WriteString(u.err, ">\n")
}

// headerLines returns the status line and the headers of an answer, by name, as
// the package http does not keep their order.
func headerLines(resp *http.Response) []string {
	lines := []string{statusLine(resp)}
	for _, name := range slices.Sorted(maps.Keys(resp.Header)) {
		for _, value := range resp.Header[name] {
			lines = append(lines, name+": "+value)
		}
	}
	return lines
}

// writeOut prints the text of -w.
func (u *curl) writeOut(res *curlResult) {
	format := u.format
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		rest := format[i:]
		switch {
		case strings.HasPrefix(rest, "%%"):
			b.WriteByte('%')
			i++
		case strings.HasPrefix(rest, `\n`):
			b.WriteByte('\n')
			i++
		case strings.HasPrefix(rest, `\t`):
			b.WriteByte('\t')
			i++
		case strings.HasPrefix(rest, `\r`):
			b.WriteByte('\r')
			i++
		case strings.HasPrefix(rest, "%{"):
			name, _, ok := strings.Cut(rest[2:], "}")
			if !ok {
				b.WriteByte('%')
				continue
			}
			value, ok := u.outVariable(name, res)
			if !ok {
				u.errorf("-w: unknown variable %q", name)
			}
			b.WriteString(value)
			i += len(name) + 2
		default:
			b.WriteByte(format[i])
		}
	}
	io.WriteString(u.out, b.String())
}

// outVariable returns the value of a variable of -w.
func (u *curl) outVariable(name string, res *curlResult) (string, bool) {
	res.mu.Lock()
	defer res.mu.Unlock()
	secs := func(d time.Duration) string { return fmt.Sprintf("%.6f", d.Seconds()) }
	total := res.end.Sub(res.start)
	downloaded := res.out.size
	if u.Include || u.Head {
		downloaded = max(0, downloaded-res.headers)
	}
	header := func(name string) string {
		if res.resp == nil {
			return ""
		}
		return res.resp.Header.Get(name)
	}
	switch name {
	case "http_code", "response_code":
		return fmt.Sprintf("%03d", res.code), true
	case "content_type":
		return header("Content-Type"), true
	case "errormsg":
		if res.err != nil {
			return res.err.text, true
		}
		return "", true
	case "exitcode":
		if res.err != nil {
			return strconv.Itoa(res.err.status), true
		}
		return "0", true
	case "filename_effective":
		if res.out.stdout() {
			return "", true
		}
		return res.out.name, true
	case "http_version":
		if res.resp == nil {
			return "0", true
		}
		return strings.TrimPrefix(protocol(res.resp), "HTTP/"), true
	case "method":
		return res.method, true
	case "num_redirects":
		return strconv.Itoa(res.hops), true
	case "redirect_url":
		if res.resp != nil {
			if to, err := redirected(res.resp); err == nil && to != nil {
				return to.String(), true
			}
		}
		return "", true
	case "remote_ip":
		return res.remoteIP, true
	case "remote_port":
		return res.remotePort, true
	case "scheme":
		if res.url == nil {
			return "", true
		}
		return res.url.Scheme, true
	case "size_download":
		return strconv.FormatInt(downloaded, 10), true
	case "size_header":
		return strconv.FormatInt(res.headers, 10), true
	case "size_upload":
		return strconv.FormatInt(res.uploaded.Load(), 10), true
	case "speed_download":
		if total <= 0 {
			return "0", true
		}
		return fmt.Sprintf("%.0f", float64(downloaded)/total.Seconds()), true
	case "time_appconnect":
		return secs(res.secure), true
	case "time_connect":
		return secs(res.connected), true
	case "time_namelookup":
		return secs(res.resolved), true
	case "time_starttransfer":
		return secs(res.first), true
	case "time_total":
		return secs(total), true
	case "url":
		return res.arg, true
	case "url_effective":
		if res.url == nil {
			return res.arg, true
		}
		return res.url.String(), true
	}
	return "", false
}

// ftp transfers a file, or lists a directory.
func (u *curl) ftp(ctx context.Context, at *url.URL, offset int64, res *curlResult) *curlError {
	if len(u.data) > 0 || len(u.form) > 0 || u.Range != "" || u.Request != "" {
		return curlErr(curlUsage, "-d, -F, -r and -X are not for FTP")
	}
	where, err := ftpURLPath(at)
	if err != nil {
		return curlErr(curlURL, "%v", err)
	}
	user, password := u.user, u.passwd
	if u.User == "" {
		user, password = u.ftpLogin(at, u.Netrc)
	}
	var trace func(bool, string)
	if u.Verbose {
		trace = func(sent bool, line string) {
			sign := "<"
			if sent {
				sign = ">"
			}
			fmt.Fprintf(u.err, "%s %s\n", sign, line)
		}
	}
	f, err := openFTP(ctx, u.network, at, user, password, trace)
	if err != nil {
		return u.ftpErr(err, curlConnect)
	}
	defer func() {
		res.code = f.code
		f.quit()
	}()
	res.remoteIP, res.remotePort, _ = net.SplitHostPort(f.conn.RemoteAddr().String())
	res.connected = time.Since(res.start)
	if err := f.chdir(where); err != nil {
		return u.ftpErr(err, curlDenied)
	}
	kind := "I"
	list := u.Upload == "" && (where.name == "" || u.ListOnly)
	if list {
		kind = "A"
	}
	if err := f.setType(kind); err != nil {
		return u.ftpErr(err, curlDenied)
	}
	switch {
	case u.Upload != "":
		if where.name == "" {
			if u.Upload == "-" {
				return curlErr(curlURL, "The URL needs the name for the file at its end")
			}
			where.name = path.Base(u.Upload)
		}
		b, cerr := u.upload()
		if cerr != nil {
			return cerr
		}
		r, err := b.reader()
		if err != nil {
			return curlErr(curlRead, "%s", reason(err))
		}
		defer r.Close()
		cmd := "STOR"
		if u.Append {
			cmd = "APPE"
		}
		if err := f.store(counted{r, &res.uploaded}, cmd, where.name); err != nil {
			return u.ftpErr(err, curlUpload)
		}
		return nil
	case list:
		words := []string{"LIST"}
		if u.ListOnly {
			words[0] = "NLST"
		}
		if where.name != "" {
			words = append(words, where.name)
		}
		text := &fromCRLF{w: res.out}
		err := f.retrieve(text, 0, words...)
		if err == nil {
			err = text.flush()
		}
		if err != nil {
			if res.out.err != nil {
				return u.writeError(res.out, res.out.err)
			}
			return u.ftpErr(err, curlDenied)
		}
		return nil
	}

	size, err := f.size(where.name)
	if err == nil && (u.Head || u.RemoteTime) {
		res.modified, err = f.modified(where.name)
	}
	if err != nil {
		return u.ftpErr(err, curlReceive)
	}
	if u.Head {
		if size < 0 {
			return curlErr(curlNotFound, "The server tells nothing of the file")
		}
		head := ""
		if !res.modified.IsZero() {
			head = "Last-Modified: " + res.modified.Format(http.TimeFormat) + "\n"
		}
		if _, err := fmt.Fprintf(res.out, "%sContent-Length: %d\n", head, size); err != nil {
			return u.writeError(res.out, err)
		}
		return nil
	}
	if offset > 0 && size >= 0 && offset >= size {
		if offset == size {
			return nil
		}
		return curlErr(curlRange, "The file has only %d bytes. Cannot resume at %d", size, offset)
	}
	var cerr *curlError
	err = f.transfer(offset, func(conn net.Conn) error {
		if err := res.out.open(); err != nil {
			cerr = u.writeError(res.out, err)
		} else {
			res.first = time.Since(res.start)
			cerr = u.copy(res.out, conn, offset, size)
		}
		if cerr != nil {
			return cerr
		}
		return nil
	}, "RETR", where.name)
	if cerr != nil {
		return cerr
	}
	if err != nil {
		return u.ftpErr(err, curlNotFound)
	}
	if size >= 0 && offset+res.out.size < size {
		return curlErr(curlPartial, "Only %d of %d bytes have come", offset+res.out.size, size)
	}
	return nil
}

// ftpErr makes a curlError of an error, with this status if the server said no.
func (u *curl) ftpErr(err error, status int) *curlError {
	var le *loginError
	var fe *ftpError
	switch {
	case errors.As(err, &le) && errors.As(err, &fe):
		return &curlError{curlLogin, err.Error(), fe.code < 500}
	case errors.As(err, &fe):
		return &curlError{status, "The server says: " + fe.Error(), fe.code < 500}
	}
	return u.netErr(err)
}
