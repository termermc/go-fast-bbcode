package bbcode

import "strings"

// ParsedURL is an absolute URL that is safe to link to.
type ParsedURL struct {
	// Scheme is "http", "https" or "mailto".
	Scheme string

	// Host is the host without any port, with its ASCII letters in lowercase. It is empty for mailto.
	//
	// It is safe to compare with the hosts you allow. To block hosts, be aware that the same one can be written in other
	// ways: with a dot at the end, or with non-ASCII characters that browsers convert, such as "ｅxample.com" for
	// "example.com". Either turn down hosts with non-ASCII characters, or convert them first using ToASCII of the
	// Lookup profile in golang.org/x/net/idna.
	Host string

	raw string
}

// String returns the whole URL, without surrounding whitespace.
func (u ParsedURL) String() string {
	return u.raw
}

// ParseURL checks that s is an absolute http, https or mailto URL, and finds its host in the same way a browser would.
//
// It is deliberately strict. It rejects anything that browsers and servers might read differently, such as user names
// ("https://good.com@evil.com"), backslashes, control characters and escapes in the host, and IPv4 addresses that aren't
// written in the usual way ("127.1"). A mailto URL can only have a plain address, as it could otherwise set headers.
//
// It does not check where a host leads, so a server that fetches URLs must itself refuse to connect to private addresses.
func ParseURL(s string) (u ParsedURL, ok bool) {
	s = strings.TrimSpace(s)
	for i := range len(s) {
		if c := s[i]; c < ' ' || c == 0x7f || c == '\\' {
			return ParsedURL{}, false
		}
	}
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok {
		return ParsedURL{}, false
	}
	switch {
	case isScheme(scheme, "https"):
		u.Scheme = "https"
	case isScheme(scheme, "http"):
		u.Scheme = "http"
	case isScheme(scheme, "mailto"):
		if !isEmail(rest) {
			return ParsedURL{}, false
		}
		return ParsedURL{
			Scheme: "mailto",
			raw:    s,
		}, true
	default:
		return ParsedURL{}, false
	}
	rest, ok = strings.CutPrefix(rest, "//")
	if !ok {
		return ParsedURL{}, false
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	host, port, _ := strings.Cut(rest, ":")
	if host == "" {
		return ParsedURL{}, false
	}
	for i := range len(host) {
		c := host[i]
		// Non-ASCII bytes are allowed for internationalized names.
		if !isAlnum(c) && c != '.' && c != '-' && c != '_' && c < 0x80 {
			return ParsedURL{}, false
		}
	}
	for i := range len(port) {
		if port[i] < '0' || port[i] > '9' {
			return ParsedURL{}, false
		}
	}
	if isOddIPv4(host) {
		return ParsedURL{}, false
	}
	u.Host = lowerASCII(host)
	u.raw = s
	return u, true
}

// isScheme returns whether s is the given lowercase scheme, ignoring ASCII case. Unlike [strings.EqualFold], it doesn't
// take "httpſ" to be "https", which browsers would treat as a relative URL.
func isScheme(s, scheme string) bool {
	if len(s) != len(scheme) {
		return false
	}
	for i := range len(s) {
		// This only turns letters into lowercase letters, and schemes have nothing else.
		if s[i]|0x20 != scheme[i] {
			return false
		}
	}
	return true
}

// lowerASCII returns s with its ASCII letters in lowercase. Unlike [strings.ToLower], it leaves other letters alone, as
// some have an ASCII lowercase form but are different to browsers, such as "İ".
func lowerASCII(s string) string {
	for i := range len(s) {
		if 'A' <= s[i] && s[i] <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if 'A' <= b[i] && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// isOddIPv4 returns whether browsers would take host to be an IPv4 address, or an invalid one, although it isn't
// written in the usual way. They do so for any host whose last part is a number, such as "127.1" or "0x7f000001".
func isOddIPv4(host string) bool {
	last := strings.TrimSuffix(host, ".")
	last = last[strings.LastIndexByte(last, '.')+1:]
	if last == "" || last[0] < '0' || last[0] > '9' {
		return false
	}
	digits := "0123456789"
	if len(last) >= 2 && last[0] == '0' && last[1]|0x20 == 'x' {
		last = last[2:]
		digits = "0123456789abcdefABCDEF"
	}
	if strings.Trim(last, digits) != "" {
		return false
	}
	return !isIPv4(host)
}

// isIPv4 returns whether s is an IPv4 address in the usual form: four decimal numbers without leading zeros.
func isIPv4(s string) bool {
	parts := 0
	for more := true; more; parts++ {
		var part string
		part, s, more = strings.Cut(s, ".")
		if part == "" || len(part) > 3 || part[0] == '0' && len(part) > 1 {
			return false
		}
		n := 0
		for i := range len(part) {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
			n = n*10 + int(part[i]-'0')
		}
		if n > 255 {
			return false
		}
	}
	return parts == 4
}

// ParseLink is like [ParseURL], but if s has no scheme and starts with a domain name, such as "www.example.com/page",
// it is taken to be an https URL.
func ParseLink(s string) (u ParsedURL, ok bool) {
	s = strings.TrimSpace(s)
	if startsWithDomain(s) {
		// Whatever s is, with this in front it can only be an https URL.
		s = "https://" + s
	}
	return ParseURL(s)
}

// startsWithDomain returns whether s starts with a plausible domain name, followed by nothing, a port, a path, a query
// or a fragment. The name needs a dot and a top-level domain that isn't a number, to rule out words, schemes, and text
// like "1.5" or "wait...".
func startsWithDomain(s string) bool {
	host := s
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		host = s[:i]
	}
	host, port, hasPort := strings.Cut(host, ":")
	if hasPort && (port == "" || strings.Trim(port, "0123456789") != "") {
		return false
	}
	dot := strings.LastIndexByte(host, '.')
	if dot <= 0 || host[0] == '.' || strings.Contains(host, "..") {
		return false
	}
	tld := host[dot+1:]
	return len(tld) >= 2 && (tld[0] < '0' || tld[0] > '9')
}

func isAlnum(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
