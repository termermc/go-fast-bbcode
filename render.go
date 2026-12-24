package bbcode

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// Handler renders one node. It must call [WriterData.Children] where the node's contents belong, or leave it out to
// omit them.
type Handler = HandlerData[struct{}]

// HandlerData is a [Handler] that uses the caller's own data, such as the names of users. T is the type of the data,
// which is available as Data in [WriterData].
type HandlerData[T any] func(w *WriterData[T], n Node)

// Handlers maps tag names to handlers. Tags without one just show their contents. Handlers never change once built, so
// they can be shared freely.
//
// Start from [HTMLHandlers] or [PlainTextHandlers], or from [EmptyHTMLHandlers] or [EmptyPlainTextHandlers] to handle
// every tag yourself. The zero value is the same as [EmptyHTMLHandlers].
//
// See [HandlersData] for its methods.
type Handlers = HandlersData[struct{}]

// HandlersData is [Handlers] for handlers that use the caller's own data. Start from [HTMLHandlersData] or
// [PlainTextHandlersData], or from [EmptyHTMLHandlersData] or [EmptyPlainTextHandlersData].
type HandlersData[T any] struct {
	byName map[string]HandlerData[T]

	// Whether the output is plain text, not HTML.
	plain bool
}

// With returns a copy of h using the given handler for a tag, replacing any existing one. A nil handler makes the tag
// just show its contents. Tags are matched by name only. With panics if the tag's name isn't valid.
func (h HandlersData[T]) With(tag Tag, handler HandlerData[T]) HandlersData[T] {
	var buf [maxTagName]byte
	name, ok := foldName(&buf, tag.Name)
	if !ok {
		panic("bbcode: invalid tag name " + strconv.Quote(tag.Name))
	}
	byName := make(map[string]HandlerData[T], len(h.byName)+1)
	maps.Copy(byName, h.byName)
	byName[string(name)] = handler
	h.byName = byName
	return h
}

// Get returns the handler for a tag, so that it can be used for another tag, or called by a handler that replaces it.
// Tags are matched by name only. If the tag has no handler, the result is one that just shows the tag's contents, so it
// is never nil.
//
// The handlers for [Table], [TableRow], [TableHeader] and [TableCell] find each other by name, so they are of no use for
// other tags.
func (h HandlersData[T]) Get(tag Tag) HandlerData[T] {
	var buf [maxTagName]byte
	name, _ := foldName(&buf, tag.Name)
	if handler := h.byName[string(name)]; handler != nil {
		return handler
	}
	return func(w *WriterData[T], n Node) {
		w.Children(n)
	}
}

// Unhandled returns the names of the tags in set that h has no handler for, in alphabetical order. These just show
// their contents, so a forgotten handler or a typo in its tag name is easy to miss. Use
// [HandlersData.MustHandle] to check for them when the program starts.
//
// If a tag should just show its contents, use [HandlersData.With] to give it a nil handler, and it won't be returned.
func (h HandlersData[T]) Unhandled(set *TagSet) []string {
	var names []string
	for _, t := range set.tags[1:] {
		if _, ok := h.byName[t.Name]; !ok {
			names = append(names, t.Name)
		}
	}
	slices.Sort(names)
	return names
}

// MustHandle returns h unchanged, but panics if [HandlersData.Unhandled] returns any tags for any of the given sets. It
// is meant for handlers in package-level variables, so that a missing one stops the program from starting.
func (h HandlersData[T]) MustHandle(sets ...*TagSet) HandlersData[T] {
	var missing []string
	for _, set := range sets {
		missing = append(missing, h.Unhandled(set)...)
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		for i, name := range missing {
			missing[i] = strconv.Quote(name)
		}
		panic("bbcode: no handler for [" + strings.Join(slices.Compact(missing), " ") + "]")
	}
	return h
}

// Config configures a [Renderer] or [RendererPool]. See [ConfigData] for its fields.
type Config = ConfigData[struct{}]

