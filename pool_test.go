package bbcode

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
)

func TestPools(t *testing.T) {
	var parsers ParserPool
	renderers := NewRendererPoolData(ConfigData[pageData]{Handlers: postHTML})

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			src := fmt.Sprintf("[b]%d[/b]", i)
			want := fmt.Sprintf("<strong>%d</strong>", i)
			for range 500 {
				p := parsers.Lease()
				r := renderers.Lease()
				got := string(r.Append(nil, p.Parse(src, fullSet), testData))
				r.Release()
				p.Release()
				if got != want {
					t.Errorf("got %q, want %q", got, want)
					return
				}
			}
		})
	}
	wg.Wait()
}

// testReleaseOnce checks that a lease can't affect a later lease of the same thing once it has been released, not even
// through a copy made before that. leased returns what a lease is for, or nil if it was released.
func testReleaseOnce[L any, P interface {
	*L
	Release()
}, V comparable](t *testing.T, lease func() L, leased func(L) V) {
	t.Helper()
	var none V
	// The pool may drop things, so try until it reuses one.
	for range 1000 {
		first := lease()
		unreleased := first
		P(&first).Release()
		if leased(first) != none {
			t.Fatal("still usable after Release")
		}

		second := lease()
		if leased(second) != leased(unreleased) {
			continue
		}
		P(&first).Release()
		P(&unreleased).Release()
		third := lease()
		if leased(third) == leased(second) {
			t.Error("leased again while on lease")
		}
		return
	}
	t.Fatal("the pool never reused anything")
}

func TestReleaseOnce(t *testing.T) {
	var parsers ParserPool
	testReleaseOnce(t, parsers.Lease, func(l ParserLease) *Parser {
		return l.Parser
	})
	renderers := NewRendererPool(Config{
		Handlers: HTMLHandlers(),
	})
	testReleaseOnce(t, renderers.Lease, func(l RendererLease) *Renderer {
		return l.Renderer
	})
	renderersData := NewRendererPoolData(ConfigData[pageData]{Handlers: postHTML})
	testReleaseOnce(t, renderersData.Lease, func(l RendererLeaseData[pageData]) *RendererData[pageData] {
		return l.RendererData
	})

	// Not from a pool, so there is nothing to release.
	var zero ParserLease
	zero.Release()
}

// Releasing too often must not let goroutines share a parser.
func TestReleaseOnceConcurrently(t *testing.T) {
	var parsers ParserPool
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 2000 {
				src := fmt.Sprintf("[b]%d %d[/b]", i, j)
				p := parsers.Lease()
				unreleased := p
				d := p.Parse(src, fullSet)
				runtime.Gosched()
				if got := d.Source(); got != src {
					t.Errorf("got %q, want %q", got, src)
					return
				}
				p.Release()
				runtime.Gosched()
				p.Release()
				unreleased.Release()
			}
		})
	}
	wg.Wait()
}

func TestReleaseAfterPanic(t *testing.T) {
	renderers := NewRendererPoolData(ConfigData[pageData]{
		Handlers: postHTML.With(Italic, func(*WriterData[pageData], Node) {
			panic("oops")
		}),
	})
	p := NewParser()
	lease := renderers.Lease()
	r := lease.RendererData
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		defer lease.Release()
		r.Append(nil, p.Parse("[b][i]x[/i][/b]", fullSet), testData)
	}()
	if r.w.doc != nil || r.w.Data.users != nil {
		t.Error("released renderer still refers to the document or data")
	}
	if got, want := string(r.Append(nil, p.Parse("[b]x[/b]", fullSet), testData)), "<strong>x</strong>"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// BenchmarkPagePooled is BenchmarkPage with a leased parser and renderer.
func BenchmarkPagePooled(b *testing.B) {
	var parsers ParserPool
	renderers := NewRendererPoolData(ConfigData[pageData]{Handlers: postHTML})
	b.ReportAllocs()
	for b.Loop() {
		p := parsers.Lease()
		r := renderers.Lease()
		var docs [10]*Doc
		for i := range docs {
			docs[i] = p.Parse(benchSrc, fullSet)
		}
		var buf []byte
		for _, d := range docs {
			buf = r.Append(buf, d, testData)
		}
		r.Release()
		p.Release()
	}
}

