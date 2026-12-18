package bbcode

import (
	"html"
	"slices"
	"strings"
	"testing"
)

type pageData struct {
	users map[string]string
	proxy bool
}

func renderUser(w *Writer[pageData], n Node) {
	id, _ := n.Option()
	name, ok := w.Data.users[id]
	if !ok || w.IsInside(URL) {
		w.Text(n.Content())
		return
	}
	w.Raw(`<a href="/users/`)
	w.Attr(id)
	w.Raw(`">@`)
	w.Text(name)
	w.Raw(`</a>`)
}

// rewriteImage allows our own images, and proxies others or turns them down.
func rewriteImage(w *Writer[pageData], u ParsedURL) (string, bool) {
	if u.Host == "cdn.example.com" {
		return u.String(), true
	}
	return "/proxy?u=" + u.String(), w.Data.proxy
}

var (
	postHTML = HTMLHandlers[pageData]().
			With(User, renderUser).
			With(Image, ImageHandler(rewriteImage))
	testData = pageData{users: map[string]string{"42": `al<ice>`}}
)

func render(c Config[pageData], src string, data pageData) string {
	return string(NewRenderer(c).Append(nil, NewParser().Parse(src, fullSet), data))
}

func TestHTML(t *testing.T) {
	const rel = ` rel="nofollow ugc"`
	const hide = `<label class="bbcode-spoiler"><input type="radio" aria-label="Show spoiler"><span><span>`
	const unhide = `</span></span></label>`
	for _, tt := range []struct{ name, src, want string }{
		{"empty", "", ""},
		{"escaping", `<a href="x">&'`, `&lt;a href=&#34;x&#34;&gt;&amp;&#39;`},
		{"inline", "[b]a[i]b[/i][/b][u]c[/u][s]d[/s]", "<strong>a<em>b</em></strong><u>c</u><s>d</s>"},
		{"no handler", "[media=x]<id>[/media]", "&lt;id&gt;"},

		{"dangling", "hello [b]", "hello [b]"},
		{"dangling blank", "hello [b] \n", "hello [b] "},
		{"dangling nested", "[b]x[i]", "<strong>x[i]</strong>"},
		{"unclosed", "hello [b]world", "hello <strong>world</strong>"},
		{"unclosed raw", "[img]a.png", "[img]a.png"},
		{"empty but closed", "a[b][/b]", "a<strong></strong>"},

		{"line breaks", "a\nb\r\nc\n\nd", "a<br>b<br>c<br><br>d"},
		{"outer line breaks", "\n\na\n\n", "a"},
		{"breaks around tags", "a\n[b]b\n[/b]c", "a<br><strong>b<br></strong>c"},
		{"breaks around blocks", "a\n[center]\nb\n[/center]\nc", `a<div style="text-align:center">b</div>c`},
		{"blank line after block", "[center]a[/center]\n\nb", `<div style="text-align:center">a</div><br>b`},
		{"break after image", "[center]a[/center][img]https://cdn.example.com/a[/img]\nb",
			`<div style="text-align:center">a</div><img src="https://cdn.example.com/a" alt="" loading="lazy"><br>b`},

		{"color", "[color=red]a[/color][color=#00c]b[/color][color=rgb(1, 2, 3)]c[/color]",
			`<span style="color:red">a</span><span style="color:#00c">b</span><span style="color:rgb(1, 2, 3)">c</span>`},
		{"bad color", "[color=red;top:0]a[/color][color=url(x)]b[/color][color=#12]c[/color][color=#00g]d[/color][color]e[/color]",
			"abcde"},
		{"font", "[font=Courier New]a[/font][font=x;y]b[/font][font='a\"b']c[/font]",
			`<span style="font-family:Courier New">a</span>bc`},
		{"size", "[size=1]a[/size][size=7]b[/size][size=20px]c[/size][size=99px]d[/size][size=8]e[/size]",
			`<span style="font-size:9px">a</span><span style="font-size:26px">b</span><span style="font-size:20px">c</span>de`},

		{"url", "[url]https://a.b/?c&d[/url]", `<a href="https://a.b/?c&amp;d"` + rel + `>https://a.b/?c&amp;d</a>`},
		{"url option", "[url=http://a.b][b]x[/b][/url]", `<a href="http://a.b"` + rel + `><strong>x</strong></a>`},
		{"url unsafe", "[url=javascript:alert(1)]x[/url][url]data:x[/url]", "xdata:x"},
		{"url without scheme", "[url]www.a.com[/url][url=a.com/b?c&d]x[/url]",
			`<a href="https://www.a.com"` + rel + `>www.a.com</a><a href="https://a.com/b?c&amp;d"` + rel + `>x</a>`},
		{"url not a domain", "[url]hello[/url]", "hello"},
		{"url quote", `[url='http://a.b/"onclick=x']x[/url]`, `<a href="http://a.b/&#34;onclick=x"` + rel + `>x</a>`},
		{"url nested", "[url=http://a.b]x[url=http://c.d]y[/url][email=a@b.c]z[/email][user=42]u[/user][/url]",
			`<a href="http://a.b"` + rel + `>xyzu</a>`},
		{"email", "[email]a@b.c[/email][email=a@b.c?cc=x]y[/email]", `<a href="mailto:a@b.c">a@b.c</a>y`},
		{"user", "[user=42]bob[/user][user=7]<gone>[/user]", `<a href="/users/42">@al&lt;ice&gt;</a>&lt;gone&gt;`},
		{"foreign image", "[img]https://evil.com/a.png[/img]", "https://evil.com/a.png"},

		{"list", "[list]\n[*]a\n[*]b\n[/list]\n[list=1][*]c[/list][list=a][/list]",
			`<ul><li>a</li><li>b</li></ul><ol><li>c</li></ol><ol type="a"></ol>`},
		{"quote", "[quote]a[/quote][quote=<Bob>]b[/quote]",
			"<blockquote><div>a</div></blockquote><blockquote><cite>&lt;Bob&gt; said:</cite><div>b</div></blockquote>"},
		{"spoiler", "[spoiler=T]a[/spoiler][ispoiler]b[/ispoiler]",
			`<details><summary>Spoiler: T</summary><div>a</div></details>` + hide + `b` + unhide},
		{"nested inline spoilers", "[ispoiler]a[b][ispoiler]b[/ispoiler][/b][/ispoiler]",
			hide + "a<strong>b</strong>" + unhide},
		{"link in spoiler", "[ispoiler][url]http://a.b[/url][/ispoiler]",
			hide + `<a href="http://a.b"` + rel + `>http://a.b</a>` + unhide},
		{"spoiler in link", "[url=http://a.b]a[b][ispoiler]b[/ispoiler][/b][/url]",
			"a<strong>" + hide + "b" + unhide + "</strong>"},
		{"spoiler in email", "[email=a@b.c][ispoiler]b[/ispoiler][/email]", hide + "b" + unhide},
		{"code", "[code=php]\n  <a>\n\nb\n[/code]\n[code=\"x y\"]c[/code]",
			"<pre><code class=\"language-php\">  &lt;a&gt;\n\nb</code></pre><pre><code>c</code></pre>"},
		{"rich code", "[code=rich][b]a[/b]\nb[/code]", "<pre><code><strong>a</strong><br>b</code></pre>"},
		{"icode", "[icode][b][/icode]", "<code>[b]</code>"},
		{"plain", "[plain][b]x[/b][/plain]", "[b]x[/b]"},
		{"indent", "[indent]a[/indent][indent=2]b[/indent]",
			`<div style="margin-left:20px">a</div><div style="margin-left:40px">b</div>`},
		{"heading", "[heading=1]a[heading=2]b[/heading][/heading]\nc[heading=9]d[/heading]", "<h2>ab</h2>cd"},

		{"table", "[table]\n[tr]\n[th]a[/th]\n[td]b\nc[/td]\n[/tr]\n[/table]\nx",
			"<table><tr><th>a</th><td>b<br>c</td></tr></table>x"},
		{"bad table", "[td]a[/td][tr][td]b[/td][/tr][table]c[b]d[/b][td]e[/td][tr]f[tr][td]g[/td][/tr][/tr][tr][/table]",
			"ab<table><tr></tr></table>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(Config[pageData]{Handlers: postHTML}, tt.src, testData); got != tt.want {
				t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.want)
			}
		})
	}
}

