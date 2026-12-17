package bbcode

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Handler renders one node. It must call [Writer.Children] where the node's contents belong, or leave it out to omit
// them.
//
// T is the type of the caller's per-render data, available as [Writer.Data].
type Handler[T any] func(w *Writer[T], n Node)

// Handlers maps tag names to handlers. Tags without one just show their contents. Handlers never change once built, so
// they can be shared freely.
//
// The zero value has no handlers and escapes text as HTML.
type Handlers[T any] struct {
	byName map[string]Handler[T]

	// Whether the output is plain text, not HTML.
	plain bool
}

// With returns a copy of h using the given handler for a tag, replacing any existing one. A nil handler makes the tag
// just show its contents. With panics if tag isn't a valid tag name.
func (h Handlers[T]) With(tag string, handler Handler[T]) Handlers[T] {
	var buf [maxTagName]byte
	name, ok := foldName(&buf, tag)
	if !ok {
		panic("bbcode: invalid tag name " + tag)
	}
	byName := make(map[string]Handler[T], len(h.byName)+1)
	maps.Copy(byName, h.byName)
	byName[string(name)] = handler
	h.byName = byName
	return h
}

// Config configures a [Renderer].
type Config[T any] struct {
	Handlers Handlers[T]

	// LineBreak is written, unescaped, for each line break in the text. The default is "<br>" for HTML and "\n" for
	// plain text.
	//
	// If it is a single space, the output is a single line, in which each run of whitespace becomes one space.
	LineBreak string

	// MaxLen, if positive, is the most characters (code points) of text to output. Markup doesn't count, and HTML tags
	// are still closed properly.
	MaxLen int
}

// Renderer renders documents. It must not be used by more than one goroutine at a time, nor by a handler that it is
// running. A [RendererPool] can lease one to each goroutine.
type Renderer[T any] struct {
	config Config[T]
	w      Writer[T]

	// tables holds the handlers for each TagSet seen, indexed by slot.
	tables map[*TagSet][]Handler[T]

	// Where Release returns this to, or nil if it isn't on lease.
	pool *RendererPool[T]
}

// NewRenderer returns a [Renderer] with the given configuration.
func NewRenderer[T any](config Config[T]) *Renderer[T] {
	if config.LineBreak == "" {
		config.LineBreak = "<br>"
		if config.Handlers.plain {
			config.LineBreak = "\n"
		}
	}
	return &Renderer[T]{config: config, tables: make(map[*TagSet][]Handler[T])}
}

// Append renders doc and appends the result to dst, returning the extended slice. Line breaks at the very start and end
// are dropped.
func (r *Renderer[T]) Append(dst []byte, doc *Doc, data T) []byte {
	r.w = Writer[T]{
		Data:       data,
		buf:        dst,
		doc:        doc,
		handlers:   r.table(doc.set),
		stack:      r.w.stack[:0],
		lineBreak:  r.config.LineBreak,
		maxLen:     r.config.MaxLen,
		plain:      r.config.Handlers.plain,
		singleLine: r.config.LineBreak == " ",
	}
	r.w.nodes(0, uint32(len(doc.nodes)))
	dst = r.w.buf
	// Don't keep the caller's data alive.
	r.w = Writer[T]{stack: r.w.stack, truncated: r.w.truncated}
	return dst
}

// IsTruncated reports whether the last document was cut short by [Config.MaxLen].
func (r *Renderer[T]) IsTruncated() bool {
	return r.w.truncated
}

func (r *Renderer[T]) table(set *TagSet) []Handler[T] {
	if t, ok := r.tables[set]; ok {
		return t
	}
	if len(r.tables) >= 64 {
		// The caller must be creating sets on the fly.
		clear(r.tables)
	}
	t := make([]Handler[T], len(set.tags))
	for slot, tag := range set.tags {
		t[slot] = r.config.Handlers.byName[tag.Name]
	}
	r.tables[set] = t
	return t
}

