package netcmd

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The statuses of wget.
const (
	wgetOther   = 1
	wgetUsage   = 2
	wgetFile    = 3
	wgetNetwork = 4
	wgetTLS     = 5
	wgetLogin   = 6
	wgetRefused = 8 // the server answered with an error
)

// A wgetError is a failure with its status.
type wgetError struct {
	status int
	text   string
	again  bool // another try may go better
}

func (e *wgetError) Error() string { return e.text }

func wgetErr(status int, format string, args ...any) *wgetError {
	return &wgetError{status: status, text: fmt.Sprintf(format, args...)}
}

type wgetOptions struct {
	Agent       text    `getopt:"--user-agent=NAME -U the User-Agent to send"`
	BodyData    text    `getopt:"--body-data=DATA send DATA, with --method"`
	BodyFile    string  `getopt:"--body-file=FILE send FILE, with --method"`
	Continue    bool    `getopt:"--continue -c go on where the file ends"`
	Dir         string  `getopt:"--directory-prefix=DIR -P put the files into DIR"`
	Header      list    `getopt:"--header=LINE send this header too"`
	IPv4        bool    `getopt:"--inet4-only -4 use only IPv4"`
	IPv6        bool    `getopt:"--inet6-only -6 use only IPv6"`
	Input       string  `getopt:"--input-file=FILE -i take the URLs from FILE, one in a line"`
	KeepSession bool    `getopt:"--keep-session-cookies save also the cookies that are only for the session"`
	LoadCookies string  `getopt:"--load-cookies=FILE send the cookies in FILE"`
	MaxRedirect int     `getopt:"--max-redirect=NUM how many redirections to follow (20)"`
	Method      string  `getopt:"--method=METHOD the method, such as PUT"`
	NoCheck     bool    `getopt:"--no-check-certificate do not check the certificate of the server"`
	NoClobber   bool    `getopt:"--no-clobber -- -nc leave out what is there already"`
	NoProxy     bool    `getopt:"--no-proxy use no proxy"`
	NoVerbose   bool    `getopt:"--no-verbose -- -nv print only a line for each file"`
	Output      string  `getopt:"--output-document=FILE -O write everything to FILE, or with - to standard output"`
	Password    string  `getopt:"--password=PASSWORD the password"`
	PostData    text    `getopt:"--post-data=DATA send DATA by POST"`
	PostFile    string  `getopt:"--post-file=FILE send FILE by POST"`
	Quiet       bool    `getopt:"--quiet -q print nothing"`
	Referer     string  `getopt:"--referer=URL the Referer to send"`
	Response    bool    `getopt:"--server-response -S print the headers"`
	SaveCookies string  `getopt:"--save-cookies=FILE write all cookies to FILE at the end"`
	Spider      bool    `getopt:"--spider only look whether it is there"`
	Timeout     float64 `getopt:"--timeout=SECONDS -T give up when nothing comes for so long (900)"`
	Timestamps  bool    `getopt:"--timestamping -N get only what is newer than the file"`
	Tries       int     `getopt:"--tries=NUM -t how often to try (20); 0 is without end"`
	User        string  `getopt:"--user=USER the user"`
	Verbose     bool    `getopt:"--verbose -v print what happens (always so without -q and -nv)"`
	Wait        float64 `getopt:"--wait=SECONDS -w wait between the files"`
}

// A wget is one run of the command.
type wget struct {
	*command
	wgetOptions
	network *network
	trans   *http.Transport
	jar     *cookieJar
	pause   time.Duration // after the first failure; then it grows
	wrote   bool          // something has gone to the file of -O
}

// wgetPause is how long wget waits before the second try.
var wgetPause = time.Second

