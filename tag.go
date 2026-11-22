package bbcode

import (
	"fmt"
	"strings"
)

// ContentMode controls how the content between a tag's opening and closing
// tags is treated.
type ContentMode uint8

const (
	// ContentParse parses the content as BB code (the default).
	ContentParse ContentMode = iota
	// ContentVerbatim takes the content literally up to the first matching
	// closing tag. The renderer writes it HTML-escaped between Open and Close.
	ContentVerbatim
	// ContentRaw takes the content literally up to the first matching
	// closing tag, but writes nothing for it: Open is expected to render the
	// content itself (via TagInfo.Content), as for [URL]link[/URL] or [IMG].
	ContentRaw
)

// OpenFunc renders a tag's opening HTML by appending to dst. It returns
// ok=false to reject the tag (an invalid option, an unsafe URL, ...), in
// which case anything appended is discarded and the tag is rendered as the
// literal text the user wrote.
type OpenFunc func(dst []byte, t TagInfo) (out []byte, ok bool)

// CloseFunc renders a tag's closing HTML by appending to dst. It is only
// called if the corresponding OpenFunc accepted the tag.
type CloseFunc func(dst []byte, t TagInfo) []byte

// TagDef defines a BB code tag.
type TagDef struct {
	// Name is the tag name, matched case-insensitively.
	Name string

	// Block marks the tag as block-level. A single newline directly before
	// and after the opening and closing tags of a block element is dropped,
	// since the element already breaks the line.
	Block bool

	// Preformatted means newlines in the content are emitted as "\n" rather
	// than "<br />" (for content rendered inside <pre>).
	Preformatted bool

	// Container marks a tag whose content is a sequence of child elements
	// (such as [LIST] or [TABLE]). Whitespace-only text directly inside it is
	// dropped and any other stray content is wrapped in StrayOpen/StrayClose
	// so the output remains well-formed HTML.
	Container  bool
	StrayOpen  string
	StrayClose string

	// AutoClose marks a tag that does not need a closing tag: it is closed
	// by the next tag of the same name or by the closing tag of an
	// enclosing element (as with [*] list items).
	AutoClose bool

	// Parents, if non-empty, restricts the tag to appear directly inside
	// one of the named tags. Elsewhere it is treated as text.
	Parents []string

	// NotInside lists tags the tag may not appear within, at any depth
	// (links may not contain links, for instance).
	NotInside []string

	// Content is how the tag's content is treated. If ContentFunc is set it
	// is called instead with the tag's option (nil if none), so that e.g.
	// [CODE=rich] can parse its content while [CODE] does not.
	Content     ContentMode
	ContentFunc func(option []byte) ContentMode

	// Open and Close render the tag. A nil Open writes nothing and accepts
	// the tag; a nil Close writes nothing.
	Open  OpenFunc
	Close CloseFunc
}

// TagInfo gives renderers access to a tag occurrence. It is only valid for
// the duration of the OpenFunc/CloseFunc call; retain copies of the slices
// if needed beyond that.
type TagInfo struct {
	src []byte
	n   *node
	def *TagDef
}

// Name returns the canonical (definition) name of the tag.
func (t TagInfo) Name() string { return t.def.Name }

// HasOption reports whether the tag was written with an option
// ([TAG=option]).
func (t TagInfo) HasOption() bool { return t.n.optStart >= 0 }

// Option returns the tag's option with surrounding quotes and whitespace
// removed, or nil if there was none.
func (t TagInfo) Option() []byte {
	if t.n.optStart < 0 {
		return nil
	}
	return t.src[t.n.optStart:t.n.optEnd]
}

// Attr returns the value of a key=value attribute, as in
// [IMG alt="text" width="100px"]. Keys are matched case-insensitively.
func (t TagInfo) Attr(key string) ([]byte, bool) {
	if t.n.attrStart < 0 {
		return nil, false
	}
	return findAttr(t.src[t.n.attrStart:t.n.attrEnd], key)
}

// Content returns the raw content of a ContentVerbatim or ContentRaw tag,
// or nil for parsed tags.
func (t TagInfo) Content() []byte {
	if t.n.flags&(flagVerbatim|flagRaw) == 0 {
		return nil
	}
	return t.src[t.n.contStart:t.n.contEnd]
}

// Source returns the opening tag exactly as written.
func (t TagInfo) Source() []byte { return t.src[t.n.start:t.n.end] }

