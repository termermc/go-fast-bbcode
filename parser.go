package bbcode

import (
	"math"
	"sync/atomic"
	"unsafe"
)

const (
	// maxDepth limits how deeply tags nest.
	maxDepth = 128

	// maxAttrs limits the attributes on one tag.
	maxAttrs = 16

	// maxRetained is the size in bytes above which Reset frees a buffer rather than keeping it, so one huge document
	// can't pin memory.
	maxRetained = 1 << 20 // 1MiB
)

// Parser parses documents into memory that it owns and reuses. Every [Doc] it returns stays valid until [Parser.Reset],
// so many can be in use at once.
//
// A Parser must not be used by more than one goroutine at a time, but a [ParserPool] can lease one to each. The zero
// value is ready to use.
type Parser struct {
	_ cacheLinePad

	// Storage shared by all documents since the last Reset. If one of these grows, earlier documents simply keep using
	// the old backing array.

	nodes []node
	attrs []attr
	docs  []Doc

	// State of the document being built. Indexes stored in nodes are relative to nodeBase and attrBase, so that each
	// Doc is self-contained.

	src      string
	set      *TagSet
	nodeBase int
	attrBase int

	// Whether the last node is text that can still be extended.
	textOpen bool

	// Tags not yet closed, outermost first.
	stack []openTag
	slots []slotState

	// How many times a ParserLease has released this.
	releases atomic.Uint64

	_ cacheLinePad
}

// cacheLinePad goes before and after the fields of a Parser or Renderer, which change all the time. Without it, another
// object could share a cache line with them, and if a different CPU kept writing to that object, the two CPUs would
// keep taking the cache line from each other. This made parsing on many threads up to a third slower.
//
// It is two cache lines long, as some CPUs fetch cache lines in pairs.
type cacheLinePad [128]byte

// slotState is what the parser tracks about each tag in the set.
type slotState struct {
	// Where the last closing tag found by findClosing starts, or 0 if it hasn't found any.
	closing uint32

	// How many are on the stack, which is at most maxDepth.
	open uint16

	// Whether there are no more closing tags for this in the source.
	noClosing bool
}

type openTag struct {
	// Relative to nodeBase.
	node uint32

	slot uint16
}

// NewParser returns a new [Parser].
func NewParser() *Parser {
	return &Parser{}
}

// Reset invalidates every [Doc] from this parser and reclaims their memory.
func (p *Parser) Reset() {
	// Docs point at source strings and tag sets, so drop those references.
	clear(p.docs)
	p.src = ""
	p.set = nil
	p.nodes = recycle(p.nodes)
	p.attrs = recycle(p.attrs)
	p.docs = recycle(p.docs)
}

func recycle[T any](s []T) []T {
	var zero T
	if uintptr(cap(s))*unsafe.Sizeof(zero) > maxRetained {
		return nil
	}
	return s[:0]
}

// checkLen panics if src is too long for 32-bit offsets.
func checkLen(src string) {
	if uint64(len(src)) > math.MaxUint32 {
		panic("bbcode: source is larger than 4 GiB")
	}
}

// begin starts a new document. It panics if src is too long for 32-bit offsets.
func (p *Parser) begin(src string, set *TagSet) {
	checkLen(src)
	p.src = src
	p.set = set
	p.nodeBase = len(p.nodes)
	p.attrBase = len(p.attrs)
	p.textOpen = false
	p.stack = p.stack[:0]
	if n := len(set.tags); cap(p.slots) < n {
		p.slots = make([]slotState, n)
	} else {
		p.slots = p.slots[:n]
		clear(p.slots)
	}
}

// finish closes any remaining tags and returns the document.
func (p *Parser) finish() *Doc {
	end := uint32(len(p.src))
	for len(p.stack) > 0 {
		p.closeTop(end, end)
	}
	return p.addDoc(p.src, p.set, p.nodeBase, p.attrBase)
}

