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

func renderUser(w *WriterData[pageData], n Node) {
	id, _ := n.Option()
	name, ok := w.Data.users[id]
	if !ok || w.IsInsideCategory(CategoryLink) {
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
func rewriteImage(w *WriterData[pageData], u ParsedURL) (string, bool) {
	if u.Host == "cdn.example.com" {
		return u.String(), true
	}
	return "/proxy?u=" + u.String(), w.Data.proxy
}

var (
	postHTML = HTMLHandlersData[pageData]().
			With(User, renderUser).
			With(Image, ImageHandlerData(rewriteImage))
	testData = pageData{users: map[string]string{"42": `al<ice>`}}
)

func render(c ConfigData[pageData], src string, data pageData) string {
	return string(NewRendererData(c).Append(nil, NewParser().Parse(src, fullSet), data))
}

func TestHTML(t *testing.T) {
	const rel = ` rel="nofollow ugc"`
	const hide = `<label class="bbcode-spoiler"><input type="radio" aria-label="Show spoiler"><span><span>`
	const unhide = `</span></span></label>`
	for _, tt := range []struct {
		name string
		src  string
		want string
	}{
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
		{"mailto link", "[url=mailto:a@b.c]x[/url][url=mailto:a@b.c?bcc=d@e.f]y[/url]",
			`<a href="mailto:a@b.c" rel="nofollow ugc">x</a>y`},
		{"fake https", "[url=httpſ://a.b/../x]x[/url][img]httpſ://a.b/../x[/img]", "xhttpſ://a.b/../x"},
		{"mailto image", "[img]mailto:a@b.c[/img]", "mailto:a@b.c"},
		{"foreign image", "[img]https://evil.com/a.png[/img]", "https://evil.com/a.png"},
		{"foreign image with size", "[img width=10]https://evil.com/a.png[/img]", "https://evil.com/a.png"},
		{"image size", `[img width=10 height=20]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" width="10" height="20" loading="lazy">`},
		{"image size order and case", `[img HEIGHT="20" Width='9999']https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" width="9999" height="20" loading="lazy">`},
		{"image width only", `[img width=10]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" width="10" loading="lazy">`},
		{"image height only", `[img height=20]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" height="20" loading="lazy">`},
		{"image with one bad size", `[img width=10px height=20]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" height="20" loading="lazy">`},
		{"image size zero", `[img width=0 height=0]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},
		{"image size normalized", `[img width=010 height=+20]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" width="10" height="20" loading="lazy">`},
		{"image size negative", `[img width=-1 height=-1]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},
		{"image size percent", `[img width=50% height=50%]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},
		{"image size too large", `[img width=10000 height=10000]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},
		{"image size empty", `[img width="" height=""]https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},
		{"image size markup", `[img width='1"onload=x' height='1"onload=x']https://cdn.example.com/a[/img]`,
			`<img src="https://cdn.example.com/a" alt="" loading="lazy">`},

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
			if got := render(ConfigData[pageData]{Handlers: postHTML}, tt.src, testData); got != tt.want {
				t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.want)
			}
		})
	}
}

