package bbcode

import (
	"io"
	"sync"
	"unsafe"
)

type renderer struct {
	tags  []tagDef
	src   []byte
	nodes []node
	out   []byte

	// If nlEnd == len(out), the output ends with a newline produced by text
	// that starts at out[nlMark:]. Block elements remove it.
	nlMark, nlEnd int
	nlPre         bool
	// skipNL drops a single leading newline from the next text (after a
	// block element's opening or closing tag).
	skipNL bool
}

// AppendHTML renders doc as HTML, appending to dst.
func (d Document) AppendHTML(dst []byte) []byte {
	if len(d.nodes) == 0 {
		return dst
	}
	r := renderer{tags: d.p.tags, src: d.src, nodes: d.nodes, out: dst, nlEnd: -1}
	r.children(0, true, nil, false)
	return r.out
}

// WriteHTML renders doc as HTML into a temporary buffer and writes it to w.
func (d Document) WriteHTML(w io.Writer) (int, error) {
	bp := bufPool.Get().(*[]byte)
	buf := d.AppendHTML((*bp)[:0])
	n, err := w.Write(buf)
	*bp = buf
	bufPool.Put(bp)
	return n, err
}

var bufPool = sync.Pool{New: func() any { b := make([]byte, 0, 4096); return &b }}

func (r *renderer) text(s []byte, pre bool) {
	if r.skipNL {
		r.skipNL = false
		s = trimLeadingNL(s)
	}
	if len(s) == 0 {
		return
	}
	r.out = AppendEscaped(r.out, s, !pre)
	if c := s[len(s)-1]; c == '\n' || c == '\r' {
		r.nlEnd = len(r.out)
		r.nlPre = pre
		if pre {
			r.nlMark = r.nlEnd - 1
		} else {
			r.nlMark = r.nlEnd - len(brNL)
		}
	}
}

func (r *renderer) children(parent int32, asTag bool, pdef *tagDef, pre bool) {
	container := asTag && pdef != nil && pdef.Container
	wrapped := false
	for c := r.nodes[parent].first; c >= 0; c = r.nodes[c].next {
		nd := &r.nodes[c]
		if nd.kind == kindText {
			s := r.src[nd.start:nd.end]
			if container {
				if isBlank(s) {
					continue
				}
				if !wrapped {
					r.out = append(r.out, pdef.StrayOpen...)
					wrapped = true
				}
			}
			r.text(s, pre)
			continue
		}
		if !container {
			r.tag(c, asTag, pre, "", "")
			continue
		}
		if len(r.tags[nd.tag].parents) == 0 {
			// a tag that is not a proper child of the container: stray
			if !wrapped {
				r.out = append(r.out, pdef.StrayOpen...)
				wrapped = true
			}
			r.tag(c, false, pre, "", "")
			continue
		}
		// a proper child (the parser has checked the parent type)
		okPrefix, failPrefix := "", pdef.StrayOpen
		if wrapped {
			okPrefix, failPrefix = pdef.StrayClose, ""
		}
		if r.tag(c, true, pre, okPrefix, failPrefix) {
			wrapped = false
		} else {
			wrapped = true
		}
	}
	if wrapped {
		r.out = append(r.out, pdef.StrayClose...)
	}
}

// tag renders tag node c. parentAsTag reports whether the parent element
// was rendered as a tag (rather than as literal text). okPrefix is written
// before the tag's HTML if it renders as a tag, failPrefix before the
// literal text otherwise. It reports whether the tag rendered as a tag.
func (r *renderer) tag(c int32, parentAsTag bool, pre bool, okPrefix, failPrefix string) bool {
	nd := &r.nodes[c]
	def := &r.tags[nd.tag]
	if nd.flags&flagClosed != 0 && (parentAsTag || len(def.parents) == 0) {
		trimmed := false
		if def.Block && r.nlEnd == len(r.out) {
			r.out = r.out[:r.nlMark]
			trimmed = true
		}
		mark := len(r.out)
		r.out = append(r.out, okPrefix...)
		info := TagInfo{src: r.src, n: nd, def: &def.TagDef}
		ok := true
		if def.Open != nil {
			r.out, ok = def.Open(r.out, info)
		}
		if ok {
			r.nlEnd = -1
			r.skipNL = def.Block
			inner := pre || def.Preformatted
			switch {
			case nd.flags&flagVerbatim != 0:
				s := r.src[nd.contStart:nd.contEnd]
				if def.Block {
					s = trimTrailingNL(trimLeadingNL(s))
				}
				r.skipNL = false
				r.out = AppendEscaped(r.out, s, !inner)
			case nd.flags&flagRaw != 0:
			default:
				r.children(c, true, def, inner)
				if def.Block && r.nlEnd == len(r.out) {
					r.out = r.out[:r.nlMark]
				}
			}
			if def.Close != nil {
				r.out = def.Close(r.out, info)
			}
			r.nlEnd = -1
			r.skipNL = def.Block
			return true
		}
		r.out = r.out[:mark]
		if trimmed {
			if r.nlPre {
				r.out = append(r.out, '\n')
			} else {
				r.out = append(r.out, brNL...)
			}
			r.nlEnd = len(r.out)
		}
	}
	// literal
	r.out = append(r.out, failPrefix...)
	r.text(r.src[nd.start:nd.end], pre)
	if nd.flags&(flagVerbatim|flagRaw) != 0 {
		r.text(r.src[nd.contStart:nd.contEnd], pre)
	} else {
		r.children(c, false, def, pre)
	}
	if nd.closeEnd > nd.closeStart {
		r.text(r.src[nd.closeStart:nd.closeEnd], pre)
	}
	return false
}

// Render parses src and renders it as HTML into the arena's output buffer.
// The returned slice is valid until the arena is Reset. Rendering many
// documents in sequence this way performs no allocations once the arena
// has grown to fit.
func (a *Arena) Render(p *Processor, src []byte) []byte {
	doc := p.Parse(a, src)
	start := len(a.out)
	a.out = doc.AppendHTML(a.out)
	return a.out[start:len(a.out):len(a.out)]
}

// RenderString is like Render for a string source.
func (a *Arena) RenderString(p *Processor, src string) []byte {
	return a.Render(p, unsafe.Slice(unsafe.StringData(src), len(src)))
}

var arenaPool = sync.Pool{New: func() any { return new(Arena) }}

// putArena returns a to the pool unless it has grown unusually large.
func putArena(a *Arena) {
	a.Reset()
	if cap(a.slab) <= 1<<14 && cap(a.out) <= 1<<20 {
		arenaPool.Put(a)
	}
}

// AppendHTML parses src and appends its HTML rendering to dst, using a
// pooled arena. It allocates only when dst lacks capacity.
func (p *Processor) AppendHTML(dst, src []byte) []byte {
	a := arenaPool.Get().(*Arena)
	dst = p.Parse(a, src).AppendHTML(dst)
	putArena(a)
	return dst
}

// Render returns the HTML rendering of src as a newly allocated slice.
func (p *Processor) Render(src []byte) []byte {
	a := arenaPool.Get().(*Arena)
	out := a.Render(p, src)
	res := make([]byte, len(out))
	copy(res, out)
	putArena(a)
	return res
}

// RenderString returns the HTML rendering of src.
func (p *Processor) RenderString(src string) string {
	a := arenaPool.Get().(*Arena)
	s := string(a.RenderString(p, src))
	putArena(a)
	return s
}
