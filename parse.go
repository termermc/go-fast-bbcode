package bbcode

import (
	"bytes"
	"math"
	"slices"
)

type nodeKind uint8

const (
	kindRoot nodeKind = iota
	kindText
	kindTag
)

const (
	flagClosed   uint8 = 1 << iota // has a matching close (or was auto-closed)
	flagVerbatim                   // content is contStart:contEnd, ContentVerbatim
	flagRaw                        // content is contStart:contEnd, ContentRaw
)

// node is a parsed element. Nodes form a tree linked by indices into the
// Document's node slice. All positions are byte offsets into the source.
type node struct {
	// text: the text range; tag: the opening tag as written
	start, end int32
	// option value (-1 if none) and raw attribute list (-1 if none)
	optStart, optEnd   int32
	attrStart, attrEnd int32
	// verbatim/raw content
	contStart, contEnd int32
	// closing tag as written (empty for auto-closed tags)
	closeStart, closeEnd int32

	first, last, next int32
	parent            int32

	tag   uint16
	kind  nodeKind
	flags uint8
}

// Document is a parsed BB code document. It references the source and the
// arena it was parsed into; it is valid until that Arena is Reset.
type Document struct {
	p     *Processor
	src   []byte
	nodes []node
	a     *Arena // scratch space for Node.Renders
}

// Arena holds reusable memory for parsing and rendering. Parsing many
// documents into one Arena (and rendering them with Arena.Render) performs
// no heap allocations once the arena has grown to fit the workload. Call
// Reset to reuse the memory; all Documents and output returned since the
// previous Reset are invalidated by it.
//
// An Arena is not safe for concurrent use. The zero value is ready to use.
type Arena struct {
	slab  []node
	used  int
	stack []int32
	count []int32 // open tags per tag id
	noEnd []int32 // per tag id: verbatim close tag known absent at/after this offset
	out   []byte
	probe []byte // scratch output for Node.Renders
}

// Reset makes the arena's memory available for reuse.
func (a *Arena) Reset() {
	a.used = 0
	a.out = a.out[:0]
}

// alloc reserves room for up to n nodes, returned as an empty slice with
// capacity n. The reservation is finalized by commit.
func (a *Arena) alloc(n int) []node {
	if cap(a.slab)-a.used < n {
		size := max(n, 2*cap(a.slab), 256)
		a.slab = make([]node, size)
		a.used = 0
	}
	return a.slab[a.used : a.used : a.used+n]
}

func (a *Arena) commit(n int) { a.used += n }

type tagToken struct {
	end                int
	nameStart, nameEnd int
	optStart, optEnd   int
	attrStart, attrEnd int
	close              bool
}

// maxTagLen bounds how far scanTag looks for the end of a tag.
const maxTagLen = 4096

// scanTag attempts to read a tag at src[i] == '['.
func scanTag(src []byte, i int) (t tagToken, ok bool) {
	n := len(src)
	j := i + 1
	if j < n && src[j] == '/' {
		t.close = true
		j++
	}
	t.nameStart = j
	for j < n && isNameChar(src[j]) {
		j++
	}
	t.nameEnd = j
	if j == t.nameStart || j-t.nameStart > MaxTagNameLen || j >= n {
		return t, false
	}
	t.optStart, t.optEnd, t.attrStart, t.attrEnd = -1, -1, -1, -1
	limit := min(n, i+maxTagLen)
	if t.close {
		if src[j] != ']' {
			return t, false
		}
		t.end = j + 1
		return t, true
	}
	switch src[j] {
	case ']':
		t.end = j + 1
		return t, true
	case '=':
		j++
		if j < limit && (src[j] == '"' || src[j] == '\'') {
			q := src[j]
			j++
			s := j
			for j < limit && src[j] != q && src[j] != '\n' {
				j++
			}
			if j >= limit || src[j] != q {
				return t, false
			}
			t.optStart, t.optEnd = s, j
			j++
			for j < limit && src[j] == ' ' {
				j++
			}
			if j < limit && src[j] == ']' {
				t.end = j + 1
				return t, true
			}
			// attributes may follow a quoted option
		} else {
			s := j
			for j < limit && src[j] != ']' && src[j] != '[' && src[j] != '\n' {
				j++
			}
			if j >= limit || src[j] != ']' {
				return t, false
			}
			v := trimSpace(src[s:j])
			off := s
			for off < j && isSpace(src[off]) {
				off++
			}
			t.optStart, t.optEnd = off, off+len(v)
			t.end = j + 1
			return t, true
		}
	case ' ':
	default:
		return t, false
	}
	// attribute list up to ']', honouring quotes
	s := j
	for j < limit {
		c := src[j]
		switch c {
		case ']':
			t.attrStart, t.attrEnd = s, j
			t.end = j + 1
			return t, true
		case '[', '\n':
			return t, false
		case '"', '\'':
			j++
			for j < limit && src[j] != c && src[j] != '\n' {
				j++
			}
			if j >= limit || src[j] != c {
				return t, false
			}
		}
		j++
	}
	return t, false
}

type parser struct {
	p     *Processor
	src   []byte
	nodes []node
	stack []int32
	count []int32
	noEnd []int32
}

func (ps *parser) add(parent int32, n node) int32 {
	idx := int32(len(ps.nodes))
	n.first, n.last, n.next = -1, -1, -1
	n.parent = parent
	ps.nodes = append(ps.nodes, n)
	par := &ps.nodes[parent]
	if par.last < 0 {
		par.first = idx
	} else {
		ps.nodes[par.last].next = idx
	}
	par.last = idx
	return idx
}

func (ps *parser) text(start, end int) {
	if end > start {
		ps.add(ps.stack[len(ps.stack)-1], node{kind: kindText, start: int32(start), end: int32(end)})
	}
}

