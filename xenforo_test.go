package bbcode

import (
	"strings"
	"testing"
)

type tcase struct{ name, in, want string }

func runCases(t *testing.T, p *Processor, cases []tcase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := p.RenderString(c.in)
			if got != c.want {
				t.Errorf("input:\n%s\ngot:\n%s\nwant:\n%s", c.in, got, c.want)
			}
			checkWellFormed(t, got)
		})
	}
}

const (
	link  = `class="link link--external" rel="nofollow ugc noopener" target="_blank"`
	mail  = `rel="nofollow ugc noopener" target="_blank"`
	codeT = `<div class="bbCodeBlock bbCodeBlock--code"><div class="bbCodeBlock-title">`
)

// Every example from xenforo-bbcode.md.
func TestXenForoDocExamples(t *testing.T) {
	runCases(t, XenForo(), []tcase{
		{"basic", "This is [B]bold[/B] text.\nThis is [I]italic[/I] text.\nThis is [U]underlined[/U] text.\nThis is [S]struck-through[/S] text.",
			"This is <b>bold</b> text.<br />\nThis is <i>italic</i> text.<br />\nThis is <u>underlined</u> text.<br />\nThis is <s>struck-through</s> text."},
		{"color/font/size", "This is [COLOR=red]red[/COLOR] and [COLOR=#0000cc]blue[/COLOR] text.\nThis is [FONT=Courier New]Courier New[/FONT] text.\nThis is [SIZE=1]small[/SIZE] and [SIZE=7]big[/SIZE] text.",
			`This is <span style="color: red">red</span> and <span style="color: #0000cc">blue</span> text.<br />` + "\n" +
				`This is <span style="font-family: 'Courier New'">Courier New</span> text.<br />` + "\n" +
				`This is <span style="font-size: 9px">small</span> and <span style="font-size: 26px">big</span> text.`},
		{"url/email", "[URL]https://www.example.com[/URL]\n[EMAIL]example@example.com[/EMAIL]",
			`<a href="https://www.example.com" ` + link + `>https://www.example.com</a><br />` + "\n" +
				`<a href="mailto:example@example.com" ` + mail + `>example@example.com</a>`},
		{"url/email option", "[URL=https://www.example.com]Go to example.com[/URL]\n[EMAIL=example@example.com]Email me[/EMAIL]",
			`<a href="https://www.example.com" ` + link + `>Go to example.com</a><br />` + "\n" +
				`<a href="mailto:example@example.com" ` + mail + `>Email me</a>`},
		{"user", "[USER=1]Username[/USER]", `<a href="/members/1/" class="username" data-user-id="1">Username</a>`},
		{"img", "[IMG]https://xenforo.com/community/styles/default/xenforo/xenforo-logo-og.png[/IMG]",
			`<img src="https://xenforo.com/community/styles/default/xenforo/xenforo-logo-og.png" class="bbImage" loading="lazy" alt="" />`},
		{"media", "[MEDIA=youtube]kQ0Eo1UccEE[/MEDIA]",
			`<div class="bbMediaWrapper"><iframe src="https://www.youtube-nocookie.com/embed/kQ0Eo1UccEE" loading="lazy" allowfullscreen></iframe></div>`},
		{"list", "[LIST]\n[*]Bullet 1\n[*]Bullet 2\n[/LIST]\n[LIST=1]\n[*]Entry 1\n[*]Entry 2\n[/LIST]",
			"<ul><li>Bullet 1</li><li>Bullet 2</li></ul><ol><li>Entry 1</li><li>Entry 2</li></ol>"},
		{"align", "[LEFT]Left-aligned[/LEFT]\n[CENTER]Center-aligned[/CENTER]\n[RIGHT]Right-aligned[/RIGHT]",
			`<div style="text-align: left">Left-aligned</div><div style="text-align: center">Center-aligned</div><div style="text-align: right">Right-aligned</div>`},
		{"quote", "[QUOTE]Quoted text[/QUOTE]\n[QUOTE=A person]Something they said[/QUOTE]",
			`<blockquote class="bbCodeBlock bbCodeBlock--quote"><div class="bbCodeBlock-content">Quoted text</div></blockquote>` +
				`<blockquote class="bbCodeBlock bbCodeBlock--quote"><div class="bbCodeBlock-title">A person said:</div><div class="bbCodeBlock-content">Something they said</div></blockquote>`},
		{"spoiler", "[SPOILER]Simple spoiler[/SPOILER]\n[SPOILER=Spoiler Title]Spoiler with a title[/SPOILER]",
			`<details class="bbCodeSpoiler"><summary>Spoiler</summary><div class="bbCodeSpoiler-content">Simple spoiler</div></details>` +
				`<details class="bbCodeSpoiler"><summary>Spoiler: Spoiler Title</summary><div class="bbCodeSpoiler-content">Spoiler with a title</div></details>`},
		{"ispoiler", "You have to click the following [ISPOILER]word[/ISPOILER] to see the content.",
			`You have to click the following <span class="bbCodeInlineSpoiler">word</span> to see the content.`},
		{"code", "General code:\n[CODE]General\ncode[/CODE]\n\nRich code:\n[CODE=rich][COLOR=red]Rich[/COLOR]\ncode[/CODE]\n\nPHP code:\n[CODE=php]echo $hello . ' world';[/CODE]\n\nJS code:\n[CODE=javascript]var hello = 'world';[/CODE]",
			"General code:" + codeT + "Code:</div><pre class=\"bbCodeCode\"><code>General\ncode</code></pre></div><br />\n" +
				"Rich code:" + codeT + "Rich (BB code):</div><pre class=\"bbCodeCode\"><code><span style=\"color: red\">Rich</span>\ncode</code></pre></div><br />\n" +
				"PHP code:" + codeT + "PHP:</div><pre class=\"bbCodeCode\"><code class=\"language-php\">echo $hello . &#039; world&#039;;</code></pre></div><br />\n" +
				"JS code:" + codeT + "JavaScript:</div><pre class=\"bbCodeCode\"><code class=\"language-javascript\">var hello = &#039;world&#039;;</code></pre></div>"},
		{"icode", "Inline code sections [ICODE]are a convenient way[/ICODE] of displaying code inline.\n\nRich formatting within inline code sections [ICODE=rich]is [COLOR=red]also[/COLOR] [U]supported[/U][/ICODE].",
			"Inline code sections <code class=\"bbCodeInline\">are a convenient way</code> of displaying code inline.<br />\n<br />\n" +
				"Rich formatting within inline code sections <code class=\"bbCodeInline\">is <span style=\"color: red\">also</span> <u>supported</u></code>."},
		{"indent", "Regular text\n[INDENT]Indented text[/INDENT]\n[INDENT=2]More indented[/INDENT]",
			`Regular text<div style="margin-left: 20px">Indented text</div><div style="margin-left: 40px">More indented</div>`},
		{"table", "[TABLE]\n[TR]\n[TH]Header 1[/TH]\n[TH]Header 2[/TH]\n[/TR]\n[TR]\n[TD]Content 1[/TD]\n[TD]Content 2[/TD]\n[/TR]\n[/TABLE]",
			`<div class="bbTable"><table><tr><th>Header 1</th><th>Header 2</th></tr><tr><td>Content 1</td><td>Content 2</td></tr></table></div>`},
		{"heading", "[HEADING=1]Major heading[/HEADING]\nText 1.\n\n[HEADING=2]Minor heading[/HEADING]\nText 2.\n\n[HEADING=3]Subheading[/HEADING]\nText 3.",
			"<h2 class=\"bbHeading\">Major heading</h2>Text 1.<br />\n<h3 class=\"bbHeading\">Minor heading</h3>Text 2.<br />\n<h4 class=\"bbHeading\">Subheading</h4>Text 3."},
		{"plain", "[PLAIN]This is not [B]bold[/B] text.[/PLAIN]", "This is not [B]bold[/B] text."},
		{"attach", "Thumbnail: [ATTACH]123[/ATTACH]\nFull size: [ATTACH=full]123[/ATTACH]",
			"Thumbnail: <a href=\"/attachments/123/\" class=\"bbAttachment\">View attachment 123</a><br />\n" +
				"Full size: <a href=\"/attachments/123/\" class=\"bbAttachment\">View attachment 123</a>"},
		{"gallery (no handler)", "[GALLERY=media, X]Gallery BB Code[/GALLERY]", "[GALLERY=media, X]Gallery BB Code[/GALLERY]"},
	})
}

