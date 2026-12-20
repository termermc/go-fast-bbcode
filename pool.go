package bbcode

import (
	"strings"
	"sync"
)

// ParserPool leases out parsers, so that their memory is reused between requests. The zero value is ready to use.
//
// Many goroutines may call [ParserPool.Lease] concurrently, but the [ParserLease] returned by it must still be used by
// only one goroutine at a time.
type ParserPool struct {
	pool sync.Pool
}

// ParserLease is a [Parser] on lease from a [ParserPool]. It has all the methods of the parser, and
// [ParserLease.Release] to return it to the pool. To pass just the parser to a function, use the Parser field.
type ParserLease struct {
	// Parser is nil once the lease is released, so using it after that panics.
	*Parser

	pool *ParserPool

	// The parser's releases when the lease began.
	releases uint64
}

// Lease returns a parser that is the caller's alone until it calls [ParserLease.Release].
func (pp *ParserPool) Lease() ParserLease {
	p := pp.get()
	return ParserLease{
		Parser:   p,
		pool:     pp,
		releases: p.releases.Load(),
	}
}

// Release resets the parser and returns it to the [ParserPool] it was leased from. As with [Parser.Reset], every [Doc]
// from it becomes invalid, though strings taken from them stay valid.
//
// Releasing a lease again does nothing, even if it is through a copy of the lease. The parser must not be used
// afterward, including through a copy.
func (l *ParserLease) Release() {
	p := l.Parser
	if p == nil {
		return
	}
	l.Parser = nil
	if p.releases.CompareAndSwap(l.releases, l.releases+1) {
		l.pool.put(p)
	}
}

func (pp *ParserPool) get() *Parser {
	p, ok := pp.pool.Get().(*Parser)
	if !ok {
		p = NewParser()
	}
	return p
}

func (pp *ParserPool) put(p *Parser) {
	p.Reset()
	pp.pool.Put(p)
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

// RendererLease is a [Renderer] on lease from a [RendererPool]. It has all the methods of the renderer, and
// [RendererLease.Release] to return it to the pool. To pass just the renderer to a function, use the Renderer field.
type RendererLease struct {
	// Renderer is nil once the lease is released, so using it after that panics.
	*Renderer

	pool *RendererPool

	// The renderer's releases when the lease began.
	releases uint64
}

// NewRendererPool returns a pool of renderers with the given configuration.
func NewRendererPool(config Config) *RendererPool {
	return &RendererPool{
		config: config,
	}
}

// Lease returns a renderer that is the caller's alone until it calls [RendererLease.Release].
func (rp *RendererPool) Lease() RendererLease {
	r := rp.get()
	return RendererLease{
		Renderer: r,
		pool:     rp,
		releases: r.data.releases.Load(),
	}
}

// Render parses src and returns it rendered, leasing a parser and a renderer to do so. If rendering wouldn't change src,
// it returns src itself without allocating.
//
// Lease them yourself to get more out of a document than its output, or to call [Renderer.IsTruncated].
func (rp *RendererPool) Render(src string, set *TagSet) string {
	clean := 0
	if strings.IndexByte(src, '[') < 0 {
		var unchanged bool
		if clean, unchanged = rp.config.scan(src); unchanged {
			return src
		}
	}
	r := rp.get()
	defer rp.put(r)
	return r.data.renderSource(src, set, struct{}{}, clean)
}

// Release returns the renderer to the [RendererPool] it was leased from. Output from it stays valid.
//
// Releasing a lease again does nothing, even if it is through a copy of the lease. The renderer must not be used
// afterward, including through a copy, so call [Renderer.IsTruncated] first if needed.
func (l *RendererLease) Release() {
	r := l.Renderer
	if r == nil {
		return
	}
	l.Renderer = nil
	if r.data.releases.CompareAndSwap(l.releases, l.releases+1) {
		l.pool.put(r)
	}
}

func (rp *RendererPool) get() *Renderer {
	r, ok := rp.pool.Get().(*Renderer)
	if !ok {
		r = NewRenderer(rp.config)
	}
	return r
}

func (rp *RendererPool) put(r *Renderer) {
	r.data.forget()
	rp.pool.Put(r)
}

// RendererPoolData is a [RendererPool] whose handlers use the caller's own data, which is given for each document. Use
// [NewRendererPoolData] to create one.
type RendererPoolData[T any] struct {
	config ConfigData[T]
	pool   sync.Pool
}

// RendererLeaseData is a [RendererData] on lease from a [RendererPoolData]. It has all the methods of the renderer, and
// [RendererLeaseData.Release] to return it to the pool. To pass just the renderer to a function, use the RendererData
// field.
type RendererLeaseData[T any] struct {
	// RendererData is nil once the lease is released, so using it after that panics.
	*RendererData[T]

	pool *RendererPoolData[T]

	// The renderer's releases when the lease began.
	releases uint64
}

// NewRendererPoolData returns a pool of renderers with the given configuration.
func NewRendererPoolData[T any](config ConfigData[T]) *RendererPoolData[T] {
	return &RendererPoolData[T]{config: config}
}

// Lease returns a renderer that is the caller's alone until it calls [RendererLeaseData.Release].
func (rp *RendererPoolData[T]) Lease() RendererLeaseData[T] {
	r := rp.get()
	return RendererLeaseData[T]{RendererData: r, pool: rp, releases: r.releases.Load()}
}

// Render parses src and returns it rendered, leasing a parser and a renderer to do so. Handlers can use data as Data in
// [WriterData]. If rendering wouldn't change src, it returns src itself without allocating.
//
// Lease them yourself to get more out of a document than its output, to load data for many documents before rendering
// them, or to call [RendererData.IsTruncated].
func (rp *RendererPoolData[T]) Render(src string, set *TagSet, data T) string {
	clean := 0
	if strings.IndexByte(src, '[') < 0 {
		var unchanged bool
		if clean, unchanged = rp.config.scan(src); unchanged {
			return src
		}
	}
	r := rp.get()
	defer rp.put(r)
	return r.renderSource(src, set, data, clean)
}

// Release returns the renderer to the [RendererPoolData] it was leased from. Output from it stays valid.
//
// Releasing a lease again does nothing, even if it is through a copy of the lease. The renderer must not be used
// afterward, including through a copy, so call [RendererData.IsTruncated] first if needed.
func (l *RendererLeaseData[T]) Release() {
	r := l.RendererData
	if r == nil {
		return
	}
	l.RendererData = nil
	if r.releases.CompareAndSwap(l.releases, l.releases+1) {
		l.pool.put(r)
	}
}

func (rp *RendererPoolData[T]) get() *RendererData[T] {
	r, ok := rp.pool.Get().(*RendererData[T])
	if !ok {
		r = NewRendererData(rp.config)
	}
	return r
}

func (rp *RendererPoolData[T]) put(r *RendererData[T]) {
	r.forget()
	rp.pool.Put(r)
}

// forget drops what the renderer still refers to of the document and the caller's data, which is only the case if a
// handler panicked.
func (r *RendererData[T]) forget() {
	r.w = WriterData[T]{}
}