func (ps *parser) pop(to int, at int32) {
	for j := len(ps.stack) - 1; j > to; j-- {
		nd := &ps.nodes[ps.stack[j]]
		if ps.p.tags[nd.tag].AutoClose {
			nd.flags |= flagClosed
			nd.closeStart, nd.closeEnd = at, at
		}
		ps.count[nd.tag]--
	}
	ps.stack = ps.stack[:to+1]
}

// findClose finds the first "[/name]" at or after from.
func (ps *parser) findClose(id uint16, from int) (start, end int, ok bool) {
	if from >= int(ps.noEnd[id]) {
		return 0, 0, false
	}
	name := ps.p.tags[id].lname
	src := ps.src
	for q := from; ; {
		k := bytes.Index(src[q:], []byte("[/"))
		if k < 0 {
			ps.noEnd[id] = int32(from)
			return 0, 0, false
		}
		s := q + k + 2
		e := s + len(name)
		if e < len(src) && src[e] == ']' && equalFold(src[s:e], name) {
			return q + k, e + 1, true
		}
		q = s
	}
}

// Parse parses src into a Document whose nodes live in arena a. If a is nil
// a temporary arena is allocated. src must not be modified while the
// Document is in use.
func (p *Processor) Parse(a *Arena, src []byte) Document {
	if a == nil {
		a = new(Arena)
	}
	if len(src) > math.MaxInt32-maxTagLen {
		src = src[:math.MaxInt32-maxTagLen]
	}
	if len(a.count) < len(p.tags) {
		a.count = make([]int32, len(p.tags))
		a.noEnd = make([]int32, len(p.tags))
	}
	for i := range a.noEnd[:len(p.tags)] {
		a.noEnd[i] = math.MaxInt32
	}
	// Each '[' yields at most one tag node plus one preceding text node.
	maxNodes := 2*bytes.Count(src, []byte{'['}) + 2
	ps := parser{
		p:     p,
		src:   src,
		nodes: a.alloc(maxNodes),
		stack: a.stack[:0],
		count: a.count[:len(p.tags)],
		noEnd: a.noEnd[:len(p.tags)],
	}
	ps.nodes = append(ps.nodes, node{kind: kindRoot, first: -1, last: -1, next: -1, parent: -1, optStart: -1, attrStart: -1})
	ps.stack = append(ps.stack, 0)

	n := len(src)
	textStart, pos := 0, 0
	for pos < n {
		k := bytes.IndexByte(src[pos:], '[')
		if k < 0 {
			break
		}
		i := pos + k
		t, ok := scanTag(src, i)
		if !ok {
			pos = i + 1
			continue
		}
		id := p.lookup(src[t.nameStart:t.nameEnd])
		if id == 0 {
			pos = i + 1
			continue
		}
		if t.close {
			k := len(ps.stack) - 1
			for k > 0 && ps.nodes[ps.stack[k]].tag != id {
				k--
			}
			if k == 0 {
				pos = t.end // stray closing tag: text
				continue
			}
			ps.text(textStart, i)
			ps.pop(k, int32(i))
			nd := &ps.nodes[ps.stack[k]]
			nd.flags |= flagClosed
			nd.closeStart, nd.closeEnd = int32(i), int32(t.end)
			ps.count[id]--
			ps.stack = ps.stack[:k]
			textStart, pos = t.end, t.end
			continue
		}

		def := &p.tags[id]
		if def.AutoClose && ps.nodes[ps.stack[len(ps.stack)-1]].tag == id {
			// [*] closes the previous [*]
			ps.text(textStart, i)
			textStart = i
			ps.pop(len(ps.stack)-2, int32(i))
		}
		if !ps.allowed(def) {
			pos = t.end
			continue
		}
		var opt []byte
		if t.optStart >= 0 {
			opt = src[t.optStart:t.optEnd]
		}
		nd := node{
			kind:      kindTag,
			tag:       id,
			start:     int32(i),
			end:       int32(t.end),
			optStart:  int32(t.optStart),
			optEnd:    int32(t.optEnd),
			attrStart: int32(t.attrStart),
			attrEnd:   int32(t.attrEnd),
		}
		if mode := p.contentMode(def, opt); mode != ContentParse {
			cs, ce, found := ps.findClose(id, t.end)
			if !found {
				pos = t.end // unterminated: the opening tag is text
				continue
			}
			ps.text(textStart, i)
			nd.contStart, nd.contEnd = int32(t.end), int32(cs)
			nd.closeStart, nd.closeEnd = int32(cs), int32(ce)
			nd.flags = flagClosed
			if mode == ContentVerbatim {
				nd.flags |= flagVerbatim
			} else {
				nd.flags |= flagRaw
			}
			ps.add(ps.stack[len(ps.stack)-1], nd)
			textStart, pos = ce, ce
			continue
		}
		ps.text(textStart, i)
		idx := ps.add(ps.stack[len(ps.stack)-1], nd)
		ps.stack = append(ps.stack, idx)
		ps.count[id]++
		textStart, pos = t.end, t.end
	}
	ps.text(textStart, n)
	ps.pop(0, int32(n)) // unclosed tags remain unclosed and render as text

	a.stack = ps.stack
	a.commit(len(ps.nodes))
	return Document{p: p, a: a, src: src, nodes: ps.nodes}
}

func (ps *parser) allowed(def *tagDef) bool {
	if len(ps.stack) > ps.p.maxDepth {
		return false
	}
	if len(def.parents) > 0 {
		top := ps.nodes[ps.stack[len(ps.stack)-1]].tag
		ok := slices.Contains(def.parents, top)
		if !ok {
			return false
		}
	}
	for _, id := range def.notInside {
		if ps.count[id] > 0 {
			return false
		}
	}
	return true
}