// addDoc adds a document with the nodes and attributes from the given indexes on.
func (p *Parser) addDoc(src string, set *TagSet, nodeBase, attrBase int) *Doc {
	// Cap the slices so they can't reach into later documents.
	p.docs = append(p.docs, Doc{
		src:   src,
		set:   set,
		nodes: p.nodes[nodeBase:len(p.nodes):len(p.nodes)],
		attrs: p.attrs[attrBase:len(p.attrs):len(p.attrs)],
	})
	return &p.docs[len(p.docs)-1]
}

// nextNode returns the index the next node will have.
func (p *Parser) nextNode() uint32 {
	return uint32(len(p.nodes) - p.nodeBase)
}

// nextAttr returns the index the next attribute will have.
func (p *Parser) nextAttr() uint32 {
	return uint32(len(p.attrs) - p.attrBase)
}

// parent returns the index of the innermost open tag, or noParent.
func (p *Parser) parent() uint32 {
	if len(p.stack) == 0 {
		return noParent
	}
	return p.stack[len(p.stack)-1].node
}

// addText adds text to the innermost open tag, joining it to the preceding text if they are adjacent.
func (p *Parser) addText(s span) {
	if s.start == s.end {
		return
	}
	if p.textOpen {
		if last := &p.nodes[len(p.nodes)-1]; last.outer.end == s.start {
			last.outer.end = s.end
			last.inner.end = s.end
			return
		}
	}
	p.nodes = append(p.nodes, node{
		outer:  s,
		inner:  s,
		parent: p.parent(),
		next:   p.nextNode() + 1,
	})
	p.textOpen = true
}

// addAttr adds an attribute for the tag about to be opened, whose attributes began at index first. It returns false if
// the tag already has too many.
func (p *Parser) addAttr(first uint32, a attr) bool {
	if p.nextAttr()-first >= maxAttrs {
		return false
	}
	p.attrs = append(p.attrs, a)
	return true
}

// dropAttrs discards attributes from index first on, for when what looked like a tag turns out to be text.
func (p *Parser) dropAttrs(first uint32) {
	p.attrs = p.attrs[:p.attrBase+int(first)]
}

// openTag opens a tag whose opening tag spans tag in the source and whose attributes began at index firstAttr. It
// returns false, changing nothing, if tags are nested too deeply.
func (p *Parser) openTag(slot uint16, tag span, firstAttr uint32) bool {
	if len(p.stack) >= maxDepth {
		return false
	}
	parent := p.parent()
	p.stack = append(p.stack, openTag{
		node: p.nextNode(),
		slot: slot,
	})
	p.slots[slot].open++
	p.nodes = append(p.nodes, node{
		outer:     tag,
		inner:     span{tag.end, tag.end},
		parent:    parent,
		attrStart: firstAttr,
		attrCount: uint16(p.nextAttr() - firstAttr),
		slot:      slot,
	})
	p.textOpen = false
	return true
}

// closeTop closes the innermost open tag. Its content ends at innerEnd and its closing tag, if it has one, at outerEnd.
func (p *Parser) closeTop(innerEnd, outerEnd uint32) {
	top := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	p.slots[top.slot].open--
	n := &p.nodes[p.nodeBase+int(top.node)]
	n.inner.end = innerEnd
	n.outer.end = outerEnd
	n.next = p.nextNode()
	p.textOpen = false
}

// closeTag closes the innermost open tag with the given slot, and any unclosed tags inside it, for the closing tag
// spanning tag in the source. It returns false, changing nothing, if no such tag is open.
func (p *Parser) closeTag(slot uint16, tag span) bool {
	// The count makes stray closing tags cheap: no need to search the stack.
	if p.slots[slot].open == 0 {
		return false
	}
	for p.stack[len(p.stack)-1].slot != slot {
		p.closeTop(tag.start, tag.start)
	}
	p.closeTop(tag.start, tag.end)
	return true
}