// findAttr scans a raw attribute list such as `a=1 b="two words" c='x'`.
func findAttr(s []byte, key string) ([]byte, bool) {
	i := 0
	for i < len(s) {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		ks := i
		for i < len(s) && s[i] != '=' && !isSpace(s[i]) {
			i++
		}
		k := s[ks:i]
		var v []byte
		if i < len(s) && s[i] == '=' {
			i++
			if i < len(s) && (s[i] == '"' || s[i] == '\'') {
				q := s[i]
				i++
				vs := i
				for i < len(s) && s[i] != q {
					i++
				}
				v = s[vs:i]
				if i < len(s) {
					i++
				}
			} else {
				vs := i
				for i < len(s) && !isSpace(s[i]) {
					i++
				}
				v = s[vs:i]
			}
		}
		if len(k) > 0 && equalFold(k, key) {
			if v == nil {
				v = s[i:i]
			}
			return v, true
		}
	}
	return nil, false
}

// tagDef is the compiled form of a TagDef.
type tagDef struct {
	TagDef
	lname     string // lowercase name
	parents   []uint16
	notInside []uint16
}

// MaxTagNameLen is the longest tag name recognised.
const MaxTagNameLen = 32

// Processor holds a compiled set of tag definitions. It is immutable after
// creation and safe for concurrent use.
type Processor struct {
	tags     []tagDef // index 0 is reserved for "no tag"
	byName   map[string]uint16
	table    []uint16 // open-addressing hash of lowercase names to tag ids
	mask     uint32
	maxDepth int
}

// Options configures a Processor.
type Options struct {
	// MaxDepth bounds how deeply tags may nest; deeper tags are rendered as
	// text. Zero means DefaultMaxDepth.
	MaxDepth int
}

// DefaultMaxDepth is the default nesting limit.
const DefaultMaxDepth = 64

// New compiles a set of tag definitions into a Processor.
func New(defs []TagDef, opts Options) (*Processor, error) {
	p := &Processor{
		tags:     make([]tagDef, 1, len(defs)+1),
		byName:   make(map[string]uint16, len(defs)),
		maxDepth: opts.MaxDepth,
	}
	if p.maxDepth <= 0 {
		p.maxDepth = DefaultMaxDepth
	}
	for _, d := range defs {
		ln := strings.ToLower(d.Name)
		if ln == "" || len(ln) > MaxTagNameLen {
			return nil, fmt.Errorf("bbcode: invalid tag name %q", d.Name)
		}
		for i := 0; i < len(ln); i++ {
			if !isNameChar(ln[i]) {
				return nil, fmt.Errorf("bbcode: invalid character in tag name %q", d.Name)
			}
		}
		if _, dup := p.byName[ln]; dup {
			return nil, fmt.Errorf("bbcode: duplicate tag %q", d.Name)
		}
		if len(p.tags) >= 1<<16-1 {
			return nil, fmt.Errorf("bbcode: too many tags")
		}
		p.byName[ln] = uint16(len(p.tags))
		p.tags = append(p.tags, tagDef{TagDef: d, lname: ln})
	}
	resolve := func(owner string, names []string) ([]uint16, error) {
		ids := make([]uint16, 0, len(names))
		for _, n := range names {
			id, ok := p.byName[strings.ToLower(n)]
			if !ok {
				return nil, fmt.Errorf("bbcode: tag %q refers to unknown tag %q", owner, n)
			}
			ids = append(ids, id)
		}
		return ids, nil
	}
	size := 16
	for size < 4*len(p.tags) {
		size *= 2
	}
	p.table = make([]uint16, size)
	p.mask = uint32(size - 1)
	for i := 1; i < len(p.tags); i++ {
		h := nameHash([]byte(p.tags[i].lname)) & p.mask
		for p.table[h] != 0 {
			h = (h + 1) & p.mask
		}
		p.table[h] = uint16(i)
	}
	for i := 1; i < len(p.tags); i++ {
		t := &p.tags[i]
		var err error
		if t.parents, err = resolve(t.Name, t.Parents); err != nil {
			return nil, err
		}
		if t.notInside, err = resolve(t.Name, t.NotInside); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func isNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '*' || c == '_' || c == '-'
}

// nameHash is a case-insensitive FNV-1a hash.
func nameHash(name []byte) uint32 {
	h := uint32(2166136261)
	for _, c := range name {
		h = (h ^ uint32(c|0x20)) * 16777619
	}
	return h
}

func (p *Processor) lookup(name []byte) uint16 {
	if len(name) > MaxTagNameLen {
		return 0
	}
	for h := nameHash(name) & p.mask; ; h = (h + 1) & p.mask {
		id := p.table[h]
		if id == 0 || equalFold(name, p.tags[id].lname) {
			return id
		}
	}
}

func (p *Processor) contentMode(d *tagDef, opt []byte) ContentMode {
	if d.ContentFunc != nil {
		return d.ContentFunc(opt)
	}
	return d.Content
}