// Malformed input renders the unmatched parts as text and never produces
// broken HTML.
func TestTolerance(t *testing.T) {
	runCases(t, XenForo(), []tcase{
		{"unclosed", "[b]unclosed", "[b]unclosed"},
		{"stray close", "text [/b] more", "text [/b] more"},
		{"unclosed inner", "[b]x [i]y[/b]", "<b>x [i]y</b>"},
		{"overlap", "[b]x[i]y[/b]z[/i]", "<b>x[i]y</b>z[/i]"},
		{"unknown tag", "[foo]bar[/foo]", "[foo]bar[/foo]"},
		{"broken brackets", "[ [b [/ [] [=x] [b=] a[", "[ [b [/ [] [=x] [b=] a["},
		{"option on simple tag", "[b=x]y[/b]", "[b=x]y[/b]"},
		{"unclosed code parses rest", "[code]x [b]y[/b]", "[code]x <b>y</b>"},
		{"code is verbatim", "[code][b]x[/b][/code]", codeT + "Code:</div><pre class=\"bbCodeCode\"><code>[b]x[/b]</code></pre></div>"},
		{"case insensitive", "[CoDe]x[/cOdE]", codeT + "Code:</div><pre class=\"bbCodeCode\"><code>x</code></pre></div>"},
		{"item outside list", "[*]item", "[*]item"},
		{"td outside table", "[td]x[/td]", "[td]x[/td]"},
		{"list stray content", "[list]intro\n[*]a[/list]", "<ul><li>intro</li><li>a</li></ul>"},
		{"list explicit item close", "[list][*]a[/*][*]b[/*][/list]", "<ul><li>a</li><li>b</li></ul>"},
		{"invalid list type", "[list=x][*]a[/list]", "[list=x][*]a[/list]"},
		{"unclosed list", "[list][*]a\n[*]b", "[list][*]a<br />\n[*]b"},
		{"nested list", "[list][*]a[list][*]b[/list][*]c[/list]", "<ul><li>a<ul><li>b</li></ul></li><li>c</li></ul>"},
		{"unclosed in list item", "[list][*]a[b]b[*]c[/list]", "<ul><li>a[b]b[*]c</li></ul>"},
		{"table stray", "[table]junk[tr][td]x[/td][/tr][/table]",
			`<div class="bbTable"><table><tr><td>junk</td></tr><tr><td>x</td></tr></table></div>`},
		{"table unclosed cells", "[table][tr][td]x[/table]",
			`<div class="bbTable"><table><tr><td>[tr][td]x</td></tr></table></div>`},
		{"nested links", "[url=http://a.com][url=http://b.com]x[/url][/url]",
			`<a href="http://a.com" ` + link + `>[url=http://b.com]x</a>[/url]`},
		{"quote with source", `[quote="Bob, post: 1, member: 2"]hi[/quote]`,
			`<blockquote class="bbCodeBlock bbCodeBlock--quote"><div class="bbCodeBlock-title">Bob said:</div><div class="bbCodeBlock-content">hi</div></blockquote>`},
		{"quoted option with bracket", `[spoiler="a]b"]x[/spoiler]`,
			`<details class="bbCodeSpoiler"><summary>Spoiler: a]b</summary><div class="bbCodeSpoiler-content">x</div></details>`},
		{"img attrs", `[img alt="a cat" width="100"]https://x.com/c.png[/img]`,
			`<img src="https://x.com/c.png" class="bbImage" loading="lazy" alt="a cat" style="width: 100px" />`},
		{"size px", "[size=12px]x[/size]", `<span style="font-size: 12px">x</span>`},
		{"size invalid", "[size=100]x[/size]", "[size=100]x[/size]"},
		{"indent invalid", "[indent=99]x[/indent]", "[indent=99]x[/indent]"},
		{"heading invalid", "[heading=4]x[/heading]", "[heading=4]x[/heading]"},
		{"user invalid", "[user=abc]x[/user]", "[user=abc]x[/user]"},
		{"media unknown site", "[media=nope]x[/media]", "[media=nope]x[/media]"},
		{"media bad id", `[media=youtube]a"b[/media]`, "[media=youtube]a&quot;b[/media]"},
		{"attach invalid", "[attach]abc[/attach]", "[attach]abc[/attach]"},
		{"url schemeless", "[url]example.com/x[/url]", `<a href="http://example.com/x" ` + link + `>example.com/x</a>`},
		{"url host:port", "[url=example.com:8080]x[/url]", `<a href="http://example.com:8080" ` + link + `>x</a>`},
		{"url relative", "[url=/foo?a=1&b=2]x[/url]", `<a href="/foo?a=1&amp;b=2" ` + link + `>x</a>`},
		{"crlf", "a\r\nb\rc", "a<br />\nb<br />\nc"},
		{"block eats one newline", "a\n\n[quote]\nq\n[/quote]\n\nb",
			"a<br />\n<blockquote class=\"bbCodeBlock bbCodeBlock--quote\"><div class=\"bbCodeBlock-content\">q</div></blockquote><br />\nb"},
		{"rejected block keeps newline", "a\n[heading=9]x[/heading]\nb", "a<br />\n[heading=9]x[/heading]<br />\nb"},
		{"icode newline", "[icode]a\nb[/icode]", "<code class=\"bbCodeInline\">a<br />\nb</code>"},
		{"plain unclosed", "[plain][b]x[/b]", "[plain]<b>x</b>"},
		{"code with lang chars", "[code=c++]x[/code]", codeT + "C++:</div><pre class=\"bbCodeCode\"><code class=\"language-c++\">x</code></pre></div>"},
		{"xf2 url unfurl", `[URL unfurl="true"]https://a.com/x[/URL]`, `<a href="https://a.com/x" ` + link + `>https://a.com/x</a>`},
		{"xf2 attach attrs", `[ATTACH type="full" alt="pic.png"]42[/ATTACH]`, `<a href="/attachments/42/" class="bbAttachment">View attachment 42</a>`},
		{"xf2 quoted url", `[URL='https://a.com/?q=[x]']y[/URL]`, `<a href="https://a.com/?q=[x]" ` + link + `>y</a>`},
		{"xf2 mention", `[USER=7]@Some Name[/USER]`, `<a href="/members/7/" class="username" data-user-id="7">@Some Name</a>`},
		{"youtube start", `[MEDIA=youtube]abc_-1:90[/MEDIA]`, `<div class="bbMediaWrapper"><iframe src="https://www.youtube-nocookie.com/embed/abc_-1?start=90" loading="lazy" allowfullscreen></iframe></div>`},
		{"code bad lang", `[code=a<b]x[/code]`, codeT + "Code:</div><pre class=\"bbCodeCode\"><code>x</code></pre></div>"},
	})
}

