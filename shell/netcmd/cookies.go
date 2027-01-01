package netcmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// A cookie is what a site wants to get back with the next request. The package
// http has cookies too, but leaves out values that sites use all the same, and
// its jar does not tell when one expires, so that it cannot be written to a file.
type cookie struct {
	domain   string // in lower case
	sub      bool   // for the hosts in the domain too
	path     string
	secure   bool  // only for https
	httpOnly bool  // not for the scripts in a page, which are nothing to us
	expires  int64 // in seconds since 1970, or 0 for the end of the session
	name     string
	value    string
}

func (c *cookie) expired(now time.Time) bool { return c.expires != 0 && c.expires <= now.Unix() }

// site is the domain with a dot before it if it is for the hosts in it too.
func (c *cookie) site() string {
	if c.sub {
		return "." + c.domain
	}
	return c.domain
}

// A cookieJar has the cookies in the order in which they came.
type cookieJar struct{ all []*cookie }

// What a server can set with one answer and get with one request, as for curl.
const (
	cookiesSet    = 50
	cookiesSent   = 150
	cookieSize    = 4096
	cookiesLength = 8190
)

// cookieHost is the name of a host as cookies have it.
func cookieHost(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		return ascii
	}
	return host
}

// inDomain reports whether host is the domain or in it. An address is in none.
func inDomain(host, domain string) bool {
	if host == domain {
		return true
	}
	_, err := netip.ParseAddr(host)
	return err != nil && strings.HasSuffix(host, "."+domain)
}

// publicDomain reports whether anybody can have a name in the domain, as in com or
// co.uk. A cookie for all of it would go to strangers.
func publicDomain(domain string) bool {
	suffix, _ := publicsuffix.PublicSuffix(domain)
	return suffix == domain
}