func TestCustomCategories(t *testing.T) {
	link := Tag{Name: "link", Category: CategoryLink}
	button := Tag{Name: "button", Category: CategoryClickable}
	title := Tag{Name: "title", Category: CategoryHeading}
	tags := fullSet.MustWith(link, button, title)
	r := NewRenderer(Config{Handlers: HTMLHandlers().
		With(link, LinkHandler(nil)).
		With(button, Wrap("<button>", "</button>")).
		With(title, WrapBlock("<h1>", "</h1>"))})
	const open = `<a href="http://a.b" rel="nofollow ugc">`
	for _, tt := range []struct{ src, want string }{
		{"[link=http://a.b]x[url=http://c.d]y[/url][/link]", open + "xy</a>"},
		{"[link=http://a.b]x[b][email=a@b.c]y[/email][/b][/link]", open + "x<strong>y</strong></a>"},
		{"[url=http://a.b]x[link=http://c.d]y[/link][/url]", open + "xy</a>"},
		{"[link=http://a.b]x[/link][link=http://a.b]y[/link]", open + "x</a>" + open + "y</a>"},
		{"[url=http://a.b][b][button]x[/button][/b][/url]", "<strong><button>x</button></strong>"},
		{"[title]a[heading=1]b[/heading][/title]", "<h1>ab</h1>"},
	} {
		if got := string(r.Append(nil, NewParser().Parse(tt.src, tags))); got != tt.want {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

func TestImageProxy(t *testing.T) {
	data := pageData{proxy: true}
	got := render(ConfigData[pageData]{Handlers: postHTML}, "[img]https://x.y/a&b[/img]", data)
	if want := `<img src="/proxy?u=https://x.y/a&amp;b" alt="" loading="lazy">`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPlainText(t *testing.T) {
	plain := PlainTextHandlersData[pageData]()
	for _, tt := range []struct {
		name   string
		src    string
		multi  string
		single string
	}{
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
			if got := render(ConfigData[pageData]{Handlers: plain}, tt.src, testData); got != tt.multi {
				t.Errorf("%q\n got %q\nwant %q", tt.src, got, tt.multi)
			}
			line := ConfigData[pageData]{Handlers: plain, LineBreak: " "}
			if got := render(line, tt.src, testData); got != tt.single {
				t.Errorf("single line: %q\n got %q\nwant %q", tt.src, got, tt.single)
			}
		})
	}
	noQuotes := ConfigData[pageData]{Handlers: plain.With(Quote, Omit)}
	if got := render(noQuotes, "[quote]a[/quote]b", testData); got != "b" {
		t.Errorf("without quotes: %q", got)
	}
}

func TestMaxLen(t *testing.T) {
	plainStr := ConfigData[pageData]{Handlers: PlainTextHandlersData[pageData](), LineBreak: " "}
	htmlStr := ConfigData[pageData]{Handlers: postHTML}
	for _, tt := range []struct {
		c         ConfigData[pageData]
		src       string
		max       int
		want      string
		truncated bool
	}{
		{plainStr, "hello world", 11, "hello world", false},
		{plainStr, "hello world  ", 11, "hello world", false},
		{plainStr, "hello world", 10, "hello worl", true},
		// No trailing space.
		{plainStr, "hello world", 6, "hello", true},
		{plainStr, "日本語", 2, "日本", true},
		{plainStr, "[b]ab[/b][i]cd[/i]", 3, "abc", true},
		{htmlStr, "[b]a<b[i]cd[/i]e[/b]f", 4, "<strong>a&lt;b<em>c</em></strong>", true},
		{htmlStr, "[url=https://example.com/]abc[/url]", 1,
			`<a href="https://example.com/" rel="nofollow ugc">a</a>`, true},
		{htmlStr, "[list][*]ab[*]cd[/list]x", 2, "<ul><li>ab</li><li></li></ul>", true},
		{htmlStr, "[table][tr][td]ab[/td][td]c[/td][/tr][/table]", 1, "<table><tr><td>a</td></tr></table>", true},
	} {
		tt.c.MaxLen = tt.max
		r := NewRendererData(tt.c)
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
	base := HTMLHandlersData[pageData]()
	h := base.With(Tag{Name: "DICE"}, WrapData[pageData]("<dice>", "</dice>")).With(Bold, nil)
	doc := NewParser().Parse("[dice]6[/dice][b]x[/b]", set)
	r := NewRendererData(ConfigData[pageData]{Handlers: h})
	if got, want := string(r.Append([]byte("> "), doc, testData)), "> <dice>6</dice>x"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The same renderer with another set, whose slots differ.
	doc = NewParser().Parse("[i]x[/i]", basicSet)
	if got, want := string(r.Append(nil, doc, testData)), "<em>x</em>"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if _, ok := base.byName["dice"]; ok || base.byName[Bold.Name] == nil {
		t.Error("With modified the original handlers")
	}
}

func TestGetHandler(t *testing.T) {
	colour := Tag{Name: "colour"}
	hide := Tag{Name: "hide", Category: CategoryClickable}
	user := Tag{Name: "member"}
	tags := fullSet.MustWith(colour, hide, user)
	base := HTMLHandlers()
	quote := base.Get(Quote)
	html := NewRendererPool(Config{Handlers: base.
		With(colour, base.Get(Tag{Name: "COLOR"})).
		With(hide, base.Get(InlineSpoiler)).
		With(user, base.Get(User)).
		With(Bold, base.Get(Tag{})).
		With(Quote, func(w *Writer, n Node) {
			if source, _ := n.Option(); source == "me" {
				w.Raw("<me>")
				w.Children(n)
				w.Raw("</me>")
				return
			}
			quote(w, n)
		}),
	})
	const open = `<label class="bbcode-spoiler"><input type="radio" aria-label="Show spoiler"><span><span>`
	for _, tt := range []struct{ src, want string }{
		{"[colour=red]a[/colour]", `<span style="color:red">a</span>`},
		{"[hide]a[hide]b[/hide][/hide]", open + "ab</span></span></label>"},
		// Tags without a handler show their contents.
		{"[member]a[/member][b]b[i]c[/i][/b]", "ab<em>c</em>"},
		{"[quote=me]a[/quote][quote]b[/quote]", "<me>a</me><blockquote><div>b</div></blockquote>"},
	} {
		if got := html.Render(tt.src, tags); got != tt.want {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

// Custom tags must be able to do what the built-in tables do.
func TestContainerHandlers(t *testing.T) {
	grid := Tag{Name: "grid"}
	cell := Tag{Name: "cell"}
	menu := Tag{Name: "menu"}
	tags := fullSet.MustWith(grid, cell, menu)
	handlers := HTMLHandlers().
		With(cell, Wrap("<cell>", "</cell>")).
		With(grid, func(w *Writer, n Node) {
			w.Raw("<grid>")
			for c := range n.Children() {
				if c.Tag() == cell.Name && !c.IsDangling() {
					w.Node(c)
				}
			}
			w.Raw("</grid>")
		}).
		With(menu, func(w *Writer, n Node) {
			w.Raw("<menu>")
			for c := range n.Children() {
				if w.IsTruncated() {
					break
				}
				w.Raw("<li>")
				w.Node(c)
				w.Raw("</li>")
			}
			w.Raw("</menu>")
		})
	full := NewRendererPool(Config{Handlers: handlers})
	short := NewRendererPool(Config{Handlers: handlers, MaxLen: 2})
	for _, tt := range []struct{ src, full, short string }{
		{"[grid]x[cell]abc[/cell][cell]d[/cell][/grid]", "<grid><cell>abc</cell><cell>d</cell></grid>",
			"<grid><cell>ab</cell></grid>"},
		{"[grid][cell]a[/cell][cell]", "<grid><cell>a</cell></grid>", "<grid><cell>a</cell></grid>"},
		{"[menu][b]abc[/b][i]d[/i]e[/menu]",
			"<menu><li><strong>abc</strong></li><li><em>d</em></li><li>e</li></menu>",
			"<menu><li><strong>ab</strong></li></menu>"},
	} {
		if got := full.Render(tt.src, tags); got != tt.full {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.full)
		}
		if got := short.Render(tt.src, tags); got != tt.short {
			t.Errorf("%q cut short\n got %s\nwant %s", tt.src, got, tt.short)
		}
	}
}

func TestIsDangling(t *testing.T) {
	for _, tt := range []struct {
		src  string
		want []bool
	}{
		{"a[b]", []bool{false, true}},
		{"[b] \n", []bool{true}},
		{"[b]a", []bool{false}},
		{"[b][/b]", []bool{false}},
		{"[b][i]", []bool{false}},
	} {
		var got []bool
		for n := range NewParser().Parse(tt.src, fullSet).Children() {
			got = append(got, n.IsDangling())
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q: got %v, want %v", tt.src, got, tt.want)
		}
	}
	for n := range NewParser().Parse("[list][*]", fullSet).All(ListItem.Name) {
		if n.IsDangling() {
			t.Error("an empty item is dangling")
		}
	}
}

func TestAsWritten(t *testing.T) {
	h := func(w *WriterData[pageData], n Node) {
		w.AsWritten(n)
	}
	for _, tt := range []struct {
		src   string
		html  string
		plain string
	}{
		{`[url="<x>"]a[b]b[/b][/URL]c`, `[url=&#34;&lt;x&gt;&#34;]a<strong>b</strong>[/URL]c`, `[url="<x>"]ab[/URL]c`},
		{"[url=x]a", "[url=x]a", "[url=x]a"},
		{"[url]a[b]b[/b][/url]", "[url]a[b]b[/b][/url]", "[url]a[b]b[/b][/url]"},
	} {
		html := ConfigData[pageData]{Handlers: HTMLHandlersData[pageData]().With(URL, h)}
		if got := render(html, tt.src, testData); got != tt.html {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.html)
		}
		plain := ConfigData[pageData]{Handlers: PlainTextHandlersData[pageData]().With(URL, h)}
		if got := render(plain, tt.src, testData); got != tt.plain {
			t.Errorf("%q\n got %s\nwant %s", tt.src, got, tt.plain)
		}
	}
}

// Handlers never get text nodes, but can find them among a tag's children.
func TestAsWrittenText(t *testing.T) {
	h := func(w *WriterData[pageData], n Node) {
		for c := range n.Children() {
			w.AsWritten(c)
		}
	}
	const src = "[b]1 < 2 [i]big[/i] world[/b]"
	html := ConfigData[pageData]{Handlers: HTMLHandlersData[pageData]().With(Bold, h)}
	if got, want := render(html, src, testData), "1 &lt; 2 [i]big[/i] world"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	plain := ConfigData[pageData]{Handlers: PlainTextHandlersData[pageData]().With(Bold, h)}
	if got, want := render(plain, src, testData), "1 < 2 [i]big[/i] world"; got != want {
		t.Errorf("got %q, want %q", got, want)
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
	html := render(ConfigData[pageData]{Handlers: postHTML}, "[ispoiler]x[/ispoiler]", testData)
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
		"http://127.0.0.1:80/":            "127.0.0.1",
		"https://1.example.3com/":         "1.example.3com",
		"https://example.0xyz":            "example.0xyz",
		"https://İMGUR.com/":              "İmgur.com",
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
		"httpſ://example.com/../../logout", "HTTPſ://example.com",
		"mailto:a@b.c?bcc=x@y.z", "mailto:a@b.c,x@y.z", "mailto:a%0a@b.c", "mailto:a",
		"http://127.1/", "http://2130706433/", "http://0x7f.1/", "http://0x7F000001", "http://127.0.0.01/",
		"http://127.0.0.1./", "http://1.2.3.4.5/", "http://256.0.0.1/", "http://example.1/", "http://example.0x/",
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
	for name, c := range map[string]ConfigData[pageData]{
		"html":    {Handlers: postHTML},
		"preview": {Handlers: PlainTextHandlersData[pageData](), LineBreak: " ", MaxLen: 140},
	} {
		r := NewRendererData(c)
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
		"[spoiler=a][list][*]a\n[*]", "just text", " a  b\t", "日本語 text", "a & b"} {
		f.Add(s, 10)
	}
	p := NewParser()
	plain := PlainTextHandlersData[pageData]()
	f.Fuzz(func(t *testing.T, src string, maxLen int) {
		defer p.Reset()
		doc := p.Parse(src, fullSet)
		out := func(c ConfigData[pageData]) string {
			return string(NewRendererData(c).Append(nil, doc, testData))
		}
		checkHTML(t, out(ConfigData[pageData]{Handlers: postHTML}))
		checkHTML(t, out(ConfigData[pageData]{Handlers: postHTML, LineBreak: " ", MaxLen: maxLen}))
		if line := out(ConfigData[pageData]{Handlers: plain, LineBreak: " "}); strings.ContainsAny(line, "\n\t") ||
			strings.Contains(line, "  ") || strings.Trim(line, " ") != line {
			t.Fatalf("not a tidy single line: %q", line)
		}
		if maxLen > 0 {
			if n := len([]rune(out(ConfigData[pageData]{Handlers: plain, MaxLen: maxLen}))); n > maxLen {
				t.Fatalf("%d characters, want at most %d", n, maxLen)
			}
		}
		for _, handlers := range []HandlersData[pageData]{postHTML, plain} {
			for _, lineBreak := range []string{"", " "} {
				for _, limit := range []int{0, maxLen} {
					c := ConfigData[pageData]{Handlers: handlers, LineBreak: lineBreak, MaxLen: limit}
					if got, want := NewRendererPoolData(c).Render(src, fullSet, testData), out(c); got != want {
						t.Fatalf("pool's Render returned %q, but Append %q", got, want)
					}
					r := NewRendererData(c)
					got := r.Render(doc, testData)
					truncated := r.IsTruncated()
					// Skip the shortcuts.
					want := string(r.appendDoc(nil, doc, testData, 0))
					if got != want || truncated != r.IsTruncated() {
						t.Fatalf("Render returned %q, %v, want %q, %v", got, truncated, want, r.IsTruncated())
					}
					if appended := string(r.Append([]byte("> "), doc, testData)); appended != "> "+want {
						t.Fatalf("Append returned %q, want %q after \"> \"", appended, want)
					}
				}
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
	for name, c := range map[string]ConfigData[pageData]{
		"html":    {Handlers: postHTML},
		"preview": {Handlers: PlainTextHandlersData[pageData](), LineBreak: " ", MaxLen: 140},
	} {
		b.Run(name, func(b *testing.B) {
			r := NewRendererData(c)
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
		r := NewRendererData(ConfigData[pageData]{Handlers: postHTML})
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
	mention := Tag{Name: "mention"}
	tags := MustTagSet(Bold, Plain, User, mention, Tag{Name: "dice"})
	typo := HTMLHandlersData[pageData]().
		With(User, renderUser).
		With(Tag{Name: "mentoin"}, renderUser).
		With(Tag{Name: "DICE"}, nil)
	if got, want := typo.Unhandled(tags), []string{"mention"}; !slices.Equal(got, want) {
		t.Errorf("with a typo: got %q, want %q", got, want)
	}
	if got := typo.With(mention, renderUser).Unhandled(tags); len(got) > 0 {
		t.Errorf("with all handled: got %q", got)
	}

	// A new built-in tag needs either a handler or a decision not to have one.
	got := HTMLHandlersData[pageData]().Unhandled(fullSet)
	if want := []string{Attach.Name, Gallery.Name, Media.Name, User.Name}; !slices.Equal(got, want) {
		t.Errorf("HTMLHandlers: got %q, want %q", got, want)
	}
	if got := PlainTextHandlersData[pageData]().Unhandled(fullSet); len(got) > 0 {
		t.Errorf("PlainTextHandlers: got %q", got)
	}
}

func TestMustHandle(t *testing.T) {
	user := MustTagSet(Bold, User)
	custom := MustTagSet(User, Tag{Name: "dice"})
	h := HTMLHandlersData[pageData]()

	// Checking against nothing, or against sets that are all handled, returns working handlers.
	h.MustHandle()
	handled := h.With(User, renderUser).With(Tag{Name: "dice"}, nil).MustHandle(user, custom)
	const want = "<strong>x</strong>"
	if got := render(ConfigData[pageData]{Handlers: handled}, "[b]x[/b]", testData); got != want {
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
	stars := WrapData[pageData]("*", "*")
	for _, tt := range []struct {
		name         string
		handlers     HandlersData[pageData]
		empty, stars string
	}{
		{"HTML", EmptyHTMLHandlersData[pageData](), "a &lt; b<br>c", "*a &lt; b*<br>c"},
		{"plain text", EmptyPlainTextHandlersData[pageData](), "a < b\nc", "*a < b*\nc"},
	} {
		if got := render(ConfigData[pageData]{Handlers: tt.handlers}, src, testData); got != tt.empty {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.empty)
		}
		// With must keep the kind of output.
		withBold := tt.handlers.With(Bold, stars)
		if got := render(ConfigData[pageData]{Handlers: withBold}, src, testData); got != tt.stars {
			t.Errorf("%s with bold: got %q, want %q", tt.name, got, tt.stars)
		}
		if got, want := tt.handlers.Unhandled(basicSet), []string{Bold.Name, Italic.Name}; !slices.Equal(got, want) {
			t.Errorf("%s: Unhandled() = %q, want %q", tt.name, got, want)
		}
	}
}

// TestWithoutData covers the versions of everything for handlers that don't need any data.
func TestWithoutData(t *testing.T) {
	pic := Tag{Name: "pic", Content: ContentRaw}
	link := Tag{Name: "link"}
	box := Tag{Name: "box"}
	shout := Tag{Name: "shout"}
	tags := MustTagSet(Bold, Italic, URL, Quote, pic, link, box, shout)
	toCDN := func(_ *Writer, u ParsedURL) (string, bool) {
		return "https://cdn.example/?" + u.Host, true
	}
	renderShout := func(w *Writer, n Node) {
		w.Raw("<b>")
		w.Children(n)
		w.Raw("!</b>")
	}
	html := HTMLHandlers().
		With(Bold, Wrap("<b>", "</b>")).
		With(box, WrapBlock("<div>", "</div>")).
		With(pic, ImageHandler(nil)).
		With(link, LinkHandler(toCDN)).
		With(shout, renderShout).
		With(Quote, Omit).
		MustHandle(tags)
	const src = "[b]a[/b][quote]q[/quote][box]b[/box][pic]https://x.y/z[/pic][link=example.com]c[/link][shout]d[/shout]"
	const want = `<b>a</b><div>b</div><img src="https://x.y/z" alt="" loading="lazy">` +
		`<a href="https://cdn.example/?example.com" rel="nofollow ugc">c</a><b>d!</b>`

	htmlPool := NewRendererPool(Config{Handlers: html})
	for range 2 {
		if got := htmlPool.Render(src, tags); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}

	p := NewParser()
	textPool := NewRendererPool(Config{Handlers: PlainTextHandlers(), MaxLen: 3})
	r := textPool.Lease()
	if got := string(r.Append([]byte("> "), p.Parse("[b]a < b[/b]", tags))); got != "> a <" || !r.IsTruncated() {
		t.Errorf("got %q, truncated: %v", got, r.IsTruncated())
	}
	r.Release()

	doc := p.Parse("[b]a < b[/b]", tags)
	if got := string(NewRenderer(Config{Handlers: EmptyHTMLHandlers()}).Append(nil, doc)); got != "a &lt; b" {
		t.Errorf("EmptyHTMLHandlers: got %q", got)
	}
	if got := string(NewRenderer(Config{Handlers: EmptyPlainTextHandlers()}).Append(nil, doc)); got != "a < b" {
		t.Errorf("EmptyPlainTextHandlers: got %q", got)
	}
}
