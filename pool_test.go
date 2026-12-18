package bbcode

import (
	"fmt"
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

// A second Release must not put the same thing in the pool twice, or two callers could end up sharing it.
func TestReleaseTwice(t *testing.T) {
	var parsers ParserPool
	p := parsers.Lease()
	p.Release()
	p.Release()
	if parsers.Lease() == parsers.Lease() {
		t.Error("parser leased twice")
	}

	renderers := NewRendererPoolData(ConfigData[pageData]{Handlers: postHTML})
	r := renderers.Lease()
	r.Release()
	r.Release()
	if renderers.Lease() == renderers.Lease() {
		t.Error("renderer leased twice")
	}
}

func TestReleaseUnpooled(t *testing.T) {
	p := NewParser()
	d := p.Parse("[b]x[/b]", fullSet)
	p.Release()
	if got, want := dump(d.Children()), `b("x")`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	NewRendererData(ConfigData[pageData]{Handlers: postHTML}).Release()
}

func TestReleaseAfterPanic(t *testing.T) {
	renderers := NewRendererPoolData(ConfigData[pageData]{
		Handlers: postHTML.With("i", func(*WriterData[pageData], Node) {
			panic("oops")
		}),
	})
	p := NewParser()
	r := renderers.Lease()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		defer r.Release()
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
