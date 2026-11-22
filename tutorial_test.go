package bbcode_test

// This file contains the code from docs/custom-processor.md, so that the
// tutorial stays correct. Keep the two in sync.

import (
	"bytes"
	"testing"

	bbcode "pkg.termer.net/fast-bbcode"
)

// --- Step 1: the smallest processor ---

func step1() *bbcode.Processor {
	p, err := bbcode.New([]bbcode.TagDef{
		{
			Name: "b",
			Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
				return append(dst, "<strong>"...), true
			},
			Close: func(dst []byte, t bbcode.TagInfo) []byte {
				return append(dst, "</strong>"...)
			},
		},
	}, bbcode.Options{})
	if err != nil {
		panic(err)
	}
	return p
}

// --- Helpers used from step 2 on ---

func openTag(html string) bbcode.OpenFunc {
	return func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		if t.HasOption() {
			return dst, false // [b=x] is not valid
		}
		return append(dst, html...), true
	}
}

func closeTag(html string) bbcode.CloseFunc {
	return func(dst []byte, t bbcode.TagInfo) []byte {
		return append(dst, html...)
	}
}

// --- Step 2: options and rejection ---

func validColor(c []byte) bool {
	if len(c) == 0 || len(c) > 20 {
		return false
	}
	for _, x := range c {
		if !(x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z') {
			return false
		}
	}
	return true
}

var colorTag = bbcode.TagDef{
	Name: "color",
	Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		c := t.Option()
		if !validColor(c) {
			return dst, false
		}
		dst = append(dst, `<span style="color: `...)
		dst = append(dst, c...) // safe: validColor allows only letters
		return append(dst, `">`...), true
	},
	Close: closeTag("</span>"),
}

// --- Step 3: raw content ---

var avatarTag = bbcode.TagDef{
	Name:    "avatar",
	Content: bbcode.ContentRaw,
	Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		name := bytes.TrimSpace(t.Content())
		if len(name) == 0 || len(name) > 32 {
			return dst, false
		}
		for _, c := range name {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
				return dst, false
			}
		}
		dst = append(dst, `<img class="avatar" src="/avatars/`...)
		dst = append(dst, name...)
		dst = append(dst, `.png" alt="`...)
		dst = bbcode.AppendAttr(dst, name)
		return append(dst, `" />`...), true
	},
}

// --- Step 4: verbatim content and block tags ---

var codeTag = bbcode.TagDef{
	Name:         "code",
	Block:        true,
	Preformatted: true,
	Content:      bbcode.ContentVerbatim,
	Open:         openTag("<pre><code>"),
	Close:        closeTag("</code></pre>"),
}

var quoteTag = bbcode.TagDef{
	Name:  "quote",
	Block: true,
	Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		dst = append(dst, "<blockquote>"...)
		if who := t.Option(); len(who) > 0 {
			dst = append(dst, "<cite>"...)
			dst = bbcode.AppendEscaped(dst, who, false)
			dst = append(dst, "</cite>"...)
		}
		return dst, true
	},
	Close: closeTag("</blockquote>"),
}

// --- Step 5: containers, items and parents ---

var listTag = bbcode.TagDef{
	Name:       "list",
	Block:      true,
	Container:  true,
	StrayOpen:  "<li>",
	StrayClose: "</li>",
	Open:       openTag("<ul>"),
	Close:      closeTag("</ul>"),
}

var itemTag = bbcode.TagDef{
	Name:      "*",
	Block:     true,
	AutoClose: true,
	Parents:   []string{"list"},
	Open:      openTag("<li>"),
	Close:     closeTag("</li>"),
}

// --- Step 6: links: ContentFunc, NotInside and attributes ---

func appendSafeURL(dst, u []byte) ([]byte, bool) {
	if !bytes.HasPrefix(u, []byte("https://")) && !bytes.HasPrefix(u, []byte("http://")) {
		return dst, false
	}
	for _, c := range u {
		if c <= ' ' || c == 0x7f {
			return dst, false
		}
	}
	return bbcode.AppendAttr(dst, u), true
}

var urlTag = bbcode.TagDef{
	Name:      "url",
	NotInside: []string{"url"},
	ContentFunc: func(option []byte) bbcode.ContentMode {
		if option == nil {
			return bbcode.ContentRaw // [url]https://...[/url]
		}
		return bbcode.ContentParse // [url=https://...]text[/url]
	},
	Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		href := t.Option()
		if href == nil {
			href = bytes.TrimSpace(t.Content())
		}
		dst = append(dst, `<a href="`...)
		dst, ok := appendSafeURL(dst, href)
		if !ok {
			return dst, false
		}
		dst = append(dst, '"')
		if v, ok := t.Attr("title"); ok {
			dst = append(dst, ` title="`...)
			dst = bbcode.AppendAttr(dst, v)
			dst = append(dst, '"')
		}
		dst = append(dst, ` rel="nofollow">`...)
		if t.Option() == nil {
			dst = bbcode.AppendEscaped(dst, href, false)
		}
		return dst, true
	},
	Close: closeTag("</a>"),
}

// --- Putting it together ---