// safe reports whether nobody can listen to what goes to a URL.
func safe(u *url.URL) bool {
	switch cookieHost(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return u.Scheme == "https"
}

// inPath reports whether path is under the one of a cookie.
func inPath(path, of string) bool {
	rest, ok := strings.CutPrefix(path, of)
	return ok && (rest == "" || strings.HasSuffix(of, "/") || rest[0] == '/')
}

// header returns the cookies for a URL, as the header Cookie has them.
func (j *cookieJar) header(u *url.URL) string {
	host, path, now := cookieHost(u.Hostname()), u.EscapedPath(), time.Now()
	if path == "" {
		path = "/"
	}
	var found []*cookie
	for _, c := range j.all {
		if (host == c.domain || c.sub && inDomain(host, c.domain)) && inPath(path, c.path) &&
			(!c.secure || safe(u)) && !c.expired(now) {
			found = append(found, c)
		}
	}
	// A server with two of the same name takes the first.
	slices.SortStableFunc(found, func(a, b *cookie) int { return len(b.path) - len(a.path) })
	var line strings.Builder
	for i, c := range found {
		if i == cookiesSent || line.Len()+len(c.name)+len(c.value)+3 > cookiesLength {
			break
		}
		if i > 0 {
			line.WriteString("; ")
		}
		line.WriteString(c.name + "=" + c.value)
	}
	return line.String()
}

// receive takes the cookies that came from a URL, in the headers Set-Cookie.
func (j *cookieJar) receive(u *url.URL, lines []string) {
	now := time.Now()
	for i, line := range lines {
		if i == cookiesSet {
			break
		}
		c := parseSetCookie(u, line, now)
		if c == nil {
			continue
		}
		// What came without encryption can be from anybody, and is not to take
		// the place of what did not.
		if !safe(u) && slices.ContainsFunc(j.all, func(old *cookie) bool {
			return old.secure && old.name == c.name && inPath(c.path, old.path) &&
				(inDomain(c.domain, old.domain) || inDomain(old.domain, c.domain))
		}) {
			continue
		}
		j.put(c, now)
	}
}

// put adds a cookie, or replaces the same one. An expired one is how a site
// deletes it.
func (j *cookieJar) put(c *cookie, now time.Time) {
	i := slices.IndexFunc(j.all, func(old *cookie) bool {
		return old.name == c.name && old.domain == c.domain && old.sub == c.sub && old.path == c.path
	})
	switch {
	case c.expired(now):
		if i >= 0 {
			j.all = slices.Delete(j.all, i, i+1)
		}
	case i >= 0:
		j.all[i] = c
	default:
		j.all = append(j.all, c)
	}
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

// parseSetCookie reads the header Set-Cookie of an answer from u. It returns nil
// for what is no cookie, or one that this site must not set.
func parseSetCookie(u *url.URL, line string, now time.Time) *cookie {
	first, rest, _ := strings.Cut(line, ";")
	name, value, ok := strings.Cut(first, "=")
	c := &cookie{name: strings.Trim(name, " \t"), value: strings.Trim(value, " \t")}
	if !ok || c.name == "" || len(c.name)+len(c.value) > cookieSize || hasControl(c.name+c.value) {
		return nil
	}
	domain, age := "", false
	for part := range strings.SplitSeq(rest, ";") {
		key, v, _ := strings.Cut(part, "=")
		v = strings.Trim(v, " \t")
		switch strings.ToLower(strings.Trim(key, " \t")) {
		case "domain":
			domain = cookieHost(strings.TrimPrefix(v, "."))
		case "path":
			c.path = v
		case "secure":
			c.secure = true
		case "httponly":
			c.httpOnly = true
		case "max-age":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil && !errors.Is(err, strconv.ErrRange) {
				break
			}
			// It counts before Expires. Nobody needs more than 100 years.
			age, c.expires = true, now.Unix()+min(n, 100*365*24*3600)
			if n <= 0 {
				c.expires = 1
			}
		case "expires":
			if t, ok := cookieTime(v); ok && !age {
				c.expires = max(t.Unix(), 1)
			}
		}
	}

	if !strings.HasPrefix(c.path, "/") || hasControl(c.path) {
		// The directory of the document.
		c.path = u.EscapedPath()
		if c.path = c.path[:max(strings.LastIndexByte(c.path, '/'), 0)]; c.path == "" {
			c.path = "/"
		}
	}
	host := cookieHost(u.Hostname())
	_, err := netip.ParseAddr(host)
	switch public := domain != "" && publicDomain(domain); {
	case domain == "" || domain == host && (public || err == nil):
		c.domain = host
	case public || !inDomain(host, domain):
		return nil
	default:
		c.domain, c.sub = domain, true
	}
	switch {
	case c.secure && !safe(u),
		strings.HasPrefix(c.name, "__Secure-") && !c.secure,
		strings.HasPrefix(c.name, "__Host-") && (!c.secure || c.sub || c.path != "/"):
		return nil
	}
	return c
}

var (
	cookieTimeParts = regexp.MustCompile("[^\t -/;-@\\[-`{-~]+")
	cookieClock     = regexp.MustCompile(`^(\d\d?):(\d\d?):(\d\d?)(\D|$)`)
	cookieDay       = regexp.MustCompile(`^(\d\d?)(\D|$)`)
	cookieYear      = regexp.MustCompile(`^(\d{2,4})(\D|$)`)
)

// cookieTime reads a time as RFC 6265 says, as sites write it in many ways.
func cookieTime(text string) (time.Time, bool) {
	var clock []int
	day, month, year := 0, 0, -1
	for _, part := range cookieTimeParts.FindAllString(text, -1) {
		if m := cookieClock.FindStringSubmatch(part); clock == nil && m != nil {
			for _, digits := range m[1:4] {
				n, _ := strconv.Atoi(digits)
				clock = append(clock, n)
			}
			continue
		}
		if m := cookieDay.FindStringSubmatch(part); day == 0 && m != nil {
			day, _ = strconv.Atoi(m[1])
			continue
		}
		if month == 0 && len(part) >= 3 {
			i := strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(part[:3]))
			if i >= 0 && i%3 == 0 {
				month = i/3 + 1
				continue
			}
		}
		if m := cookieYear.FindStringSubmatch(part); year < 0 && m != nil {
			year, _ = strconv.Atoi(m[1])
		}
	}
	switch {
	case year >= 70 && year <= 99:
		year += 1900
	case year >= 0 && year <= 69:
		year += 2000
	}
	if clock == nil || month == 0 || year < 1601 || clock[0] > 23 || clock[1] > 59 || clock[2] > 59 {
		return time.Time{}, false
	}
	t := time.Date(year, time.Month(month), day, clock[0], clock[1], clock[2], 0, time.UTC)
	return t, t.Day() == day // there is no February 30
}

// A file of cookies has the format cookies.txt, which began with Netscape and which
// curl, wget and the browsers' exporters have in common: a line for each cookie, of
// seven fields with tabs between them.

const cookieFileHead = "# Netscape HTTP Cookie File\n# Cookies can be logins: show this file to nobody.\n\n"

const cookieHTTPOnly = "#HttpOnly_" // before the line of such a cookie

// parseCookieLine returns nil for a comment and for what is no cookie.
func parseCookieLine(line string) *cookie {
	line, httpOnly := strings.CutPrefix(strings.TrimRight(line, "\r\n"), cookieHTTPOnly)
	f := strings.Split(line, "\t")
	if len(f) == 6 {
		f = append(f, "") // an editor has taken the tab before an empty value away
	}
	if len(f) != 7 || !httpOnly && strings.HasPrefix(line, "#") || hasControl(strings.Join(f, "")) {
		return nil
	}
	seconds, _, _ := strings.Cut(f[4], ".") // some write fractions
	expires, err := strconv.ParseInt(seconds, 10, 64)
	domain := cookieHost(strings.TrimPrefix(f[0], "."))
	if err != nil || domain == "" || f[5] == "" {
		return nil
	}
	return &cookie{
		domain: domain, sub: strings.EqualFold(f[1], "TRUE"), path: f[2], secure: strings.EqualFold(f[3], "TRUE"),
		httpOnly: httpOnly, expires: max(expires, 0), name: f[5], value: f[6],
	}
}

// line is the cookie as a file has it.
func (c *cookie) line() string {
	flag := map[bool]string{false: "FALSE", true: "TRUE"}
	line := strings.Join([]string{
		c.site(), flag[c.sub], c.path, flag[c.secure], strconv.FormatInt(c.expires, 10), c.name, c.value,
	}, "\t")
	if c.httpOnly {
		line = cookieHTTPOnly + line
	}
	return line + "\n"
}

// A cookieLine is a line of a file, and the cookie in it or nil.
type cookieLine struct {
	text string
	*cookie
}

// readCookies reads a file of cookies, or for "-" standard input.
func (c *command) readCookies(name string) ([]cookieLine, error) {
	text, err := c.contents(name)
	if err != nil {
		return nil, err
	}
	var lines []cookieLine
	some, other := false, false
	for line := range strings.Lines(text) {
		found := parseCookieLine(line)
		lines = append(lines, cookieLine{line, found})
		some = some || found != nil
		other = other || found == nil && line[0] != '#' && strings.TrimSpace(line) != ""
	}
	if other && !some {
		return nil, fmt.Errorf("%s: is not a file of cookies, in the format cookies.txt", name)
	}
	return lines, nil
}

// loadCookies adds the cookies in a file to the jar, those of a session only if it
// goes on.
func (c *command) loadCookies(j *cookieJar, name string, session bool) error {
	lines, err := c.readCookies(name)
	now := time.Now()
	for _, l := range lines {
		if l.cookie != nil && (session || l.expires != 0) {
			j.put(l.cookie, now)
		}
	}
	return err
}

// saveCookies writes the jar to a file, or for "-" to standard output.
func (c *command) saveCookies(j *cookieJar, name string, session bool) error {
	var text strings.Builder
	text.WriteString(cookieFileHead)
	now := time.Now()
	for _, k := range j.all {
		if !k.expired(now) && (session || k.expires != 0) {
			text.WriteString(k.line())
		}
	}
	return c.writeCookies(name, text.String())
}

// writeCookies replaces a file in one step, so that there is never half of one, by
// one that only the user can read.
func (c *command) writeCookies(name, text string) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("%s: %s", name, reason(err))
		}
	}()
	if name == "-" {
		_, err = io.WriteString(c.out, text)
		return err
	}
	path := c.sh.Path(name)
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	if fi, err := os.Stat(path); err == nil && !fi.Mode().IsRegular() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0) // such as /dev/null
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, text)
		return errors.Join(err, f.Close())
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".cookies-*") // with mode 600
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, text)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

