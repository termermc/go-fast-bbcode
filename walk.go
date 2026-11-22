package bbcode

import "iter"

// NodeKind identifies the type of a Node.
type NodeKind uint8

const (
	// DocumentNode is the root of a Document.
	DocumentNode NodeKind = iota
	// TextNode is a run of text. Unrecognised or malformed tags that never
	// became elements are part of the surrounding text.
	TextNode
	// TagNode is a recognized tag. It may still render as text: see
	// Node.Renders.
	TagNode
)

// WalkAction tells Document.Walk how to continue after visiting a node.
type WalkAction uint8

const (
	WalkContinue     WalkAction = iota // visit the node's children, then the rest
	WalkSkipChildren                   // skip the node's children
	WalkStop                           // end the walk
)

// Node is a read-only view of an element in a Document. It is a small
// value; using it does not allocate. Byte slices it returns point into the
// source and must not be modified. A Node is valid as long as its Document.
//
// Content inside [CODE], [PLAIN], [ICODE] and similar verbatim tags is not
// parsed, so tags written there never appear as nodes.
type Node struct {
	d Document
	i int32
}

// Root returns the document's root node.
func (d Document) Root() Node { return Node{d, 0} }

// Walk visits every node below the root in document order (depth first,
// parents before children), calling fn for each.
func (d Document) Walk(fn func(n Node) WalkAction) {
	for i := d.first(); i > 0; {
		act := fn(Node{d, i})
		if act == WalkStop {
			return
		}
		i = d.next(i, act == WalkSkipChildren)
	}
}

func (d Document) first() int32 {
	if len(d.nodes) == 0 {
		return -1
	}
	return d.nodes[0].first
}

// next returns the node after i in document order, or a value <= 0 at the
// end. If skip is set, i's children are skipped.
func (d Document) next(i int32, skip bool) int32 {
	nodes := d.nodes
	if !skip && nodes[i].first >= 0 {
		return nodes[i].first
	}
	for i > 0 && nodes[i].next < 0 {
		i = nodes[i].parent
	}
	if i <= 0 {
		return -1
	}
	return nodes[i].next
}

// All returns an iterator over every node below the root in document
// order, as Walk.
func (d Document) All() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for i := d.first(); i > 0 && yield(Node{d, i}); i = d.next(i, false) {
		}
	}
}

// Tags returns an iterator over the tag nodes named name, in document
// order, that will render as tags (see Renders). Tags nested inside
// another occurrence are included.
func (d Document) Tags(name string) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for i := d.first(); i > 0; i = d.next(i, false) {
			if n := (Node{d, i}); n.IsTag(name) && n.Renders() && !yield(n) {
				return
			}
		}
	}
}

func (n Node) nd() *node { return &n.d.nodes[n.i] }

// Kind returns the node's kind.
func (n Node) Kind() NodeKind {
	switch n.nd().kind {
	case kindText:
		return TextNode
	case kindTag:
		return TagNode
	}
	return DocumentNode
}

// Text returns the raw source of a text node (not HTML-escaped), or nil
// for other nodes.
func (n Node) Text() []byte {
	nd := n.nd()
	if nd.kind != kindText {
		return nil
	}
	return n.d.src[nd.start:nd.end]
}

func (n Node) def() *tagDef { return &n.d.p.tags[n.nd().tag] }

// Name returns the canonical name of a tag node as given in its TagDef, or
// "" for other nodes.
func (n Node) Name() string {
	if n.nd().kind != kindTag {
		return ""
	}
	return n.def().Name
}

// IsTag reports whether n is a tag node named name (case-insensitively).
func (n Node) IsTag(name string) bool {
	if n.nd().kind != kindTag {
		return false
	}
	ln := n.def().lname
	if len(ln) != len(name) {
		return false
	}
	return equalFold([]byte(name), ln)
}

func (n Node) info() TagInfo { return TagInfo{src: n.d.src, n: n.nd(), def: &n.def().TagDef} }