func TestSecurity(t *testing.T) {
	runCases(t, XenForo(), []tcase{
		{"html escaped", `<script>alert("x")</script> & '`, "&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt; &amp; &#039;"},
		{"js url option", "[url=javascript:alert(1)]x[/url]", "[url=javascript:alert(1)]x[/url]"},
		{"js url content", "[url]javascript:alert(1)[/url]", "[url]javascript:alert(1)[/url]"},
		{"js url mixed case", "[url=JaVaScRiPt:alert(1)]x[/url]", "[url=JaVaScRiPt:alert(1)]x[/url]"},
		{"data url img", "[img]data:text/html,x[/img]", "[img]data:text/html,x[/img]"},
		{"empty host", "[url=http:]x[/url] [url=https:/a]y[/url]", "[url=http:]x[/url] [url=https:/a]y[/url]"},
		{"js img", "[img]javascript:x[/img]", "[img]javascript:x[/img]"},
		{"url attr breakout", `[url="http://a.com/" onmouseover="x"]y[/url]`, `<a href="http://a.com/" ` + link + `>y</a>`},
		{"url quote in value", `[url=http://a.com/"onmouseover=x]y[/url]`, `<a href="http://a.com/&quot;onmouseover=x" ` + link + `>y</a>`},
		{"color css injection", "[color=red;background:url(x)]y[/color]", "[color=red;background:url(x)]y[/color]"},
		{"color expression", "[color=expression(alert(1))]y[/color]", "[color=expression(alert(1))]y[/color]"},
		{"color rgb ok", "[color=rgb(1, 2, 3)]y[/color]", `<span style="color: rgb(1, 2, 3)">y</span>`},
		{"font injection", "[font=a';x:y]z[/font]", "[font=a&#039;;x:y]z[/font]"},
		{"email injection", `[email]a@b.com" onclick="x[/email]`, `[email]a@b.com&quot; onclick=&quot;x[/email]`},
		{"img alt escape", `[img alt="<x>"]http://a.com/i.png[/img]`, `<img src="http://a.com/i.png" class="bbImage" loading="lazy" alt="&lt;x&gt;" />`},
	})
}