// Writer is what a [Handler] writes its output to.
type Writer[T any] struct {
	// Data is the value passed to Renderer.Append.
	Data T

	buf      []byte
	doc      *Doc
	handlers []Handler[T]

	// Slots of the nodes being rendered, outermost first.
	stack []uint16

	lineBreak  string
	maxLen     int
	plain      bool
	singleLine bool

	// Line breaks (or if singleLine, blanks) held back. They are held back until there is something to put after them,
	// so that Edge can drop them.
	breaks int

	// Whether Edge was called since the last output.
	edge bool

	// Whether to drop the next line break.
	skipBreak bool

	// Whether something has been output.
	started bool

	// Characters output so far, if maxLen is set.
	length int

	// Whether maxLen was reached with text still to come.
	truncated bool
}

// Children renders the contents of n.
func (w *Writer[T]) Children(n Node) { w.nodes(n.index+1, n.data().next) }

func (w *Writer[T]) nodes(first, end uint32) {
	for i := first; i < end && !w.truncated; i = w.doc.nodes[i].next {
		w.Node(Node{w.doc, i})
	}
}

// Node renders n itself with its usual handler. It is for handlers that need to treat some children specially.
func (w *Writer[T]) Node(n Node) {
	d := n.data()
	if d.slot == textSlot {
		w.Text(n.Content())
		return
	}
	if n.isDangling() {
		w.Text(n.Source())
		return
	}
	w.stack = append(w.stack, d.slot)
	if h := w.handlers[d.slot]; h != nil {
		h(w, n)
	} else {
		w.Children(n)
	}
	w.stack = w.stack[:len(w.stack)-1]
}