type cookiesOptions struct {
	Delete  bool   `getopt:"-d delete the cookies of the site, or the one with that name"`
	File    string `getopt:"-f=FILE the file with the cookies (~/.cookies)"`
	Values  bool   `getopt:"-v show the values too"`
	Expired bool   `getopt:"-x delete those that have expired"`
}

// runCookies is the command cookies, which shows and deletes what is in a file.
func runCookies(c *command, args []string) int {
	var o cookiesOptions
	args, ok := c.parse(&o, "[site [name]]", args)
	if !ok {
		return statusUsage
	}
	site, name := "", ""
	switch len(args) {
	case 2:
		name = args[1]
		fallthrough
	case 1:
		if site = cookieSite(args[0]); site == "" {
			c.errorf("%s: is not the name of a site", args[0])
			return statusUsage
		}
	case 0:
		if o.Delete {
			c.errorf("-d needs the site whose cookies to delete")
			return statusUsage
		}
	default:
		c.errorf("too many arguments")
		return statusUsage
	}
	if o.Delete && o.Expired {
		c.errorf("only one of -d and -x can be used")
		return statusUsage
	}
	if o.File == "" {
		home, _ := c.sh.Var("HOME")
		if home == "" {
			c.errorf("HOME is not set; name the file with -f")
			return 1
		}
		o.File = filepath.Join(home, ".cookies")
	}
	lines, err := c.readCookies(o.File)
	if err != nil {
		c.errorf("%v", err)
		return 1
	}

	var found []*cookie
	var left strings.Builder
	parent := "" // whose cookies the site gets too
	now := time.Now()
	for _, l := range lines {
		switch {
		case l.cookie == nil:
		case site != "" && !inDomain(l.domain, site):
			if l.sub && inDomain(site, l.domain) {
				parent = l.domain
			}
		case name != "" && l.name != name:
		case o.Expired && !l.expired(now):
		default:
			found = append(found, l.cookie)
			continue
		}
		left.WriteString(l.text)
	}
	if len(found) == 0 {
		if site == "" || o.Expired {
			return 0
		}
		what := "cookies"
		if name != "" {
			what = "cookie " + name
		}
		hint := ""
		if parent != "" {
			hint = fmt.Sprintf("; it also gets those of %s", parent)
		}
		c.errorf("no %s for %s%s", what, site, hint)
		return 1
	}
	if o.Delete || o.Expired {
		if o.File == "-" {
			c.errorf("cannot delete from standard input")
			return statusUsage
		}
		if err := c.writeCookies(o.File, left.String()); err != nil {
			c.errorf("%v", err)
			return 1
		}
	}
	slices.SortStableFunc(found, func(a, b *cookie) int { return strings.Compare(a.domain, b.domain) })
	if err := c.listCookies(found, o.Values, now); err != nil {
		if !errors.Is(err, io.ErrClosedPipe) {
			c.errorf("%v", err)
		}
		return 1
	}
	return 0
}

