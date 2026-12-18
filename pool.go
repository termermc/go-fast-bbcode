package bbcode

import "sync"

// ParserPool leases out parsers, so that their memory is reused between requests. The zero value is ready to use.
//
// Many goroutines may call [ParserPool.Lease] concurrently, but the [Parser] returned by it must still be used only by
// one goroutine at a time.
type ParserPool struct {
	pool sync.Pool
}

// Lease returns a parser that is the caller's alone until it calls [Parser.Release].
func (pp *ParserPool) Lease() *Parser {
	p, ok := pp.pool.Get().(*Parser)
	if !ok {
		p = NewParser()
	}
	p.pool = pp
	return p
}

// Release resets the parser and returns it to the [ParserPool] it was leased from, if any.
// As with [Parser.Reset], every [Doc] from it becomes invalid, though strings taken from them stay valid. The parser
// must not be used afterward.
//
// If the parser does not belong to a pool, such as one created with [NewParser], this is a no-op.
func (p *Parser) Release() {
	pool := p.pool
	if pool == nil {
		return
	}
	p.pool = nil
	p.Reset()
	pool.pool.Put(p)
}

// RendererPool leases out renderers that share a configuration. Use [NewRendererPool] to create one.
//
// Unlike a [Renderer], a pool can be used by many goroutines at once. It must not be copied after first use.
type RendererPool[T any] struct {
	config Config[T]
	pool   sync.Pool
}

// NewRendererPool returns a pool of renderers with the given configuration.
func NewRendererPool[T any](config Config[T]) *RendererPool[T] {
	return &RendererPool[T]{config: config}
}

// Lease returns a renderer that is the caller's alone until it calls [Renderer.Release].
func (rp *RendererPool[T]) Lease() *Renderer[T] {
	r, ok := rp.pool.Get().(*Renderer[T])
	if !ok {
		r = NewRenderer(rp.config)
	}
	r.pool = rp
	return r
}

// sharedParsers holds the parsers for [RendererPool.Render].
var sharedParsers ParserPool

// Render parses src and returns it rendered, leasing a parser and a renderer to do so.
//
// Lease them yourself to get more out of a document than its output, to load data for many documents before rendering
// them, or to call [Renderer.IsTruncated].
func (rp *RendererPool[T]) Render(src string, set *TagSet, data T) string {
	p := sharedParsers.Lease()
	defer p.Release()
	r := rp.Lease()
	defer r.Release()

	out := r.Append(r.buf[:0], p.Parse(src, set), data)
	r.buf = recycle(out)
	return string(out)
}

// Release returns the renderer to the [RendererPool] it was leased from. Output from it stays valid. The renderer must
// not be used afterwards, so call [Renderer.IsTruncated] first if needed.
//
// It does nothing if the renderer isn't on lease, which includes renderers made with [NewRenderer].
func (r *Renderer[T]) Release() {
	pool := r.pool
	if pool == nil {
		return
	}
	r.pool = nil
	// If a handler panicked, this still refers to the document and the caller's data.
	r.w = Writer[T]{}
	pool.pool.Put(r)
}