func TestImageProxy(t *testing.T) {
	data := pageData{proxy: true}
	got := render(Config[pageData]{Handlers: postHTML}, "[img]https://x.y/a&b[/img]", data)
	if want := `<img src="/proxy?u=https://x.y/a&amp;b" alt="" loading="lazy">`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPlainText(t *testing.T) {
	plain := PlainTextHandlers[pageData]()
	for _, tt := range []struct{ name, src, multi, single string }{
		{"formatting", "a [b]b[/b] [color=red]c[/color]", "a b c", "a b c"},
		{"not escaped", "<a> & 'b'", "<a> & 'b'", "<a> & 'b'"},
		{"line breaks", "\na\n\nb  c\r\nd\t\n", "a\n\nb  c\nd\t", "a b c d"},
		{"omitted", "a [img]http://x[/img] b[media=x]1[/media][attach]2[/attach]", "a  b", "a b"},
		{"links", "[url=http://x]a[/url] [url]http://y[/url] [user=42]bob[/user]", "a http://y bob", "a http://y bob"},
		{"spoilers", "a[spoiler=T]x[/spoiler]b [ispoiler]y[/ispoiler]",
			"a\n[spoiler]\nb [spoiler]", "a [spoiler] b [spoiler]"},
		{"list", "x[list][*]a[*]b[/list]y", "x\na\nb\ny", "x a b y"},
		{"list lines", "x\n\n[list]\n[*]a\n[*]b\n[/list]\n\ny", "x\n\na\nb\n\ny", "x a b y"},
		{"quote", "[quote=Bob]a[/quote]\nb", "a\nb", "a b"},
		{"code", "[code]a\n  b[/code]", "a\n  b", "a b"},
		{"table", "[table][tr][td]a[/td][td]b[/td][/tr][/table]", "a\nb", "a b"},
		{"dangling", "a [b]", "a [b]", "a [b]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := render(Config[pageData]{Handlers: plain}, tt.src, testData); got != tt.multi {
				t.Errorf("%q\n got %q\nwant %q", tt.src, got, tt.multi)
			}
			if got := render(Config[pageData]{Handlers: plain, LineBreak: " "}, tt.src, testData); got != tt.single {
				t.Errorf("single line: %q\n got %q\nwant %q", tt.src, got, tt.single)
			}
		})
	}
	noQuotes := Config[pageData]{Handlers: plain.With(Quote, Omit)}
	if got := render(noQuotes, "[quote]a[/quote]b", testData); got != "b" {
		t.Errorf("without quotes: %q", got)
	}
}

