# Tutorial: writing a custom processor

This tutorial builds a small forum processor from scratch, one tag at a time. Each step covers one part of the `TagDef` API:

1. [The smallest processor](#1-the-smallest-processor)
2. [Options and rejecting bad input](#2-options-and-rejecting-bad-input)
3. [Raw content: tags that render their own content](#3-raw-content-tags-that-render-their-own-content)
4. [Verbatim content and block tags](#4-verbatim-content-and-block-tags)
5. [Lists: containers, items and parents](#5-lists-containers-items-and-parents)
6. [Links: `ContentFunc`, `NotInside` and attributes](#6-links-contentfunc-notinside-and-attributes)
7. [Inspecting a document before rendering](#7-inspecting-a-document-before-rendering)
8. [Extending the XenForo tag set instead](#8-extending-the-xenforo-tag-set-instead)
9. [Keeping it fast](#9-keeping-it-fast)
10. [Testing your tags](#10-testing-your-tags)

All the code below is in [`tutorial_test.go`](../tutorial_test.go), and every output shown is checked by `go test`.

## 1. The smallest processor

A `Processor` is a compiled set of tag definitions. You make one with `bbcode.New`:

```go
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
```

```go
p.RenderString("Hello [b]world[/b]!")      // Hello <strong>world</strong>!
p.RenderString("[B]case[/B] [b]unclosed")  // <strong>case</strong> [b]unclosed
p.RenderString("<script> [i]x[/i]")        // &lt;script&gt; [i]x[/i]
```

That already shows the core rules:

- **Tag names are case-insensitive.** `[B]` and `[b]` are the same tag.
- **Anything that doesn't form a complete tag is text.** The unclosed `[b]` and the unknown `[i]` are both shown as typed.
- **Text is always HTML-escaped.** You never escape text yourself; you only produce the HTML for the tags.

`New` returns an error for an invalid definition: an empty or duplicate name, or a reference to an unknown tag in `Parents` or `NotInside`. A `Processor` never changes after it's created, so build it once at startup and share it between goroutines.

### How `Open` and `Close` work

Both functions **append** to `dst` and return the extended slice, in the same style as `strconv.AppendInt`. That's what lets rendering run without allocating.

- `Open` is called when the tag is reached. It returns `ok`. If `ok` is `false`, the tag is **rejected**: everything `Open` appended is discarded, and the tag is rendered as the text the user typed. Its content is still rendered.
- `Close` is called after the content, and only if `Open` accepted the tag.
- A nil `Open` accepts the tag and writes nothing. A nil `Close` writes nothing.

From here on we'll use two helpers to save typing:

```go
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
```

## 2. Options and rejecting bad input

The `TagInfo` passed to `Open` and `Close` describes this occurrence of the tag. `t.Option()` returns what comes after the `=` in `[color=red]`. Quotes and surrounding spaces are removed, and it returns nil if there was no option.

**Anything you copy from the option into the output is user input.** Either validate it strictly or escape it. Here we do both: only letters are allowed, so the value can't break out of the `style` attribute.

```go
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
```

```
[color=red]hi[/color] [color=red;x:y]no[/color]
→ <span style="color: red">hi</span> [color=red;x:y]no[/color]
```

When you'd rather escape a value than restrict it, use the package's escaping helpers:

| Helper | Use it for |
| --- | --- |
| `bbcode.AppendEscaped(dst, s, br)` | Text between HTML tags. With `br` set to true, newlines become `<br />`. |
| `bbcode.AppendAttr(dst, s)` | A value inside a double-quoted attribute, `attr="…"`. |

Neither one makes a value safe inside `style` or `href`. A URL can be perfectly escaped and still be `javascript:…`. For those, validate the value against an allow-list (see [step 6](#6-links-contentfunc-notinside-and-attributes)).

Our `openTag` helper also rejects any option, so `[b=1]x[/b]` renders as `[b=1]x[/b]`. Rejecting input you don't understand is better than ignoring part of it.

## 3. Raw content: tags that render their own content

Some tags use their content as data rather than as text to display. `[avatar]alice[/avatar]` should become an `<img>`, not the word "alice". Set `Content: bbcode.ContentRaw`:

- the content is not parsed as BB code
- it's available to `Open` through `t.Content()`
- the renderer writes nothing for it, so `Open` produces all the output

```go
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
```

```
[avatar]alice_99[/avatar] [avatar]../etc[/avatar]
→ <img class="avatar" src="/avatars/alice_99.png" alt="alice_99" /> [avatar]../etc[/avatar]
```

The content ends at the first closing tag of the same name, `[/avatar]`, and that tag can't be escaped. If there is no closing tag, the opening tag is shown as text and parsing continues after it.

## 4. Verbatim content and block tags

### Verbatim content

`ContentVerbatim` is like `ContentRaw`, except that the renderer writes the content for you, HTML-escaped, between `Open` and `Close`. Use it for code blocks:

```go
var codeTag = bbcode.TagDef{
	Name:         "code",
	Block:        true,
	Preformatted: true,
	Content:      bbcode.ContentVerbatim,
	Open:         openTag("<pre><code>"),
	Close:        closeTag("</code></pre>"),
}
```

`Preformatted: true` keeps newlines as `\n` instead of converting them to `<br />`, which is what you want inside `<pre>`. It applies to everything inside the tag.

### Block tags

`Block: true` is for tags that render as block elements (`<div>`, `<pre>`, `<blockquote>`, `<li>`). A block element already starts a new line, so a newline next to the tag would show up as an extra blank line. The renderer therefore drops **one** newline in each of these places:

- before the opening tag
- after the opening tag
- before the closing tag
- after the closing tag

Any further newlines are kept.

```
See:
[code]
[b]not bold[/b] <tag>
[/code]
Done.
→ See:<pre><code>[b]not bold[/b] &lt;tag&gt;</code></pre>Done.
```

If a block tag is rejected or never closed, it's rendered as text and the newlines are kept.

Verbatim parsing doesn't hide problems. An unclosed `[code]` is just text, and the rest of the post is parsed normally:

```
[code]never closed [b]bold[/b]
→ [code]never closed <strong>bold</strong>
```

### A quote tag

Here is a parsed block tag that takes an optional option. The option goes inside an element, so it's escaped with `AppendEscaped`:

```go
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
```

```
[quote=Ann <3]
Hi
[/quote]

Reply
→ <blockquote><cite>Ann &lt;3</cite>Hi</blockquote><br />
Reply
```

Options can contain spaces (`[quote=Ann Smith]`). To include a `]`, quote the option: `[quote="a]b"]`.

## 5. Lists: containers, items and parents

Lists need three features working together:

```go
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
```

| Field | Effect |
| --- | --- |
| `AutoClose` | The tag needs no closing tag. It ends at the next tag of the same name or at the closing tag of its parent. An explicit `[/*]` also works. |
| `Parents` | The tag is only recognised directly inside one of these tags. `[*]` anywhere else is text. If the parent is itself rendered as text (for example, a rejected `[list=bad]`), its children that require it are rendered as text too. |
| `Container` | Whitespace-only text directly inside the tag is dropped, so there are no stray `<br />`s between `<li>`s. Any other content that isn't a proper child is wrapped in `StrayOpen`/`StrayClose`, so the HTML stays valid. |

```
[list]
[*]One
[*]Two [b]bold[/b]
[/list]
→ <ul><li>One</li><li>Two <strong>bold</strong></li></ul>

[list]intro[*]item[/list]   → <ul><li>intro</li><li>item</li></ul>
[*]not in a list            → [*]not in a list
```

Tables work the same way. `[table]` is a container whose children are `[tr]` (with `Parents: {"table"}`). `[tr]` is in turn a container whose children are `[td]`/`[th]`. See `XenForoTags` in [`xenforo.go`](../xenforo.go).

## 6. Links: `ContentFunc`, `NotInside` and attributes

A `[url]` tag has two forms:

- `[url]https://…[/url]`: the content is the address, so it should be raw.
- `[url=https://…]text[/url]`: the content is text to display, so it should be parsed.

`ContentFunc` chooses the content mode from the option, overriding `Content`:

```go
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
```

**URLs need an allow-list of schemes.** Escaping alone doesn't stop `javascript:alert(1)`. This example only allows `http` and `https`. For real use, the XenForo set's URL handling also deals with schemeless and relative URLs.

**`NotInside`** prevents a tag from appearing anywhere inside the listed tags, at any depth. HTML doesn't allow a link inside a link, so the inner `[url]` becomes text:

```
[url]https://example.com[/url]
→ <a href="https://example.com" rel="nofollow">https://example.com</a>

[url=javascript:alert(1)]x[/url]
→ [url=javascript:alert(1)]x[/url]

[url=https://a.com][url=https://b.com]x[/url][/url]
→ <a href="https://a.com" rel="nofollow">[url=https://b.com]x</a>[/url]
```

### Attributes

`t.Attr(key)` reads `key=value` pairs, which may be quoted. They can follow the tag name directly (`[img alt="x"]`) or a **quoted** option:

```
[url="https://example.com" title="Example site"][b]text[/b][/url]
→ <a href="https://example.com" title="Example site" rel="nofollow"><strong>text</strong></a>
```

An **unquoted** option runs all the way to the `]`, because options may contain spaces. So in `[url=https://example.com title="x"]`, the whole of `https://example.com title="x"` is the option. Here it fails URL validation and the tag is shown as text.

### Putting it together

```go
p, err := bbcode.New([]bbcode.TagDef{
	{Name: "b", Open: openTag("<strong>"), Close: closeTag("</strong>")},
	{Name: "i", Open: openTag("<em>"), Close: closeTag("</em>")},
	colorTag, avatarTag, codeTag, quoteTag, listTag, itemTag, urlTag,
}, bbcode.Options{MaxDepth: 20})
```

`Options.MaxDepth` limits how deeply tags may nest (64 by default). Deeper tags are rendered as text, so hostile input can't exhaust the stack.

## 7. Inspecting a document before rendering

Every processor, custom or not, can parse into a `Document` that you walk before rendering. For example, you might collect the links in a post:

```go
var a bbcode.Arena
doc := p.Parse(&a, src)
for n := range doc.Tags("url") { // only [url]s that will render as links
	links = append(links, string(n.Option()))
}
html := doc.AppendHTML(nil) // renders the same tree, no re-parse
a.Reset()
```

For `[url=https://a.com]a[/url] [url=ftp://b]b[/url] [code][url]https://c.com[/url][/code]` this finds only `https://a.com`:

- the `ftp://` link is rejected by `Open`
- the third link is inside verbatim code, so it was never parsed

`doc.Tags` and `Node.Renders()` decide what renders by **calling your `Open` function** on a scratch buffer. **`Open` and `Close` must therefore be pure.** They may append to `dst` and nothing else: no logging, counting or collecting mentions. To gather information, walk the document as shown here. See the walker section of the [README](../README.md#inspecting-a-parsed-document) for the full API.

## 8. Extending the XenForo tag set instead

Often you don't need to start from scratch. `bbcode.XenForoTags` returns the standard definitions as a plain slice that you can change before calling `New`:

```go
tags := bbcode.XenForoTags(bbcode.XenForoOptions{
	UserURL: func(dst, id []byte) []byte { // site-specific profile links
		dst = append(dst, "/u/"...)
		return append(dst, id...)
	},
	ExtraTags: []bbcode.TagDef{ // new tags
		{Name: "mark", Open: openTag("<mark>"), Close: closeTag("</mark>")},
	},
})
for i := range tags { // replace an existing tag's output
	if tags[i].Name == "b" {
		tags[i].Open = openTag("<strong>")
		tags[i].Close = closeTag("</strong>")
	}
}
p, err := bbcode.New(tags, bbcode.Options{})
```

```
[B]x[/B] [MARK]y[/MARK] [USER=5]Sam[/USER]
→ <strong>x</strong> <mark>y</mark> <a href="/u/5" class="username" data-user-id="5">Sam</a>
```

To remove a tag, filter it out of the slice. Its markup will then render as text. Tag names must stay unique, so replace an existing definition rather than appending a second one with the same name.

`XenForoOptions` also covers attachments, galleries, media sites, link `rel`/`target` and allowed URL schemes, so check it before rewriting a tag.

## 9. Keeping it fast

Rendering with an `Arena` allocates nothing, and your tags can keep it that way:

- **Append to `dst` and nothing else.** Avoid `fmt.Sprintf`, `string(b)` conversions and `strings.Builder` in `Open`/`Close`. Use `strconv.AppendInt` for numbers.
- **Do the work at construction time.** Build fixed strings and look-up tables when you create the `TagDef`, and capture them in the closure. The XenForo tags build their link attributes once in `XenForoTags`, for example.
- **Don't keep the slices `TagInfo` gives you.** `Option()`, `Content()` and `Attr()` point into the source and the arena. Copy them if you need them after the call.
- **Reuse an arena** for batches of posts:

```go
var a bbcode.Arena
for _, post := range page {
	w.Write(a.Render(p, post))
}
a.Reset()
```

## 10. Testing your tags

`tutorial_test.go` is a working example of how to test:

- **Golden outputs:** compare `RenderString` with the exact HTML you expect. Include rejected and malformed input, not just the happy path.
- **Zero allocations:**

  ```go
  a.Render(p, in) // warm up
  a.Reset()
  if n := testing.AllocsPerRun(100, func() { a.Render(p, in); a.Reset() }); n != 0 {
      t.Errorf("%v allocs per render", n)
  }
  ```

- **Fuzzing:** `FuzzRender` in [`wellformed_test.go`](../wellformed_test.go) checks that every output is balanced HTML with safe URLs. Copy `checkWellFormed`, adapt its rules to the elements and attributes your tags emit, and run `go test -fuzz`. It finds escaping mistakes quickly.