func TestDeepNesting(t *testing.T) {
	in := strings.Repeat("[b]", 10000) + "x" + strings.Repeat("[/b]", 10000)
	out := XenForo().RenderString(in)
	checkWellFormed(t, out)
	if n := strings.Count(out, "<b>"); n != DefaultMaxDepth {
		t.Fatalf("got %d <b> tags, want %d", n, DefaultMaxDepth)
	}
	in = strings.Repeat("[quote]", 10000)
	if out := XenForo().RenderString(in); out != in {
		t.Fatal("unclosed quotes should render as text")
	}
}

func TestCustomTag(t *testing.T) {
	tags := append(XenForoTags(XenForoOptions{}), TagDef{
		Name:  "mark",
		Open:  func(dst []byte, t TagInfo) ([]byte, bool) { return append(dst, "<mark>"...), !t.HasOption() },
		Close: func(dst []byte, _ TagInfo) []byte { return append(dst, "</mark>"...) },
	})
	p, err := New(tags, Options{})
	if err != nil {
		t.Fatal(err)
	}
	runCases(t, p, []tcase{{"mark", "[mark]x[/mark] [mark=1]y[/mark]", "<mark>x</mark> [mark=1]y[/mark]"}})

	if _, err := New([]TagDef{{Name: "b"}, {Name: "B"}}, Options{}); err == nil {
		t.Error("duplicate tag accepted")
	}
	if _, err := New([]TagDef{{Name: "x", Parents: []string{"nope"}}}, Options{}); err == nil {
		t.Error("unknown parent accepted")
	}
}