func TestMaxLen(t *testing.T) {
	plain := Config[pageData]{Handlers: PlainTextHandlers[pageData](), LineBreak: " "}
	html := Config[pageData]{Handlers: postHTML}
	for _, tt := range []struct {
		c         Config[pageData]
		src       string
		max       int
		want      string
		truncated bool
	}{
		{plain, "hello world", 11, "hello world", false},
		{plain, "hello world  ", 11, "hello world", false},
		{plain, "hello world", 10, "hello worl", true},
		// No trailing space.
		{plain, "hello world", 6, "hello", true},
		{plain, "日本語", 2, "日本", true},
		{plain, "[b]ab[/b][i]cd[/i]", 3, "abc", true},
		{html, "[b]a<b[i]cd[/i]e[/b]f", 4, "<strong>a&lt;b<em>c</em></strong>", true},
		{html, "[url=https://example.com/]abc[/url]", 1,
			`<a href="https://example.com/" rel="nofollow ugc">a</a>`, true},
		{html, "[list][*]ab[*]cd[/list]x", 2, "<ul><li>ab</li><li></li></ul>", true},
		{html, "[table][tr][td]ab[/td][td]c[/td][/tr][/table]", 1, "<table><tr><td>a</td></tr></table>", true},
	} {
		tt.c.MaxLen = tt.max
		r := NewRenderer(tt.c)
		got := string(r.Append(nil, NewParser().Parse(tt.src, fullSet), testData))
		if got != tt.want || r.IsTruncated() != tt.truncated {
			t.Errorf("%q to %d\n got %q, %v\nwant %q, %v", tt.src, tt.max, got, r.IsTruncated(), tt.want, tt.truncated)
		}
	}
}

