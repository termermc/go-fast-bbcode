package bbcode

// Character classes used by the escaping routines. A non-zero entry means the
// byte needs special handling.
const (
	escNone = iota
	escAmp
	escLt
	escGt
	escQuot
	escApos
	escLF
	escCR
)

var escTable = func() (t [256]uint8) {
	t['&'] = escAmp
	t['<'] = escLt
	t['>'] = escGt
	t['"'] = escQuot
	t['\''] = escApos
	t['\n'] = escLF
	t['\r'] = escCR
	return
}()

const brNL = "<br />\n"

// AppendEscaped appends s to dst with HTML special characters escaped. If
// br is true, each newline sequence (\n, \r\n or a lone \r) is written as
// "<br />\n"; otherwise it is normalized to a single "\n".
func AppendEscaped(dst, s []byte, br bool) []byte {
	last := 0
	for i := 0; i < len(s); i++ {
		c := escTable[s[i]]
		if c == escNone {
			continue
		}
		dst = append(dst, s[last:i]...)
		last = i + 1
		switch c {
		case escAmp:
			dst = append(dst, "&amp;"...)
		case escLt:
			dst = append(dst, "&lt;"...)
		case escGt:
			dst = append(dst, "&gt;"...)
		case escQuot:
			dst = append(dst, "&quot;"...)
		case escApos:
			dst = append(dst, "&#039;"...)
		case escCR:
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
				last = i + 1
			}
			fallthrough
		case escLF:
			if br {
				dst = append(dst, brNL...)
			} else {
				dst = append(dst, '\n')
			}
		}
	}
	return append(dst, s[last:]...)
}

// AppendAttr appends s to dst escaped for use inside a double-quoted HTML
// attribute value. Newlines are preserved as-is (they are harmless there).
func AppendAttr(dst, s []byte) []byte {
	last := 0
	for i := 0; i < len(s); i++ {
		c := escTable[s[i]]
		if c == escNone || c == escLF || c == escCR {
			continue
		}
		dst = append(dst, s[last:i]...)
		last = i + 1
		switch c {
		case escAmp:
			dst = append(dst, "&amp;"...)
		case escLt:
			dst = append(dst, "&lt;"...)
		case escGt:
			dst = append(dst, "&gt;"...)
		case escQuot:
			dst = append(dst, "&quot;"...)
		case escApos:
			dst = append(dst, "&#039;"...)
		}
	}
	return append(dst, s[last:]...)
}

func isNewline(c byte) bool { return c == '\n' || c == '\r' }

// trimLeadingNL removes a single leading newline sequence.
func trimLeadingNL(s []byte) []byte {
	if len(s) == 0 {
		return s
	}
	if s[0] == '\r' {
		if len(s) > 1 && s[1] == '\n' {
			return s[2:]
		}
		return s[1:]
	}
	if s[0] == '\n' {
		return s[1:]
	}
	return s
}

// trimTrailingNL removes a single trailing newline sequence.
func trimTrailingNL(s []byte) []byte {
	n := len(s)
	if n == 0 {
		return s
	}
	if s[n-1] == '\n' {
		if n > 1 && s[n-2] == '\r' {
			return s[:n-2]
		}
		return s[:n-1]
	}
	if s[n-1] == '\r' {
		return s[:n-1]
	}
	return s
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isBlank(s []byte) bool {
	for _, c := range s {
		if !isSpace(c) {
			return false
		}
	}
	return true
}

func trimSpace(s []byte) []byte {
	for len(s) > 0 && isSpace(s[0]) {
		s = s[1:]
	}
	for len(s) > 0 && isSpace(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	return s
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// equalFold reports whether a equals the lowercase ASCII string b, ignoring
// ASCII case in a.
func equalFold(a []byte, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if lower(a[i]) != b[i] {
			return false
		}
	}
	return true
}

func appendLower(dst, s []byte) []byte {
	for _, c := range s {
		dst = append(dst, lower(c))
	}
	return dst
}
