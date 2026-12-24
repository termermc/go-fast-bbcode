//go:build esgo

package bbcode

import (
	"strconv"
	"strings"
	"syscall/js"
)

// This file replaces platform.go when compiled to JavaScript with esgo. Offsets count UTF-16 units there, as strings do.

// buffer holds output. JavaScript engines make appending to a string fast, while bytes would have to be decoded.
type buffer = string

//js:inline
func appendText(b buffer, s string) buffer {
	return b + s
}

//js:inline
func appendByte(b buffer, c byte) buffer {
	return b + string(rune(c))
}

//js:inline
func appendInt(b buffer, n int) buffer {
	return b + strconv.Itoa(n)
}

//js:inline
func appendFloat(b buffer, f float64) buffer {
	return b + strconv.FormatFloat(f, 'f', -1, 64)
}

//js:inline
func recycleBuffer(b buffer) buffer {
	return ""
}

func recycle[T any](s []T) []T {
	return nil
}

func checkLen(src string) {}

type pool[T any] struct {
	free []*T
}

func (p *pool[T]) get() *T {
	n := len(p.free)
	if n == 0 {
		return nil
	}
	x := p.free[n-1]
	p.free = p.free[:n-1]
	return x
}

func (p *pool[T]) put(x *T) {
	p.free = append(p.free, x)
}

// packedTable is not needed, since looking up a string in a map is fast.
type packedTable struct{}

func (s *TagSet) buildTable() {}

// lookup finds a tag's slot by name, ignoring ASCII case.
func (s *TagSet) lookup(name string) (slot uint16, ok bool) {
	if slot, ok := s.slots[name]; ok {
		return slot, true
	}
	if len(name) > maxTagName {
		return 0, false
	}
	upper := false
	for i := range len(name) {
		c := name[i]
		if !isNameByte(c) {
			return 0, false
		}
		upper = upper || 'A' <= c && c <= 'Z'
	}
	if !upper {
		return 0, false
	}
	slot, ok = s.slots[strings.ToLower(name)]
	return slot, ok
}

// These find the characters in htmlSpecial and plainSpecial, which they must match. It is faster than looking up each
// character.
var (
	htmlSpecialRegExp  = js.Global().Get("RegExp").New(`[&<>"'\n\r]`, "g")
	plainSpecialRegExp = js.Global().Get("RegExp").New(`[\n\r]`, "g")
)

// textFrom is Text for when the first clean characters of s are known to have nothing to replace.
func (w *WriterData[T]) textFrom(s string, clean int) {
	if w.singleLine || w.maxLen > 0 {
		w.textSlow(s)
		return
	}
	special := htmlSpecialRegExp
	if w.plain {
		special = plainSpecialRegExp
	}
	start := 0
	special.Set("lastIndex", clean)
	for special.Call("test", s).Bool() {
		i := special.Get("lastIndex").Int() - 1
		c := s[i]
		if start < i {
			w.flushBreaks()
			w.buf = appendText(w.buf, s[start:i])
		}
		start = i + 1
		switch {
		case c == '\n':
			w.lineBreakSeen()
		case c == '\r' && start < len(s) && s[start] == '\n':
			// Part of the line break.
		default:
			w.flushBreaks()
			w.buf = appendEntity(w.buf, c)
		}
	}
	if start < len(s) {
		w.flushBreaks()
		w.buf = appendText(w.buf, s[start:])
	}
}