// HasOption reports whether a tag node was written with an option.
func (n Node) HasOption() bool { return n.nd().kind == kindTag && n.nd().optStart >= 0 }

// Option returns a tag node's option (see TagInfo.Option), or nil.
func (n Node) Option() []byte {
	if n.nd().kind != kindTag {
		return nil
	}
	return n.info().Option()
}

// Attr returns a tag node's key=value attribute (see TagInfo.Attr).
func (n Node) Attr(key string) ([]byte, bool) {
	if n.nd().kind != kindTag {
		return nil, false
	}
	return n.info().Attr(key)
}

// Content returns the raw content of a verbatim or raw tag such as [CODE]
// or [IMG], or nil. Parsed tags have their content as child nodes instead.
func (n Node) Content() []byte {
	if n.nd().kind != kindTag {
		return nil
	}
	return n.info().Content()
}

// Source returns the opening tag as written, or nil for other nodes.
func (n Node) Source() []byte {
	nd := n.nd()
	if nd.kind != kindTag {
		return nil
	}
	return n.d.src[nd.start:nd.end]
}

// Closed reports whether a tag node has a matching closing tag (or was
// closed implicitly, as [*] is). Unclosed tags render as text.
func (n Node) Closed() bool { return n.nd().kind == kindTag && n.nd().flags&flagClosed != 0 }

// Renders reports whether a tag node will be rendered as a tag rather than
// as literal text, exactly as AppendHTML decides. It is false for tags
// that are unclosed, that are rejected by their OpenFunc (such as
// [USER=abc] or a [URL] with a disallowed scheme), or that require a parent
// that itself renders as text. It calls the OpenFunc of n (and of any
// required parents) on a scratch buffer, so OpenFuncs should not have side
// effects.
func (n Node) Renders() bool {
	nd := n.nd()
	if nd.kind != kindTag || nd.flags&flagClosed == 0 {
		return false
	}
	def := n.def()
	if len(def.parents) > 0 {
		if p, ok := n.Parent(); ok && p.Kind() == TagNode && !p.Renders() {
			return false
		}
	}
	if def.Open == nil {
		return true
	}
	a := n.d.a
	if a == nil {
		_, ok := def.Open(nil, n.info())
		return ok
	}
	var ok bool
	a.probe, ok = def.Open(a.probe[:0], n.info())
	return ok
}

// Within reports whether n is inside a tag named name that renders as a
// tag (so that, for example, mentions inside a [QUOTE] can be ignored).
func (n Node) Within(name string) bool {
	for p, ok := n.Parent(); ok; p, ok = p.Parent() {
		if p.IsTag(name) && p.Renders() {
			return true
		}
	}
	return false
}

// Parent returns the node's parent. It returns false for the root.
func (n Node) Parent() (Node, bool) {
	p := n.nd().parent
	if p < 0 {
		return Node{}, false
	}
	return Node{n.d, p}, true
}

// Children returns an iterator over the node's direct children.
func (n Node) Children() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for c := n.nd().first; c >= 0; c = n.d.nodes[c].next {
			if !yield(Node{n.d, c}) {
				return
			}
		}
	}
}

// TextContent appends the raw text below n to dst, including the content
// of verbatim tags. All tag markup is omitted, even for tags that would
// render as literal text. It is useful for a mention's display name or a
// plain-text excerpt; the result is not HTML-escaped.
func (n Node) TextContent(dst []byte) []byte {
	nd := n.nd()
	switch nd.kind {
	case kindText:
		return append(dst, n.d.src[nd.start:nd.end]...)
	case kindTag:
		if nd.flags&(flagVerbatim|flagRaw) != 0 {
			return append(dst, n.d.src[nd.contStart:nd.contEnd]...)
		}
	}
	for c := range n.Children() {
		dst = c.TextContent(dst)
	}
	return dst
}