func runWget(c *command, args []string) int {
	w := &wget{command: c, pause: wgetPause}
	w.wgetOptions = wgetOptions{MaxRedirect: 20, Timeout: 900, Tries: 20}
	// The options of wget with two letters are not for getopt.
	args = append([]string(nil), args...)
	for i, arg := range args {
		switch arg {
		case "--":
		case "-nc":
			args[i] = "--no-clobber"
			continue
		case "-nv":
			args[i] = "--no-verbose"
			continue
		default:
			continue
		}
		break
	}
	urls, ok := c.parse(&w.wgetOptions, "url ...", args)
	if !ok {
		return wgetUsage
	}
	if w.Input != "" {
		text, err := c.contents(w.Input)
		if err != nil {
			c.errorf("%v", err)
			return wgetFile
		}
		for line := range strings.Lines(text) {
			if line = strings.TrimSpace(line); line != "" {
				urls = append(urls, line)
			}
		}
	}
	if err := w.prepare(urls); err != nil {
		c.errorf("%v", err)
		return wgetUsage
	}
	defer w.trans.CloseIdleConnections()
	w.jar = &cookieJar{} // also without a file, for the sites that set one and redirect
	if w.LoadCookies != "" {
		err := c.loadCookies(w.jar, w.LoadCookies, true)
		switch {
		case err == nil, missing(err) && (w.Quiet || w.LoadCookies == w.SaveCookies):
		case missing(err):
			c.errorf("%v; there are no cookies to send", err)
		default:
			c.errorf("%v", err)
			return wgetFile
		}
	}
	status := 0
	for i, arg := range urls {
		if i > 0 && w.Wait > 0 && !c.sleep(seconds(w.Wait)) {
			break
		}
		if err := w.get(arg); err != nil {
			if !w.Quiet && err.text != "" {
				c.errorf("%s: %s", arg, err.text)
			}
			// As for wget, the lowest status but 1 is the worst.
			if status <= 1 || err.status > 1 && err.status < status {
				status = err.status
			}
		}
		if c.ctx.Err() != nil {
			break
		}
	}
	if w.SaveCookies != "" && c.ctx.Err() == nil {
		if err := c.saveCookies(w.jar, w.SaveCookies, w.KeepSession); err != nil {
			c.errorf("%v", err)
			if status <= 1 || status > wgetFile {
				status = wgetFile
			}
		}
	}
	return status
}

func (w *wget) prepare(urls []string) error {
	bodies := 0
	for _, given := range []bool{w.PostData.given, w.PostFile != "", w.BodyData.given, w.BodyFile != ""} {
		if given {
			bodies++
		}
	}
	switch {
	case len(urls) == 0:
		return errors.New("no URL given")
	case bodies > 1:
		return errors.New("only one of --post-data, --post-file, --body-data and --body-file can be used")
	case (w.BodyData.given || w.BodyFile != "") && w.Method == "":
		return errors.New("--body-data and --body-file need --method")
	case w.NoClobber && (w.Timestamps || w.Continue):
		return errors.New("-nc cannot be used with -N or -c")
	case w.Output != "" && (w.Timestamps || w.NoClobber):
		return errors.New("-O cannot be used with -N or -nc")
	case w.Continue && (bodies > 0 || w.Output == "-" || w.Output != "" && len(urls) > 1):
		return errors.New("-c is for a file that is downloaded, and with -O for only one")
	}
	w.network = &network{
		v4: w.IPv4, v6: w.IPv6, connect: seconds(w.Timeout), idle: seconds(w.Timeout), insecure: w.NoCheck,
		noProxies: w.NoProxy,
	}
	var err error
	w.trans, err = w.transport(w.network)
	return err
}

// say prints what happens, if the user wants to know.
func (w *wget) say(format string, args ...any) {
	if !w.Quiet && !w.NoVerbose {
		fmt.Fprint(w.err, printable(fmt.Sprintf(format, args...)))
	}
}

// A download is one file on its way, which can take several tries.
type download struct {
	url      *url.URL
	out      *output
	fresh    bool // the file must be a new one
	had      int64
	old      os.FileInfo // the file that is there, for -N
	tag      string      // what says that the document is still the same
	modified time.Time
	done     bool // there is nothing to get
}

// newer reports whether the document, with this size or -1, is to take the place of
// the old file. That can be the first part of it, from a download that failed, and
// then has a later time.
func (d *download) newer(size int64) bool {
	return d.modified.IsZero() || d.modified.After(d.old.ModTime()) || size >= 0 && size != d.old.Size()
}