func TestPoolRender(t *testing.T) {
	renderers := NewRendererPoolData(ConfigData[pageData]{Handlers: postHTML})
	first := renderers.Render("[b]first[/b] [user=42]x[/user]", fullSet, testData)
	second := renderers.Render("[i]second[/i]", fullSet, pageData{})
	// The renderer's buffer is reused, which must not affect earlier output.
	if want := `<strong>first</strong> <a href="/users/42">@al&lt;ice&gt;</a>`; first != want {
		t.Errorf("got %s, want %s", first, want)
	}
	if want := "<em>second</em>"; second != want {
		t.Errorf("got %s, want %s", second, want)
	}
	if got := renderers.Render("", fullSet, testData); got != "" {
		t.Errorf("got %q for an empty source", got)
	}
}

func TestRenderUnchanged(t *testing.T) {
	html := Config{Handlers: HTMLHandlers()}
	plain := Config{Handlers: PlainTextHandlers()}
	preview := Config{Handlers: PlainTextHandlers(), LineBreak: " ", MaxLen: 11}
	for _, tt := range []struct {
		c    Config
		src  string
		want bool
	}{
		{html, "", true},
		{html, "hello  world\t", true},
		{html, "日本語", true},
		{html, "it's", false},
		{html, "a < b", false},
		{html, "a\nb", false},
		{html, "a\r\nb", false},
		{html, "[b]a[/b]", false},
		{plain, "it's a < b", true},
		{plain, "a\r\nb", false},
		{preview, "hello world", true},
		{preview, "hello worlds", false},
		{preview, "a  b", false},
		{preview, "a\tb", false},
		{preview, " a", false},
		{preview, "a ", false},
	} {
		doc := NewParser().Parse(tt.src, fullSet)
		_, unchanged := tt.c.scan(tt.src)
		if got := doc.isText() && unchanged; got != tt.want {
			t.Errorf("unchanged(%q) = %v, want %v", tt.src, got, tt.want)
		}
		r := NewRenderer(tt.c)
		want := string(r.data.appendDoc(nil, doc, struct{}{}, 0))
		if got := string(r.Append(nil, doc)); got != want {
			t.Errorf("Append(%q) = %q, want %q", tt.src, got, want)
		}
		if got := r.Render(doc); got != want {
			t.Errorf("Render(%q) = %q, want %q", tt.src, got, want)
		}
		if got := NewRendererPool(tt.c).Render(tt.src, fullSet); got != want {
			t.Errorf("pool's Render(%q) = %q, want %q", tt.src, got, want)
		}
	}
}

func TestRenderUnchangedNoAllocs(t *testing.T) {
	pool := NewRendererPool(Config{Handlers: HTMLHandlers()})
	p := NewParser()
	r := pool.Lease()
	defer r.Release()
	// The last has brackets, but no tags.
	for _, src := range []string{"", "lol same, thanks for posting", "[lol] same"} {
		if n := testing.AllocsPerRun(100, func() {
			r.Render(p.Parse(src, fullSet))
			p.Reset()
		}); n != 0 {
			t.Errorf("%q: %v allocs, want 0", src, n)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		pool.Render("lol same, thanks for posting", fullSet)
	}); n != 0 {
		t.Errorf("%v allocs using the pool, want 0", n)
	}
}

// The shortcut must not leave IsTruncated as it was for the document before.
func TestRenderUnchangedNotTruncated(t *testing.T) {
	r := NewRenderer(Config{Handlers: HTMLHandlers(), MaxLen: 3})
	p := NewParser()
	long := p.Parse("abcd", fullSet)
	short := p.Parse("abc", fullSet)
	for name, render := range map[string]func(*Doc){
		"Render": func(d *Doc) { r.Render(d) },
		"Append": func(d *Doc) { r.Append(nil, d) },
	} {
		render(long)
		if !r.IsTruncated() {
			t.Errorf("%s: not truncated", name)
		}
		render(short)
		if r.IsTruncated() {
			t.Errorf("%s: still truncated", name)
		}
	}
}

// BenchmarkLeasedRender measures rendering each kind of post to a string using a leased parser and renderer.
func BenchmarkLeasedRender(b *testing.B) {
	p := NewParser()
	r := NewRenderer(Config{Handlers: HTMLHandlers()})
	for _, post := range benchPosts {
		b.Run(post.name, func(b *testing.B) {
			benchPost(b, post.src, func() {
				p.Reset()
				r.Render(p.Parse(post.src, fullSet))
			})
		})
	}
}

// BenchmarkPoolRender measures rendering each kind of post to a string.
func BenchmarkPoolRender(b *testing.B) {
	pool := NewRendererPool(Config{Handlers: HTMLHandlers()})
	for _, post := range benchPosts {
		b.Run(post.name, func(b *testing.B) {
			benchPost(b, post.src, func() {
				pool.Render(post.src, fullSet)
			})
		})
	}
}