func TestHandlers(t *testing.T) {
	set, err := fullSet.With(Tag{Name: "dice"})
	if err != nil {
		t.Fatal(err)
	}
	base := HTMLHandlers[pageData]()
	h := base.With("DICE", Wrap[pageData]("<dice>", "</dice>")).With(Bold, nil)
	doc := NewParser().Parse("[dice]6[/dice][b]x[/b]", set)
	r := NewRenderer(Config[pageData]{Handlers: h})
	if got, want := string(r.Append([]byte("> "), doc, testData)), "> <dice>6</dice>x"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The same renderer with another set, whose slots differ.
	doc = NewParser().Parse("[i]x[/i]", basicSet)
	if got, want := string(r.Append(nil, doc, testData)), "<em>x</em>"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if _, ok := base.byName["dice"]; ok || base.byName[Bold] == nil {
		t.Error("With modified the original handlers")
	}
}

func TestAsWritten(t *testing.T) {
	h := func(w *Writer[pageData], n Node) { w.AsWritten(n) }
	for _, tt := range []struct{ src, html, plain string }{
		{`[url="<x>"]a[b]b[/b][/URL]c`, `[url=&#34;&lt;x&gt;&#34;]a<strong>b</strong>[/URL]c`, `[url="<x>"]ab[/URL]c`},
		{"[url=x]a", "[url=x]a", "[url=x]a"},
		{"[url]a[b]b[/b][/url]", "[url]a[b]b[/b][/url]", "[url]a[b]b[/b][/url]"},
	} {
		html := Config[pageData]{Handlers: HTMLHandlers[pageData]().With(URL, h)}
		if got := render(html, tt.src, testData); got != tt.html {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.html)
		}
		plain := Config[pageData]{Handlers: PlainTextHandlers[pageData]().With(URL, h)}
		if got := render(plain, tt.src, testData); got != tt.plain {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.plain)
		}
	}
}

// Every byte value at every position, next to ordinary and special bytes.
func TestEscape(t *testing.T) {
	for length := range 5 {
		for pos := range length {
			for c := range 256 {
				b := []byte(strings.Repeat("x", length))
				b[pos] = byte(c)
				for _, next := range []byte("x<\x00\xff") {
					if pos+1 < length {
						b[pos+1] = next
					}
					want := html.EscapeString(string(b))
					if got := string(appendEscaped(nil, string(b))); got != want {
						t.Fatalf("escape(%q) = %q, want %q", b, got, want)
					}
				}
			}
		}
	}
}

func TestCSS(t *testing.T) {
	// Inline spoilers don't hide anything unless the stylesheet matches the handler's class.
	html := render(Config[pageData]{Handlers: postHTML}, "[ispoiler]x[/ispoiler]", testData)
	if class := "bbcode-spoiler"; !strings.Contains(html, `class="`+class+`"`) ||
		!strings.Contains(CSS, "."+class+" ") {
		t.Errorf("class %q is missing from the CSS or from %s", class, html)
	}
}

func TestParseURL(t *testing.T) {
	for src, host := range map[string]string{
		"https://example.com":             "example.com",
		" HTTP://EXAMPLE.com:80/a?b#c ":   "example.com",
		"https://example.com?@evil.com":   "example.com",
		"https://example.com/a b":         "example.com",
		"https://bücher.example/":         "bücher.example",
		"https://example.com.evil.com/":   "example.com.evil.com",
		"mailto:a@b.c":                    "",
		"https://example.com/javascript:": "example.com",
	} {
		u, ok := ParseURL(src)
		if !ok || u.Host != host || u.String() != strings.TrimSpace(src) {
			t.Errorf("ParseURL(%q) = %+v, %v", src, u, ok)
		}
	}
	for _, src := range []string{
		"", "example.com", "/path", "//evil.com", "https:", "https:evil.com", "https:/evil.com", "https:///evil.com",
		"https://good.com@evil.com", "https://good.com:x@evil.com", `https://good.com\@evil.com`, `https:\\evil.com`,
		"https://good.com%2eevil.com", "https://good.com:80a", "https://a b.com", "https://[::1]/", "https://:80",
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", "java\nscript:alert(1)", "data:text/html,x", "vbscript:x",
		"\x01javascript:x",
		" javascript:x", "ht\ttps://a.b", "https://a.b/\x00", "mailto:",
	} {
		if u, ok := ParseURL(src); ok {
			t.Errorf("ParseURL(%q) accepted with host %q", src, u.Host)
		}
	}
}