// get downloads a URL.
func (w *wget) get(arg string) *wgetError {
	at, err := parseURL(arg)
	if err != nil {
		return wgetErr(wgetOther, "%v", err)
	}
	if at.Scheme != "http" && at.Scheme != "https" && at.Scheme != "ftp" {
		return wgetErr(wgetOther, "unsupported protocol %q", at.Scheme)
	}
	d := &download{url: at}
	if werr := w.target(d); werr != nil || d.done {
		return werr
	}
	w.say("%s\n", at.Redacted())
	pause := w.pause
	var werr *wgetError
	for try := 1; ; try++ {
		if at.Scheme == "ftp" {
			werr = w.ftp(d)
		} else {
			werr = w.http(d)
		}
		if werr == nil || !werr.again || w.Tries > 0 && try >= w.Tries || w.ctx.Err() != nil {
			break
		}
		if !w.Quiet {
			w.errorf("%s; trying again", werr.text)
		}
		if !w.sleep(pause) {
			break
		}
		pause = min(pause+w.pause, 10*w.pause)
	}
	began := d.out.w != nil
	if werr != nil {
		d.modified = time.Time{} // or -N would take a part for the whole
	}
	if err := d.out.close(d.modified); err != nil && werr == nil {
		return w.fileError(d.out, err)
	}
	if w.Output != "" && began {
		w.wrote = true
	}
	if werr != nil || d.done || w.Spider {
		return werr
	}
	name := d.out.name
	if d.out.stdout() {
		name = "standard output"
	}
	if w.NoVerbose && !w.Quiet {
		fmt.Fprintf(w.err, "%s -> %s [%d]\n", printable(at.Redacted()), printable(name), d.had+d.out.size)
	}
	w.say("%s: saved %d bytes\n\n", name, d.had+d.out.size)
	return nil
}

func (w *wget) fileError(o *output, err error) *wgetError {
	if errors.Is(err, io.ErrClosedPipe) {
		return wgetErr(wgetFile, "")
	}
	name := o.name
	if o.stdout() {
		name = "standard output"
	}
	return wgetErr(wgetFile, "%s: %s", name, reason(err))
}

// target says where the document goes.
func (w *wget) target(d *download) *wgetError {
	d.out = &output{c: w.command, flags: os.O_TRUNC, dirs: w.Dir != "" && w.Output == ""}
	if w.Output != "" {
		if d.out.name = w.Output; w.wrote {
			d.out.flags = os.O_APPEND // all go to one file
		}
	} else {
		d.out.name = filepath.Join(w.Dir, wgetName(d.url))
		if d.out.name == "-" {
			d.out.name = "./-" // a file, and not standard output
		}
	}
	if d.out.stdout() || w.Spider {
		return nil
	}
	fi, err := os.Stat(w.sh.Path(d.out.name))
	if err != nil {
		d.fresh = w.Output == ""
		return nil
	}
	switch {
	case w.Continue:
		if fi.Mode().IsRegular() {
			d.had = fi.Size()
		}
	case w.Timestamps:
		d.old = fi
	case w.NoClobber:
		w.say("%s: is there already\n", d.out.name)
		d.done = true
	default:
		d.fresh = w.Output == ""
	}
	return nil
}

