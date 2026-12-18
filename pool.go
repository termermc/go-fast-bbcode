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

// sharedParsers holds the parsers for [RendererPool.Render] and [RendererPoolData.Render].
var sharedParsers ParserPool

// RendererPool leases out renderers that share a configuration. Use [NewRendererPool] to create one.
//
// Unlike a [Renderer], a pool can be used by many goroutines at once. It must not be copied after first use.
type RendererPool struct {
	config Config
	pool   sync.Pool
}

// NewRendererPool returns a pool of renderers with the given configuration.
func NewRendererPool(config Config) *RendererPool {
	return &RendererPool{config: config}
}

// Lease returns a renderer that is the caller's alone until it calls [Renderer.Release].
func (rp *RendererPool) Lease() *Renderer {
	r, ok := rp.pool.Get().(*Renderer)
	if !ok {
		r = NewRenderer(rp.config)
	}
	r.data.pool = &rp.pool
	return r
}

// Render parses src and returns it rendered, leasing a parser and a renderer to do so.
//
// Lease them yourself to get more out of a document than its output, or to call [Renderer.IsTruncated].
func (rp *RendererPool) Render(src string, set *TagSet) string {
	r := rp.Lease()
	defer r.Release()
	return r.data.render(src, set, struct{}{})
}

// Release returns the renderer to the [RendererPool] it was leased from. Output from it stays valid. The renderer must
// not be used afterwards, so call [Renderer.IsTruncated] first if needed.
//
// It does nothing if the renderer isn't on lease, which includes renderers made with [NewRenderer].
func (r *Renderer) Release() {
	if pool := r.data.endLease(); pool != nil {
		pool.Put(r)
	}
}

// RendererPoolData is a [RendererPool] whose handlers use the caller's own data, which is given for each document. Use
// [NewRendererPoolData] to create one.
type RendererPoolData[T any] struct {
	config ConfigData[T]
	pool   sync.Pool
}

// NewRendererPoolData returns a pool of renderers with the given configuration.
func NewRendererPoolData[T any](config ConfigData[T]) *RendererPoolData[T] {
	return &RendererPoolData[T]{config: config}
}

// Lease returns a renderer that is the caller's alone until it calls [RendererData.Release].
func (rp *RendererPoolData[T]) Lease() *RendererData[T] {
	r, ok := rp.pool.Get().(*RendererData[T])
	if !ok {
		r = NewRendererData(rp.config)
	}
	r.pool = &rp.pool
	return r
}

// Render parses src and returns it rendered, leasing a parser and a renderer to do so. Handlers can use data as Data in
// [WriterData].
//
// Lease them yourself to get more out of a document than its output, to load data for many documents before rendering
// them, or to call [RendererData.IsTruncated].
func (rp *RendererPoolData[T]) Render(src string, set *TagSet, data T) string {
	r := rp.Lease()
	defer r.Release()
	return r.render(src, set, data)
}

// Release returns the renderer to the [RendererPoolData] it was leased from. Output from it stays valid. The renderer
// must not be used afterwards, so call [RendererData.IsTruncated] first if needed.
//
// It does nothing if the renderer isn't on lease, which includes renderers made with [NewRendererData].
func (r *RendererData[T]) Release() {
	if pool := r.endLease(); pool != nil {
		pool.Put(r)
	}
}

// endLease prepares the renderer for its next lease. It returns the pool to put it in, or nil if it isn't on lease.
func (r *RendererData[T]) endLease() *sync.Pool {
	pool := r.pool
	if pool != nil {
		r.pool = nil
		// If a handler panicked, this still refers to the document and the caller's data.
		r.w = WriterData[T]{}
	}
	return pool
}