func TestParseLink(t *testing.T) {
	for src, want := range map[string]string{
		"www.example.com":           "https://www.example.com",
		" example.com:8080/a:b?c#d": "https://example.com:8080/a:b?c#d",
		"example.com?u=http://x":    "https://example.com?u=http://x",
		"bücher.example":            "https://bücher.example",
		"http://example.com":        "http://example.com",
		"HTTPS://example.com":       "HTTPS://example.com",
		"mailto:a@b.com":            "mailto:a@b.com",
	} {
		if u, ok := ParseLink(src); !ok || u.String() != want {
			t.Errorf("ParseLink(%q) = %q, %v, want %q", src, u, ok, want)
		}
	}
	for _, src := range []string{
		"", "hello", "1.5", "wait...", ".com", "example.", "a.b", "some words. Here", "/path.html", "//evil.com",
		"a..com",
		"javascript:alert(1)", "javascript:1", "java.script:alert(1)", "x.com:alert(1)", "data:text/html,a.com",
		"javascript:x//a.com",
		"good.com@evil.com", "good.com:80@evil.com", `good.com\@evil.com`, "good.com%2eevil.com", "example.com:",
		"https:evil.com",
		"java\nscript.com:1", "ftp://example.com", "bob@example.com",
	} {
		if u, ok := ParseLink(src); ok {
			t.Errorf("ParseLink(%q) accepted as %q", src, u)
		}
	}
}

func TestRenderNoAllocsWhenWarm(t *testing.T) {
	p := NewParser()
	var buf []byte
	for name, c := range map[string]Config[pageData]{
		"html":    {Handlers: postHTML},
		"preview": {Handlers: PlainTextHandlers[pageData](), LineBreak: " ", MaxLen: 140},
	} {
		r := NewRenderer(c)
		if n := testing.AllocsPerRun(100, func() {
			buf = r.Append(buf[:0], p.Parse(benchSrc, fullSet), testData)
			p.Reset()
		}); n != 0 {
			t.Errorf("%s: %v allocs, want 0", name, n)
		}
	}
}

func FuzzRender(f *testing.F) {
	for _, s := range []string{benchSrc, "[b][i]x[/b][/i]\r\n\n[b]", "[table]x[tr][td]y[/td]",
		"[spoiler=a][list][*]a\n[*]"} {
		f.Add(s, 10)
	}
	p := NewParser()
	plain := PlainTextHandlers[pageData]()
	f.Fuzz(func(t *testing.T, src string, maxLen int) {
		defer p.Reset()
		doc := p.Parse(src, fullSet)
		out := func(c Config[pageData]) string {
			return string(NewRenderer(c).Append(nil, doc, testData))
		}
		checkHTML(t, out(Config[pageData]{Handlers: postHTML}))
		checkHTML(t, out(Config[pageData]{Handlers: postHTML, LineBreak: " ", MaxLen: maxLen}))
		if line := out(Config[pageData]{Handlers: plain, LineBreak: " "}); strings.ContainsAny(line, "\n\t") ||
			strings.Contains(line, "  ") || strings.Trim(line, " ") != line {
			t.Fatalf("not a tidy single line: %q", line)
		}
		if maxLen > 0 {
			if n := len([]rune(out(Config[pageData]{Handlers: plain, MaxLen: maxLen}))); n > maxLen {
				t.Fatalf("%d characters, want at most %d", n, maxLen)
			}
		}
	})
}

// checkHTML verifies that every tag in the output is one we meant to write, and that they are all closed in the right
// order.
func checkHTML(t *testing.T, html string) {
	t.Helper()
	var open []string
	rest := html
	for {
		_, after, ok := strings.Cut(rest, "<")
		if !ok {
			break
		}
		tag, after, ok := strings.Cut(after, ">")
		if !ok || strings.Contains(tag, "<") {
			t.Fatalf("broken tag %q in %q", tag, html)
		}
		rest = after
		name, attrs, _ := strings.Cut(tag, " ")
		if name, ok := strings.CutPrefix(tag, "/"); ok {
			if len(open) == 0 || open[len(open)-1] != name {
				t.Fatalf("misplaced </%s> in %q", name, html)
			}
			open = open[:len(open)-1]
			continue
		}
		if !strings.Contains(" a blockquote br cite code details div em h2 h3 h4 img input label li ol pre s span strong summary table td th tr u ul ",
			" "+name+" ") {
			t.Fatalf("unexpected tag %q in %q", name, html)
		}
		if strings.Count(attrs, `"`)%2 != 0 {
			t.Fatalf("unbalanced quotes in %q", tag)
		}
		if name != "br" && name != "img" && name != "input" {
			open = append(open, name)
		}
	}
	if len(open) > 0 {
		t.Fatalf("unclosed %v in %q", open, html)
	}
}