// wgetName is the name for the file of a URL: the end of its path, and the query,
// as that often says which document it is.
func wgetName(u *url.URL) string {
	name := u.EscapedPath()
	name = name[strings.LastIndexByte(name, '/')+1:]
	if u.Scheme == "ftp" {
		name, _, _ = strings.Cut(name, ";type=")
	}
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	if name == "" || name == "." || name == ".." {
		name = "index.html"
	}
	if u.RawQuery != "" {
		name += "?" + u.RawQuery
	}
	// A "/" can come out of a %2F.
	var b strings.Builder
	for _, c := range []byte(name) {
		if c == '/' || c < ' ' || c == 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// open creates the file. A name that is taken gets a number: file.1, file.2. The
// system says which are, so that two at once do not write to the same file.
func (w *wget) open(d *download) *wgetError {
	o := d.out
	if o.w != nil {
		return nil // by an earlier try
	}
	switch {
	case d.fresh:
		o.flags = os.O_EXCL
	case d.had > 0:
		o.flags = os.O_APPEND
	}
	base := o.name
	for i := 1; ; i++ {
		err := o.open()
		if err == nil {
			break
		}
		if !d.fresh || !errors.Is(err, os.ErrExist) {
			return w.fileError(o, err)
		}
		o.name, o.err = base+"."+strconv.Itoa(i), nil
	}
	if !o.stdout() {
		w.say("saving to %s\n", o.name)
	}
	return nil
}

// again empties the file, as the server begins with the start of the document.
func (w *wget) again(d *download) *wgetError {
	if d.had == 0 && d.out.size == 0 {
		return nil
	}
	if d.out.stdout() || w.wrote {
		return wgetErr(wgetNetwork, "the server cannot go on in the middle of the document")
	}
	if d.out.file != nil {
		if err := d.out.file.Truncate(0); err != nil {
			return w.fileError(d.out, err)
		}
		if _, err := d.out.file.Seek(0, io.SeekStart); err != nil {
			return w.fileError(d.out, err)
		}
	}
	d.had, d.out.size = 0, 0
	return nil
}

// netErr makes a wgetError of an error of the network.
func (w *wget) netErr(err error) *wgetError {
	kind, text := explain(err)
	e := &wgetError{status: wgetNetwork, text: text}
	switch kind {
	case failTLS, failCertificate:
		e.status = wgetTLS
	case failRedirects:
		e.status = wgetRefused
	case failScheme, failOnce:
		e.status = wgetOther
	case failTimeout, failPartial, failEmpty:
		e.again = true
	case failOther:
		e.again = !strings.HasPrefix(text, "net/http: invalid") // a bad header stays one
	}
	return e
}

// body returns what to send, and the method.
func (w *wget) body() (method string, b *body, err error) {
	const kind = "application/x-www-form-urlencoded"
	method = "GET"
	if w.Spider {
		method = "HEAD"
	}
	switch {
	case w.PostData.given:
		method, b = "POST", textBody(w.PostData.value, kind)
	case w.PostFile != "":
		method = "POST"
		b, err = w.fileBody(w.PostFile, kind)
	case w.BodyData.given:
		b = textBody(w.BodyData.value, kind)
	case w.BodyFile != "":
		b, err = w.fileBody(w.BodyFile, kind)
	}
	if w.Method != "" {
		method = strings.ToUpper(w.Method)
	}
	return method, b, err
}

// http carries out one try with HTTP.
func (w *wget) http(d *download) *wgetError {
	r := &request{url: d.url, header: http.Header{}, follow: true, most: w.MaxRedirect, jar: w.jar,
		allowed: func(string) bool { return true }}
	var err error
	if r.method, r.body, err = w.body(); err != nil {
		return wgetErr(wgetFile, "%v", err)
	}
	r.header.Set("Accept", "*/*")
	r.header.Set("User-Agent", "Wget/1 (smsh)")
	if w.Agent.given {
		r.header.Set("User-Agent", w.Agent.value)
	}
	if w.Referer != "" {
		r.header.Set("Referer", w.Referer)
	}
	for _, line := range w.Header {
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return wgetErr(wgetUsage, "--header: %q is not NAME: VALUE", line)
		}
		r.header.Set(name, strings.TrimSpace(value))
	}
	offset := d.had + d.out.size
	if offset > 0 {
		r.header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		if d.tag != "" {
			r.header.Set("If-Range", d.tag)
		}
	}
	r.login = func(at *url.URL, original bool) (user, password string, ok bool) {
		switch {
		case w.User != "" && original:
			return w.User, w.Password, true
		case at.User != nil:
			password, _ = at.User.Password()
			return at.User.Username(), password, true
		}
		return w.netrc(at.Hostname())
	}
	r.got = func(resp *http.Response, last bool) {
		if w.Response && !w.Quiet {
			for _, line := range headerLines(resp) {
				fmt.Fprintf(w.err, "  %s\n", printable(line))
			}
		}
		if !last {
			w.say("%s: to %s\n", resp.Status, resp.Header.Get("Location"))
		}
	}
	resp, _, err := r.do(w.ctx, w.trans)
	if err != nil {
		return w.netErr(err)
	}
	defer resp.Body.Close()

	code := resp.StatusCode
	start, total, ok := contentRange(resp.Header)
	switch {
	case offset > 0 && code == http.StatusRequestedRangeNotSatisfiable && (!ok || total < 0 || total == offset):
		w.say("%s: is complete\n", d.out.name)
		d.done = d.out.size == 0
		return nil
	case code == http.StatusUnauthorized, code == http.StatusProxyAuthRequired:
		return wgetErr(wgetLogin, "the server wants a user and a password (%d)", code)
	case code >= 300:
		return wgetErr(wgetRefused, "the server says %s", resp.Status)
	case w.Spider:
		size := "of unknown size"
		if resp.ContentLength >= 0 {
			size = sizeText(resp.ContentLength)
		}
		w.say("it is there: %s %s\n", size, resp.Header.Get("Content-Type"))
		return nil
	case offset > 0 && code == http.StatusPartialContent:
		if !ok || start != offset {
			return wgetErr(wgetNetwork, "the server sent another part than the one asked for")
		}
	case code == http.StatusPartialContent && r.header.Get("Range") == "":
		return wgetErr(wgetNetwork, "the server sent only a part of the document")
	case offset > 0:
		if werr := w.again(d); werr != nil {
			return werr
		}
		offset = 0
	}
	if t, err := http.ParseTime(resp.Header.Get("Last-Modified")); err == nil {
		d.modified = t
	}
	if d.old != nil && !d.newer(resp.ContentLength) {
		w.say("%s: is not older than on the server\n", d.out.name)
		d.done = true
		return nil // without reading the document
	}
	if d.tag = resp.Header.Get("ETag"); d.tag == "" || strings.HasPrefix(d.tag, "W/") {
		d.tag = resp.Header.Get("Last-Modified")
	}
	if total = resp.ContentLength; total >= 0 {
		total += offset
	}
	return w.receive(d, resp.Body, offset, total)
}

// receive writes the document to its file.
func (w *wget) receive(d *download, r io.Reader, offset, total int64) *wgetError {
	if werr := w.open(d); werr != nil {
		return werr
	}
	var to io.Writer = d.out
	if !w.Quiet && !w.NoVerbose && !d.out.stdout() {
		if m := w.newMeter(offset, total); m != nil {
			to = io.MultiWriter(d.out, m)
			defer m.finish()
		}
	}
	_, err := io.Copy(to, r)
	switch {
	case d.out.err != nil:
		return w.fileError(d.out, d.out.err)
	case err != nil:
		return w.netErr(err)
	}
	return nil
}

// ftp carries out one try with FTP.
func (w *wget) ftp(d *download) *wgetError {
	where, err := ftpURLPath(d.url)
	if err != nil {
		return wgetErr(wgetOther, "%v", err)
	}
	if where.name == "" {
		return wgetErr(wgetOther, "this is a directory; curl lists it")
	}
	if w.PostData.given || w.PostFile != "" || w.Method != "" {
		return wgetErr(wgetUsage, "data and methods are not for FTP")
	}
	user, password := w.User, w.Password
	if user == "" {
		user, password = w.ftpLogin(d.url, true)
	}
	var trace func(bool, string)
	if w.Response && !w.Quiet {
		trace = func(sent bool, line string) {
			if !sent {
				fmt.Fprintf(w.err, "  %s\n", line)
			}
		}
	}
	f, err := openFTP(w.ctx, w.network, d.url, user, password, trace)
	if err != nil {
		return w.ftpErr(err)
	}
	defer f.quit()
	if err := f.chdir(where); err != nil {
		return w.ftpErr(err)
	}
	if err := f.setType("I"); err != nil {
		return w.ftpErr(err)
	}
	size, err := f.size(where.name)
	if err == nil {
		d.modified, err = f.modified(where.name)
	}
	if err != nil {
		return w.ftpErr(err)
	}
	if w.Spider {
		if size < 0 {
			return wgetErr(wgetRefused, "the server knows no such file")
		}
		w.say("it is there: %s\n", sizeText(size))
		return nil
	}
	if d.old != nil && !d.newer(size) {
		w.say("%s: is not older than on the server\n", d.out.name)
		d.done = true
		return nil
	}
	offset := d.had + d.out.size
	if offset > 0 && offset == size {
		w.say("%s: is complete\n", d.out.name)
		d.done = d.out.size == 0
		return nil
	}
	if offset > size && size >= 0 {
		if werr := w.again(d); werr != nil {
			return werr
		}
		offset = 0
	}
	var werr *wgetError
	err = f.transfer(offset, func(conn net.Conn) error {
		if werr = w.receive(d, conn, offset, size); werr != nil {
			return werr
		}
		return nil
	}, "RETR", where.name)
	switch {
	case werr != nil:
		return werr
	case err != nil:
		return w.ftpErr(err)
	case size >= 0 && d.had+d.out.size < size:
		return w.netErr(io.ErrUnexpectedEOF)
	}
	return nil
}

func (w *wget) ftpErr(err error) *wgetError {
	var le *loginError
	var fe *ftpError
	switch {
	case errors.As(err, &le) && errors.As(err, &fe):
		return &wgetError{wgetLogin, err.Error(), fe.code < 500}
	case errors.As(err, &fe):
		return &wgetError{wgetRefused, "the server says " + fe.Error(), fe.code < 500}
	}
	return w.netErr(err)
}
