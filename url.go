package bbcode

import "strings"

// ParsedURL is an absolute URL that is safe to link to.
type ParsedURL struct {
	// Scheme is "http", "https" or "mailto".
	Scheme string

	// Host is the lowercase host without any port. It is empty for mailto.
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
// ("https://good.com@evil.com"), backslashes, control characters and escapes in the host.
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
	case strings.EqualFold(scheme, "https"):
		u.Scheme = "https"
	case strings.EqualFold(scheme, "http"):
		u.Scheme = "http"
	case strings.EqualFold(scheme, "mailto"):
		return ParsedURL{Scheme: "mailto", raw: s}, rest != ""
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
	u.Host = strings.ToLower(host)
	u.raw = s
	return u, true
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

// startsWithDomain reports whether s starts with a plausible domain name, followed by nothing, a port, a path, a query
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