func BenchmarkRender(b *testing.B) {
	doc := NewParser().Parse(benchSrc, fullSet)
	for name, c := range map[string]Config[pageData]{
		"html":    {Handlers: postHTML},
		"preview": {Handlers: PlainTextHandlers[pageData](), LineBreak: " ", MaxLen: 140},
	} {
		b.Run(name, func(b *testing.B) {
			r := NewRenderer(c)
			var buf []byte
			b.ReportAllocs()
			for b.Loop() {
				buf = r.Append(buf[:0], doc, testData)
			}
		})
	}
}

// BenchmarkPage handles 10 comments as a request would, starting from nothing.
func BenchmarkPage(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		p := NewParser()
		r := NewRenderer(Config[pageData]{Handlers: postHTML})
		var docs [10]*Doc
		for i := range docs {
			docs[i] = p.Parse(benchSrc, fullSet)
		}
		var buf []byte
		for _, d := range docs {
			buf = r.Append(buf, d, testData)
		}
	}
}

func TestUnhandled(t *testing.T) {
	tags := MustTagSet(Bold, Plain, User).MustWith(Tag{Name: "mention"}, Tag{Name: "dice"})
	typo := HTMLHandlers[pageData]().With(User, renderUser).With("mentoin", renderUser).With("DICE", nil)
	if got, want := typo.Unhandled(tags), []string{"mention"}; !slices.Equal(got, want) {
		t.Errorf("with a typo: got %q, want %q", got, want)
	}
	if got := typo.With("mention", renderUser).Unhandled(tags); len(got) > 0 {
		t.Errorf("with all handled: got %q", got)
	}

	// A new built-in tag needs either a handler or a decision not to have one.
	got := HTMLHandlers[pageData]().Unhandled(fullSet)
	if want := []string{Attach, Gallery, Media, User}; !slices.Equal(got, want) {
		t.Errorf("HTMLHandlers: got %q, want %q", got, want)
	}
	if got := PlainTextHandlers[pageData]().Unhandled(fullSet); len(got) > 0 {
		t.Errorf("PlainTextHandlers: got %q", got)
	}
}

func TestMustHandle(t *testing.T) {
	user := MustTagSet(Bold, User)
	custom := MustTagSet(User).MustWith(Tag{Name: "dice"})
	h := HTMLHandlers[pageData]()

	// Checking against nothing, or against sets that are all handled, returns working handlers.
	h.MustHandle()
	handled := h.With(User, renderUser).With("dice", nil).MustHandle(user, custom)
	const want = "<strong>x</strong>"
	if got := render(Config[pageData]{Handlers: handled}, "[b]x[/b]", testData); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	// Tags missing from several sets are only listed once.
	defer func() {
		if got, want := recover(), `bbcode: no handler for ["dice" "user"]`; got != want {
			t.Errorf("panicked with %v, want %s", got, want)
		}
	}()
	h.MustHandle(user, basicSet, custom)
}

func TestEmptyHandlers(t *testing.T) {
	const src = "[b]a < b[/b]\n[i]c[/i]"
	stars := Wrap[pageData]("*", "*")
	for _, tt := range []struct {
		name         string
		handlers     Handlers[pageData]
		empty, stars string
	}{
		{"HTML", EmptyHTMLHandlers[pageData](), "a &lt; b<br>c", "*a &lt; b*<br>c"},
		{"plain text", EmptyPlainTextHandlers[pageData](), "a < b\nc", "*a < b*\nc"},
	} {
		if got := render(Config[pageData]{Handlers: tt.handlers}, src, testData); got != tt.empty {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.empty)
		}
		// With must keep the kind of output.
		withBold := tt.handlers.With(Bold, stars)
		if got := render(Config[pageData]{Handlers: withBold}, src, testData); got != tt.stars {
			t.Errorf("%s with bold: got %q, want %q", tt.name, got, tt.stars)
		}
		if got, want := tt.handlers.Unhandled(basicSet), []string{Bold, Italic}; !slices.Equal(got, want) {
			t.Errorf("%s: Unhandled() = %q, want %q", tt.name, got, want)
		}
	}
}
