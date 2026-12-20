// Package bbcode parses and renders BBCode, reusing memory between documents.
package bbcode

import (
	"iter"
	"math"
	"strconv"
	"strings"
)

// span is a half-open byte range in a document's source.
type span struct {
	start uint32
	end   uint32
}

func (s span) of(src string) string {
	return src[s.start:s.end]
}

// node is one element or run of text. Nodes are stored in document order, so a node's first child (if any) directly
// follows it. Nodes hold no pointers, so the garbage collector never scans them.
type node struct {
	// Everything, including the opening and closing tags.
	outer span

	// The content between the tags. For text, this is the same as outer.
	inner span

	// Index of the tag that this is directly inside, or noParent.
	parent uint32

	// Index just past this node's descendants.
	next uint32

	// Index of the first attribute.
	attrStart uint32

	attrCount uint16

	// The tag's slot in the TagSet, or textSlot.
	slot uint16
}

const noParent = math.MaxUint32

// attr is one attribute. An empty name marks the option in [tag=option].
type attr struct {
	name  span
	value span
}

// Doc is a parsed document. It belongs to the [Parser] that made it and must not be used, nor any [Node] from it, after
// that parser is reset. Strings obtained from it are substrings of the source and remain valid.
type Doc struct {
	src   string
	set   *TagSet
	nodes []node
	attrs []attr
}

// Source returns the text the document was parsed from.
func (d *Doc) Source() string {
	return d.src
}

// isText returns whether the document has no tags, only text.
func (d *Doc) isText() bool {
	return len(d.nodes) == 0 || (len(d.nodes) == 1 && d.nodes[0].slot == textSlot)
}

// Children iterates over the top-level nodes.
func (d *Doc) Children() iter.Seq[Node] {
	return d.siblings(0, uint32(len(d.nodes)))
}

// All iterates over every node with the specified tag name, at any depth, in document order.
// Case is ignored, and [Text] selects text nodes.
// There are no nodes for tags outside the [TagSet] the document was parsed with.
func (d *Doc) All(tag string) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		// Resolve the name once, so that the scan only compares integers.
		slot := uint16(textSlot)
		if tag != Text {
			var ok bool
			if slot, ok = d.set.lookup(tag); !ok {
				return
			}
		}

		for i := range d.nodes {
			if d.nodes[i].slot == slot && !yield(Node{d, uint32(i)}) {
				return
			}
		}
	}
}

func (d *Doc) siblings(first, end uint32) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for i := first; i < end; i = d.nodes[i].next {
			if !yield(Node{d, i}) {
				return
			}
		}
	}
}

// Node is a reference to a node in a [Doc]. The zero Node is not usable.
type Node struct {
	doc   *Doc
	index uint32
}

func (n Node) data() *node {
	return &n.doc.nodes[n.index]
}

// Tag returns the node's tag name in lowercase, or [Text].
func (n Node) Tag() string {
	return n.doc.set.tags[n.data().slot].Name
}

// Source returns the node's full source, including its tags.
func (n Node) Source() string {
	return n.data().outer.of(n.doc.src)
}

// Content returns the source between the node's tags, with any nested BBCode left as written. For text it is the text
// itself. It is not HTML-escaped.
func (n Node) Content() string {
	return n.data().inner.of(n.doc.src)
}

// Children iterates over the node's direct children.
func (n Node) Children() iter.Seq[Node] {
	return n.doc.siblings(n.index+1, n.data().next)
}

// Contains returns whether there is a tag with the given name inside n, at any depth.
func (n Node) Contains(tag string) bool {
	slot, ok := n.doc.set.lookup(tag)
	if !ok {
		return false
	}
	for _, d := range n.doc.nodes[n.index+1 : n.data().next] {
		if d.slot == slot {
			return true
		}
	}
	return false
}

// ContainsCategory returns whether there is a tag in any of the given categories inside n, at any depth.
func (n Node) ContainsCategory(category TagCategory) bool {
	tags := n.doc.set.tags
	for _, d := range n.doc.nodes[n.index+1 : n.data().next] {
		if tags[d.slot].Category&category != 0 {
			return true
		}
	}
	return false
}

// IsInside returns whether the node is inside a tag with the given name, at any depth. For example, it can tell whether
// a mention is part of a quote.
func (n Node) IsInside(tag string) bool {
	parent := n.data().parent
	if parent == noParent {
		return false
	}
	slot, ok := n.doc.set.lookup(tag)
	if !ok {
		return false
	}
	for parent != noParent {
		d := &n.doc.nodes[parent]
		if d.slot == slot {
			return true
		}
		parent = d.parent
	}
	return false
}

// IsInsideCategory returns whether the node is inside a tag in any of the given categories, at any depth.
func (n Node) IsInsideCategory(category TagCategory) bool {
	tags := n.doc.set.tags
	for parent := n.data().parent; parent != noParent; {
		d := &n.doc.nodes[parent]
		if tags[d.slot].Category&category != 0 {
			return true
		}
		parent = d.parent
	}
	return false
}

// IsDangling returns whether n is an unclosed tag with nothing in it, like the last tag in "hello [b]". These are shown
// as written, without calling their handler. A handler that only accepts certain children should leave them out, or
// they would add text where it doesn't belong. It is false for text, and for items, which need no closing tag.
func (n Node) IsDangling() bool {
	d := n.data()
	if d.inner.end != d.outer.end || d.slot == textSlot || n.doc.set.containers[d.slot] != textSlot {
		return false
	}
	switch d.next - n.index {
	case 1:
		return true
	case 2:
		return n.doc.nodes[n.index+1].slot == textSlot && strings.TrimSpace(n.Content()) == ""
	}
	return false
}

// Option returns the value in [tag=value], and whether there was one.
func (n Node) Option() (value string, ok bool) {
	return n.Attr("")
}

// Attr returns the value of the first attribute with the given name, ignoring case, and whether there was one.
func (n Node) Attr(name string) (value string, ok bool) {
	d := n.data()
	for _, a := range n.doc.attrs[d.attrStart:][:d.attrCount] {
		if strings.EqualFold(a.name.of(n.doc.src), name) {
			return a.value.of(n.doc.src), true
		}
	}
	return "", false
}

// IntAttr returns the value of the first attribute with the given name as a decimal integer, and whether there was one
// that is valid. As with [Node.Attr], an empty name gets the option. The value can be any int, so check its range.
func (n Node) IntAttr(name string) (value int, ok bool) {
	s, ok := n.Attr(name)
	if !ok {
		return 0, false
	}
	value, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return value, true
}

// FloatAttr returns the value of the first attribute with the given name as a decimal number, such as "1.5" or "2e3",
// and whether there was one that is valid. As with [Node.Attr], an empty name gets the option. The value is never
// infinite or NaN, but can otherwise be any float64, so check its range.
func (n Node) FloatAttr(name string) (value float64, ok bool) {
	s, ok := n.Attr(name)
	// ParseFloat also accepts hexadecimal, infinity and NaN, which all need other characters.
	if !ok || strings.Trim(s, "0123456789+-.eE") != "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}