// ConfigData configures a [RendererData] or [RendererPoolData]. T is the type of the data that the handlers use.
type ConfigData[T any] struct {
	Handlers HandlersData[T]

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
type Renderer struct {
	data RendererData[struct{}]
}

// NewRenderer returns a [Renderer] with the given configuration.
func NewRenderer(config Config) *Renderer {
	return &Renderer{
		data: *NewRendererData(config),
	}
}

// Append renders doc and appends the result to dst, returning the extended slice. Line breaks at the very start and end
// are dropped.
func (r *Renderer) Append(dst []byte, doc *Doc) []byte {
	return r.data.Append(dst, doc, struct{}{})
}

// Render renders doc and returns the result, which is the same as that of [Renderer.Append].
func (r *Renderer) Render(doc *Doc) string {
	return r.data.Render(doc, struct{}{})
}

// IsTruncated returns whether the last document was cut short by MaxLen in [Config].
func (r *Renderer) IsTruncated() bool {
	return r.data.IsTruncated()
}

// RendererData is a [Renderer] whose handlers use the caller's own data, which is given for each document.
type RendererData[T any] struct {
	_ cacheLinePad

	config ConfigData[T]
	w      WriterData[T]

	// tables holds the handlers for each TagSet seen, indexed by slot.
	tables map[*TagSet][]HandlerData[T]

	// The last TagSet used and its table, as documents usually share one.
	lastSet   *TagSet
	lastTable []HandlerData[T]

	// Reused by Render.
	buf buffer

	// How many times a lease has released this.
	releases atomic.Uint64

	_ cacheLinePad
}

// NewRendererData returns a [RendererData] with the given configuration.
func NewRendererData[T any](config ConfigData[T]) *RendererData[T] {
	if config.LineBreak == "" {
		config.LineBreak = "<br>"
		if config.Handlers.plain {
			config.LineBreak = "\n"
		}
	}
	return &RendererData[T]{
		config: config,
		tables: make(map[*TagSet][]HandlerData[T]),
	}
}

// Append renders doc and appends the result to dst, returning the extended slice. Line breaks at the very start and end
// are dropped. Handlers can use data as Data in [WriterData].
func (r *RendererData[T]) Append(dst []byte, doc *Doc, data T) []byte {
	var clean int
	if doc.isText() {
		var unchanged bool
		if clean, unchanged = r.config.scan(doc.src); unchanged {
			r.w.truncated = false
			return append(dst, doc.src...)
		}
	}
	return []byte(r.appendDoc(buffer(dst), doc, data, clean))
}

// Render renders doc and returns the result, which is the same as that of [RendererData.Append]. If rendering wouldn't
// change the source, it returns the source itself without allocating. Handlers can use data as Data in [WriterData].
func (r *RendererData[T]) Render(doc *Doc, data T) string {
	clean := 0
	if doc.isText() {
		var unchanged bool
		if clean, unchanged = r.config.scan(doc.src); unchanged {
			r.w.truncated = false
			return doc.src
		}
	}
	return r.renderDoc(doc, data, clean)
}

// appendDoc is Append without the shortcut for unchanged text. If doc has no tags, clean is the result of scan, or 0 if
// it wasn't called. Otherwise, it must be 0.
func (r *RendererData[T]) appendDoc(dst buffer, doc *Doc, data T, clean int) buffer {
	r.w = WriterData[T]{
		Data:       data,
		buf:        dst,
		doc:        doc,
		handlers:   r.table(doc.set),
		current:    noParent,
		lineBreak:  r.config.LineBreak,
		maxLen:     r.config.MaxLen,
		plain:      r.config.Handlers.plain,
		singleLine: r.config.LineBreak == " ",
	}
	if clean > 0 {
		r.w.textFrom(doc.src, clean)
	} else {
		r.w.nodes(0, uint32(len(doc.nodes)))
	}
	dst = r.w.buf
	// Don't keep the caller's data alive.
	r.w = WriterData[T]{truncated: r.w.truncated}
	return dst
}

// IsTruncated returns whether the last document was cut short by MaxLen in [ConfigData].
func (r *RendererData[T]) IsTruncated() bool {
	return r.w.truncated
}

func (r *RendererData[T]) table(set *TagSet) []HandlerData[T] {
	if r.lastSet != set {
		r.lastTable = r.findTable(set)
		r.lastSet = set
	}
	return r.lastTable
}

func (r *RendererData[T]) findTable(set *TagSet) []HandlerData[T] {
	if t, ok := r.tables[set]; ok {
		return t
	}
	if len(r.tables) >= 64 {
		// The caller must be creating sets on the fly.
		clear(r.tables)
	}
	t := make([]HandlerData[T], len(set.tags))
	for slot, tag := range set.tags {
		t[slot] = r.config.Handlers.byName[tag.Name]
	}
	r.tables[set] = t
	return t
}

// scan returns whether text, the whole contents of a document without tags, is certain to render as a string exactly
// equal to its current version.
// If not, the first clean bytes have nothing for textFrom to replace, so it doesn't have to check them again.
func (c *ConfigData[T]) scan(text string) (clean int, unchanged bool) {
	// There are never more characters than bytes, so anything shorter is sure to fit in MaxLen.
	if c.MaxLen > 0 && len(text) > c.MaxLen {
		return 0, false
	}
	var special *[256]bool
	if c.Handlers.plain {
		special = &plainSpecial
	} else {
		special = &htmlSpecial
	}
	for i := range len(text) {
		if special[text[i]] {
			return i, false
		}
	}
	return len(text), c.LineBreak != " " || isSingleSpaced(text)
}

// isSingleSpaced returns whether the only blanks in s are lone spaces between other characters.
func isSingleSpaced(s string) bool {
	// The start counts as a blank, so that a space there is found too.
	afterBlank := true
	for i := range len(s) {
		blank := isBlank(s[i])
		if blank && (afterBlank || s[i] == '\t') {
			return false
		}
		afterBlank = blank
	}
	return s == "" || !afterBlank
}

// renderSource parses src and returns it rendered, without the shortcut for unchanged text. clean is as for appendDoc.
func (r *RendererData[T]) renderSource(src string, set *TagSet, data T, clean int) string {
	p := sharedParsers.get()
	defer sharedParsers.put(p)
	return r.renderDoc(p.Parse(src, set), data, clean)
}

// renderDoc is Render without the shortcut for unchanged text. clean is as for appendDoc.
func (r *RendererData[T]) renderDoc(doc *Doc, data T, clean int) string {
	out := r.appendDoc(r.buf[:0], doc, data, clean)
	r.buf = recycleBuffer(out)
	// This is cheap, as it only looks at the contents if the lengths are the same.
	if string(out) == doc.src {
		return doc.src
	}
	return string(out)
}

// Writer is what a [Handler] writes its output to. See [WriterData] for its methods.
type Writer = WriterData[struct{}]

// WriterData is what a [HandlerData] writes its output to.
type WriterData[T any] struct {
	// Data is the value passed to RendererData.Append or RendererPoolData.Render.
	Data T

	buf      buffer
	doc      *Doc
	handlers []HandlerData[T]

	// Index of the tag being rendered, or noParent.
	current uint32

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
func (w *WriterData[T]) Children(n Node) {
	w.nodes(n.index+1, n.data().next)
}

func (w *WriterData[T]) nodes(first, end uint32) {
	for i := first; i < end && !w.truncated; i = w.doc.nodes[i].next {
		w.Node(Node{w.doc, i})
	}
}

// Node renders n itself with its usual handler. It is for handlers that need to treat some children specially. Like
// [WriterData.Children], it does nothing once [WriterData.IsTruncated] returns true.
func (w *WriterData[T]) Node(n Node) {
	if w.truncated {
		return
	}
	d := n.data()
	if d.slot == textSlot {
		w.Text(n.Content())
		return
	}
	if n.IsDangling() {
		w.Text(n.Source())
		return
	}
	outer := w.current
	w.current = n.index
	if h := w.handlers[d.slot]; h != nil {
		h(w, n)
	} else {
		w.Children(n)
	}
	w.current = outer
}

// IsTruncated returns whether the output has been cut short by MaxLen in [ConfigData]. No more text is written after
// that, but markup still is, so that what was opened can be closed. A handler that writes markup around each child
// should stop when this is true.
func (w *WriterData[T]) IsTruncated() bool {
	return w.truncated
}

// AsWritten renders n with its tags shown as text, as they were written, and its contents as usual. It is for handlers
// that don't accept a tag, such as one with an invalid option.
func (w *WriterData[T]) AsWritten(n Node) {
	d := n.data()
	if d.slot == textSlot {
		w.Text(n.Content())
		return
	}
	w.Text(span{d.outer.start, d.inner.start}.of(w.doc.src))
	w.Children(n)
	w.Text(span{d.inner.end, d.outer.end}.of(w.doc.src))
}

// Parent returns the name of the tag that contains the node being rendered, or with a higher level, of that tag's
// parent and so on. It returns [Text] if there is none. Parent(0) is the immediate parent.
func (w *WriterData[T]) Parent(level int) string {
	i := w.current
	for ; i != noParent && level >= 0; level-- {
		i = w.doc.nodes[i].parent
	}
	if i == noParent {
		return Text
	}
	return Node{w.doc, i}.Tag()
}

// IsInside returns whether the node being rendered is inside a tag with the given name, at any depth.
func (w *WriterData[T]) IsInside(tag string) bool {
	return w.current != noParent && Node{w.doc, w.current}.IsInside(tag)
}

// IsInsideCategory returns whether the node being rendered is inside a tag in any of the given categories, at any
// depth.
func (w *WriterData[T]) IsInsideCategory(category TagCategory) bool {
	return w.current != noParent && Node{w.doc, w.current}.IsInsideCategory(category)
}

// Raw writes markup as it is. It must never be given untrusted text.
func (w *WriterData[T]) Raw(markup string) {
	if !w.truncated {
		w.flushBreaks()
	}
	w.buf = appendText(w.buf, markup)
}

// Attr writes the value of a quoted attribute, escaping it. Unlike with [WriterData.Text], line breaks are unchanged
// and MaxLen in [ConfigData] doesn't apply.
//
// Escaping does not make a URL safe to link to. Use [ParseURL] for that.
func (w *WriterData[T]) Attr(value string) {
	w.escape(value)
}

// IntAttr is like [WriterData.Attr], for integers, such as those from [Node.IntAttr].
func (w *WriterData[T]) IntAttr(value int) {
	w.buf = appendInt(w.buf, value)
}

// FloatAttr is like [WriterData.Attr], for floats, such as those from [Node.FloatAttr]. It writes as many decimals as
// are needed to represent the value exactly, and never an exponent.
func (w *WriterData[T]) FloatAttr(value float64) {
	w.buf = appendFloat(w.buf, value)
}

// Text writes text, escaping it if the output is HTML, and replacing line breaks as configured.
func (w *WriterData[T]) Text(s string) {
	w.textFrom(s, 0)
}

// textFrom is Text for when the first clean bytes of s are known to have nothing to replace.
func (w *WriterData[T]) textFrom(s string, clean int) {
	if w.singleLine || w.maxLen > 0 {
		w.textSlow(s)
		return
	}
	special := &htmlSpecial
	if w.plain {
		special = &plainSpecial
	}
	start := 0
	for i := clean; i < len(s); i++ {
		c := s[i]
		if !special[c] {
			continue
		}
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

// textSlow is Text for when characters must be counted or whitespace collapsed.
func (w *WriterData[T]) textSlow(s string) {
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
		limit := len(s)
		if w.maxLen > 0 {
			limit = w.maxLen - w.length
		}
		size, length := w.plainRun(s[i:], limit)
		w.escape(s[i : i+size])
		w.length += length
		i += size
	}
}

// plainRun returns the size in bytes and length in characters of the text at the start of s that can be output as it
// is, up to limit characters. The first character is known to be such text.
func (w *WriterData[T]) plainRun(s string, limit int) (size, length int) {
	for size < len(s) && length < limit {
		c := s[size]
		switch {
		case c > ' ' && c < utf8.RuneSelf || size == 0 && c < utf8.RuneSelf:
			size++
		case c >= utf8.RuneSelf:
			_, n := utf8.DecodeRuneInString(s[size:])
			size += n
		case c == ' ' && !w.singleLine:
			size++
		case c == ' ' && length+1 < limit && size+1 < len(s) && s[size+1] > ' ':
			// A lone space between words, with room for something after it.
			size++
		default:
			return size, length
		}
		length++
	}
	return size, length
}

// Verbatim writes text for use inside <pre>, where line breaks and spaces are significant. When the output is plain
// text, one line, or limited in length, it is the same as [WriterData.Text].
func (w *WriterData[T]) Verbatim(s string) {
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
func (w *WriterData[T]) Edge() {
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

// Block writes n's contents with markup around them, for markup that starts a new line. It calls [WriterData.Edge]
// wherever it is needed. To make a handler that does only this, use [WrapBlock].
//
// Like with [WriterData.Raw], open and close must never contain untrusted text.
func (w *WriterData[T]) Block(open string, n Node, close string) {
	w.Edge()
	w.Raw(open)
	w.Edge()
	w.Children(n)
	w.Edge()
	w.Raw(close)
	w.Edge()
}

func (w *WriterData[T]) lineBreakSeen() {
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
func (w *WriterData[T]) pendingBreaks() int {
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
func (w *WriterData[T]) flushBreaks() {
	if w.breaks > 0 || w.edge {
		n := w.pendingBreaks()
		for range n {
			w.buf = appendText(w.buf, w.lineBreak)
		}
		w.length += n
		w.breaks = 0
		w.edge = false
	}
	w.skipBreak = false
	w.started = true
}

var (
	// htmlSpecial marks the bytes that [WriterData.Text] can't copy to HTML as they are.
	htmlSpecial = [256]bool{'&': true, '<': true, '>': true, '"': true, '\'': true, '\n': true, '\r': true}

	// plainSpecial marks the bytes that [WriterData.Text] can't copy to plain text as they are.
	plainSpecial = [256]bool{'\n': true, '\r': true}

	// entitySpecial marks the bytes that must be escaped in HTML. Unlike htmlSpecial, it leaves out line breaks, so that
	// appendEscaped doesn't stop at each one only to copy it unchanged.
	entitySpecial = [256]bool{'&': true, '<': true, '>': true, '"': true, '\'': true}
)

func (w *WriterData[T]) escape(s string) {
	if w.plain {
		w.buf = appendText(w.buf, s)
		return
	}
	w.buf = appendEscaped(w.buf, s)
}

func appendEscaped(dst buffer, s string) buffer {
	start := 0
	for i := range len(s) {
		if !entitySpecial[s[i]] {
			continue
		}
		dst = appendText(dst, s[start:i])
		dst = appendEntity(dst, s[i])
		start = i + 1
	}
	return appendText(dst, s[start:])
}

// appendEntity appends c, escaped if it is special in HTML.
func appendEntity(dst buffer, c byte) buffer {
	switch c {
	case '&':
		return appendText(dst, "&amp;")
	case '<':
		return appendText(dst, "&lt;")
	case '>':
		return appendText(dst, "&gt;")
	case '"':
		return appendText(dst, "&#34;")
	case '\'':
		return appendText(dst, "&#39;")
	}
	return appendByte(dst, c)
}