// isDangling reports whether n is an unclosed tag with nothing in it, like the last tag in "hello [b]". These are shown
// as written.
func (n Node) isDangling() bool {
	d := n.data()
	if d.inner.end != d.outer.end || n.doc.set.containers[d.slot] != textSlot {
		// Closed, or an item, which needs no closing tag.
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

// Parent returns the name of the tag that contains the node being rendered, or with a higher level, of that tag's
// parent and so on. It returns [Text] if there is none. Parent(0) is the immediate parent.
func (w *Writer[T]) Parent(level int) string {
	if i := len(w.stack) - 2 - level; i >= 0 {
		return w.doc.set.tags[w.stack[i]].Name
	}
	return Text
}

// IsInside reports whether the node being rendered is inside a tag with the given name, at any depth.
func (w *Writer[T]) IsInside(tag string) bool {
	slot, ok := w.doc.set.lookup(tag)
	if !ok || len(w.stack) == 0 {
		return false
	}
	return slices.Contains(w.stack[:len(w.stack)-1], slot)
}

// Raw writes markup as it is. It must never be given untrusted text.
func (w *Writer[T]) Raw(markup string) {
	if !w.truncated {
		w.flushBreaks()
	}
	w.buf = append(w.buf, markup...)
}

// Attr writes the value of a quoted attribute, escaping it. Unlike with [Writer.Text], line breaks are unchanged and
// [Config.MaxLen] doesn't apply.
//
// Escaping does not make a URL safe to link to. Use [ParseUrl] for that.
func (w *Writer[T]) Attr(value string) { w.escape(value) }

// Text writes text, escaping it if the output is HTML, and replacing line breaks as configured.
func (w *Writer[T]) Text(s string) {
	if w.singleLine || w.maxLen > 0 {
		w.textSlow(s)
		return
	}
	for len(s) > 0 {
		if s[0] == '\n' {
			w.lineBreakSeen()
			s = s[1:]
			continue
		}
		if strings.HasPrefix(s, "\r\n") {
			s = s[1:]
			continue
		}
		line := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line = s[:i]
		}
		s = s[len(line):]
		if s != "" {
			line = strings.TrimSuffix(line, "\r")
		}
		w.flushBreaks()
		w.escape(line)
	}
}

// textSlow is Text for when characters must be handled individually.
func (w *Writer[T]) textSlow(s string) {
	for i := 0; i < len(s) && !w.truncated; {
		c := s[i]
		switch {
		case c == '\n':
			w.lineBreakSeen()
			i++
			continue
		case c == '\r' && i+1 < len(s) && s[i+1] == '\n':
			i++
			continue
		case w.singleLine && (c == ' ' || c == '\t' || c == '\r'):
			w.breaks = 1
			i++
			continue
		}
		if w.maxLen > 0 && w.length+w.pendingBreaks() >= w.maxLen {
			w.truncated = true
			return
		}
		w.flushBreaks()
		if c >= utf8.RuneSelf {
			_, size := utf8.DecodeRuneInString(s[i:])
			w.escape(s[i : i+size])
			w.length++
			i += size
			continue
		}
		// Take as many ordinary characters as possible at once. The first is known to be one, or a '\r' that isn't part
		// of a line break.
		limit := len(s)
		if w.maxLen > 0 {
			limit = min(limit, i+w.maxLen-w.length)
		}
		end := i + 1
		for end < limit && s[end] < utf8.RuneSelf && (s[end] > ' ' || s[end] == ' ' && !w.singleLine) {
			end++
		}
		w.escape(s[i:end])
		w.length += end - i
		i = end
	}
}

// Verbatim writes text for use inside <pre>, where line breaks and spaces are significant. When the output is plain
// text, one line, or limited in length, it is the same as [Writer.Text].
func (w *Writer[T]) Verbatim(s string) {
	if w.plain || w.singleLine || w.maxLen > 0 {
		w.Text(s)
		return
	}
	w.flushBreaks()
	w.escape(s)
}

// Edge marks the start or end of a block, such as a quote. It belongs on both sides of the block's opening and closing
// markup.
//
// One line break on either side of an edge is dropped, since the block already starts a new line. In plain text, an
// edge is itself a line break.
func (w *Writer[T]) Edge() {
	if w.singleLine {
		w.edge = true
		return
	}
	if !w.edge && w.breaks > 0 {
		w.breaks--
	}
	w.edge = true
	w.skipBreak = true
}

func (w *Writer[T]) lineBreakSeen() {
	switch {
	case w.singleLine:
		w.breaks = 1
	case w.skipBreak:
		w.skipBreak = false
	default:
		w.breaks++
	}
}

// pendingBreaks returns how many breaks flushBreaks will write.
func (w *Writer[T]) pendingBreaks() int {
	if !w.started {
		return 0
	}
	n := w.breaks
	if w.edge && w.plain && !(w.singleLine && n > 0) {
		n++
	}
	return n
}

// flushBreaks writes the breaks held back, and must precede any output.
func (w *Writer[T]) flushBreaks() {
	if w.breaks > 0 || w.edge {
		n := w.pendingBreaks()
		for range n {
			w.buf = append(w.buf, w.lineBreak...)
		}
		w.length += n
		w.breaks = 0
		w.edge = false
	}
	w.skipBreak = false
	w.started = true
}

// needsEscape marks the bytes that are special in HTML.
var needsEscape = [256]bool{'&': true, '<': true, '>': true, '"': true, '\'': true}

func (w *Writer[T]) escape(s string) {
	if w.plain {
		w.buf = append(w.buf, s...)
		return
	}
	w.buf = appendEscaped(w.buf, s)
}

func appendEscaped(dst []byte, s string) []byte {
	start := 0
	for i := range len(s) {
		if !needsEscape[s[i]] {
			continue
		}
		dst = append(dst, s[start:i]...)
		start = i + 1
		switch s[i] {
		case '&':
			dst = append(dst, "&amp;"...)
		case '<':
			dst = append(dst, "&lt;"...)
		case '>':
			dst = append(dst, "&gt;"...)
		case '"':
			dst = append(dst, "&#34;"...)
		case '\'':
			dst = append(dst, "&#39;"...)
		}
	}
	return append(dst, s[start:]...)
}