func TestGalleryHook(t *testing.T) {
	p := NewXenForo(XenForoOptions{Gallery: func(dst, opt, content []byte) ([]byte, bool) {
		kind, id, _ := strings.Cut(string(opt), ",")
		id = strings.TrimSpace(id)
		if kind != "media" || !allDigits([]byte(id)) {
			return dst, false
		}
		return append(dst, `<a href="/media/`+id+`/">gallery</a>`...), true
	}})
	runCases(t, p, []tcase{
		{"valid", "[GALLERY=media, 5]x[/GALLERY]", `<a href="/media/5/">gallery</a>`},
		{"invalid", "[GALLERY=media, X]x[/GALLERY]", "[GALLERY=media, X]x[/GALLERY]"},
	})
}

// Rendering the same document twice, and rendering many documents into one
// arena, gives the same output as rendering each on its own.
func TestArenaReuse(t *testing.T) {
	p := XenForo()
	inputs := []string{"[b]a[/b]", "[list][*]x[*]y[/list]", "[code]z[/code]", "[quote=Q]q[/quote]", "plain"}
	var a Arena
	var docs []Document
	for _, in := range inputs {
		docs = append(docs, p.Parse(&a, []byte(in)))
	}
	for i, d := range docs {
		want := p.RenderString(inputs[i])
		if got := string(d.AppendHTML(nil)); got != want {
			t.Errorf("doc %d: got %q want %q", i, got, want)
		}
		if got := string(d.AppendHTML(nil)); got != want {
			t.Errorf("doc %d (second render): got %q want %q", i, got, want)
		}
	}
	a.Reset()
	for round := 0; round < 3; round++ {
		var outs [][]byte
		for _, in := range inputs {
			outs = append(outs, a.RenderString(p, in))
		}
		for i, o := range outs {
			if want := p.RenderString(inputs[i]); string(o) != want {
				t.Errorf("round %d doc %d: got %q want %q", round, i, o, want)
			}
		}
		a.Reset()
	}
}

func TestZeroAllocs(t *testing.T) {
	p := XenForo()
	for name, src := range map[string]string{"sample": samplePost, "plain": plainPost, "malformed": malformedPost} {
		in := []byte(src)
		var a Arena
		a.Render(p, in) // warm up
		a.Reset()
		allocs := testing.AllocsPerRun(100, func() {
			a.Render(p, in)
			a.Reset()
		})
		if allocs != 0 {
			t.Errorf("%s: %v allocs per render, want 0", name, allocs)
		}
		buf := make([]byte, 0, 16384)
		p.AppendHTML(buf, in)
		allocs = testing.AllocsPerRun(100, func() { p.AppendHTML(buf[:0], in) })
		if allocs != 0 {
			t.Errorf("%s: %v allocs per AppendHTML, want 0", name, allocs)
		}
	}
}