// cookieSite returns the host in what the user gives as the site, which can be a
// URL or begin with a dot, as in the list.
func cookieSite(arg string) string {
	if _, err := netip.ParseAddr(arg); err == nil {
		return arg
	}
	u, err := parseURL(strings.TrimPrefix(arg, "."))
	if err != nil {
		return ""
	}
	return cookieHost(u.Hostname())
}

// listCookies prints a line for each cookie: the site, the path, the name, when it
// expires, whether it is only for https, and the value, which can have blanks.
func (c *command) listCookies(all []*cookie, values bool, now time.Time) error {
	var rows [][]string
	var widths [5]int
	for _, k := range all {
		expires, secure := "session", "-"
		if k.expired(now) {
			expires = "expired"
		} else if k.expires != 0 {
			expires = time.Unix(k.expires, 0).Format("2006-01-02T15:04")
		}
		if k.secure {
			secure = "https"
		}
		row := []string{k.site(), k.path, k.name, expires, secure}
		if values {
			row = append(row, k.value)
		}
		for i := range row {
			if row[i] = printable(row[i]); i < len(widths) {
				widths[i] = max(widths[i], utf8.RuneCountInString(row[i]))
			}
		}
		rows = append(rows, row)
	}
	var text strings.Builder
	for _, row := range rows {
		for i, field := range row {
			if i < len(row)-1 {
				field = fmt.Sprintf("%-*s  ", widths[i], field)
			}
			text.WriteString(field)
		}
		text.WriteByte('\n')
	}
	_, err := io.WriteString(c.out, text.String())
	return err
}

// missing reports whether a file could not be read because there is none.
func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