func forumTags() []bbcode.TagDef {
	return []bbcode.TagDef{
		{Name: "b", Open: openTag("<strong>"), Close: closeTag("</strong>")},
		{Name: "i", Open: openTag("<em>"), Close: closeTag("</em>")},
		colorTag,
		avatarTag,
		codeTag,
		quoteTag,
		listTag,
		itemTag,
		urlTag,
	}
}

func newForum() *bbcode.Processor {
	p, err := bbcode.New(forumTags(), bbcode.Options{MaxDepth: 20})
	if err != nil {
		panic(err)
	}
	return p
}

// --- Step 8: extending the XenForo set ---

func extendedXenForo() *bbcode.Processor {
	tags := bbcode.XenForoTags(bbcode.XenForoOptions{
		UserURL: func(dst, id []byte) []byte {
			dst = append(dst, "/u/"...)
			return append(dst, id...)
		},
		ExtraTags: []bbcode.TagDef{
			{Name: "mark", Open: openTag("<mark>"), Close: closeTag("</mark>")},
		},
	})
	for i := range tags {
		if tags[i].Name == "b" {
			tags[i].Open = openTag("<strong>")
			tags[i].Close = closeTag("</strong>")
		}
	}
	p, err := bbcode.New(tags, bbcode.Options{})
	if err != nil {
		panic(err)
	}
	return p
}

func TestTutorial(t *testing.T) {
	check := func(p *bbcode.Processor, in, want string) {
		t.Helper()
		if got := p.RenderString(in); got != want {
			t.Errorf("input %q\n got: %s\nwant: %s", in, got, want)
		}
	}
	s1 := step1()
	check(s1, "Hello [b]world[/b]!", "Hello <strong>world</strong>!")
	check(s1, "[B]case[/B] [b]unclosed", "<strong>case</strong> [b]unclosed")
	check(s1, "<script> [i]x[/i]", "&lt;script&gt; [i]x[/i]")

	p := newForum()
	check(p, "[color=red]hi[/color] [color=red;x:y]no[/color]",
		`<span style="color: red">hi</span> [color=red;x:y]no[/color]`)
	check(p, "[b=1]x[/b]", "[b=1]x[/b]")
	check(p, "[avatar]alice_99[/avatar] [avatar]../etc[/avatar]",
		`<img class="avatar" src="/avatars/alice_99.png" alt="alice_99" /> [avatar]../etc[/avatar]`)
	check(p, "See:\n[code]\n[b]not bold[/b] <tag>\n[/code]\nDone.",
		"See:<pre><code>[b]not bold[/b] &lt;tag&gt;</code></pre>Done.")
	check(p, "[code]never closed [b]bold[/b]", "[code]never closed <strong>bold</strong>")
	check(p, "[quote=Ann <3]\nHi\n[/quote]\n\nReply",
		"<blockquote><cite>Ann &lt;3</cite>Hi</blockquote><br />\nReply")
	check(p, "[list]\n[*]One\n[*]Two [b]bold[/b]\n[/list]",
		"<ul><li>One</li><li>Two <strong>bold</strong></li></ul>")
	check(p, "[list]intro[*]item[/list]", "<ul><li>intro</li><li>item</li></ul>")
	check(p, "[*]not in a list", "[*]not in a list")
	check(p, "[url]https://example.com[/url]",
		`<a href="https://example.com" rel="nofollow">https://example.com</a>`)
	check(p, `[url="https://example.com" title="Example site"][b]text[/b][/url]`,
		`<a href="https://example.com" title="Example site" rel="nofollow"><strong>text</strong></a>`)
	// an unquoted option runs to ']', so the title becomes part of the URL
	check(p, `[url=https://example.com title="x"]text[/url]`,
		`[url=https://example.com title=&quot;x&quot;]text[/url]`)
	check(p, "[url=javascript:alert(1)]x[/url]", "[url=javascript:alert(1)]x[/url]")
	check(p, "[url=https://a.com][url=https://b.com]x[/url][/url]",
		`<a href="https://a.com" rel="nofollow">[url=https://b.com]x</a>[/url]`)

	x := extendedXenForo()
	check(x, "[B]x[/B] [MARK]y[/MARK] [USER=5]Sam[/USER]",
		`<strong>x</strong> <mark>y</mark> <a href="/u/5" class="username" data-user-id="5">Sam</a>`)

	// Step 7: inspecting before rendering
	var a bbcode.Arena
	doc := p.Parse(&a, []byte("[url=https://a.com]a[/url] [url=ftp://b]b[/url] [code][url]https://c.com[/url][/code]"))
	var links []string
	for n := range doc.Tags("url") {
		links = append(links, string(n.Option()))
	}
	if len(links) != 1 || links[0] != "https://a.com" {
		t.Errorf("links = %q", links)
	}

	// Step 9: zero allocations
	in := []byte("[quote=Ann][b]hi[/b] [url=https://x.com]x[/url][/quote][list][*]a[*]b[/list]")
	a.Reset()
	a.Render(p, in)
	a.Reset()
	if n := testing.AllocsPerRun(100, func() { a.Render(p, in); a.Reset() }); n != 0 {
		t.Errorf("%v allocs per render", n)
	}

	if _, err := bbcode.New([]bbcode.TagDef{{Name: "*", Parents: []string{"lst"}}}, bbcode.Options{}); err == nil {
		t.Error("expected error for unknown parent")
	}
}
