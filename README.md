# fast-bbcode

Fast BB code parsing in Go with few allocations.

- **Zero allocations** in steady state: parsing and rendering many posts into a reusable `Arena` allocates nothing once it has warmed up.
- **XenForo-compatible** tag set: every tag in [`xenforo-bbcode.md`](xenforo-bbcode.md), plus the XenForo 2.x attribute forms (`[URL unfurl="true"]`, `[ATTACH type="full" alt="…"]`, `[QUOTE="Name, post: 1, member: 2"]`).
- **Tolerant without guessing**: malformed markup renders as the text the user typed, and the output is always well-formed HTML.
- **Safe**: all text and attributes are escaped, URLs are restricted to an allow-list of schemes, and CSS values are validated.
- **Linear time** on all inputs, including adversarial ones. Nesting depth is bounded.
- No dependencies.

```go
import bbcode "pkg.termer.net/fast-bbcode"

p := bbcode.XenForo()

// One-off (pooled arena internally, one allocation for the result string)
html := p.RenderString("[B]Hello[/B] [URL=https://example.com]world[/URL]")

// Many posts, zero allocations
var a bbcode.Arena
for _, post := range posts {
	out := a.Render(p, post) // valid until a.Reset()
	w.Write(out)
}
a.Reset()

// Append to your own buffer
buf = p.AppendHTML(buf[:0], src)

// Parse once, render later (nodes live in the arena)
doc := p.Parse(&a, src)
buf = doc.AppendHTML(buf)
```

## Supported tags

`B I U S`, `COLOR FONT SIZE`, `URL EMAIL` (with and without an option), `USER`, `IMG` (`alt`, `width`), `MEDIA` (YouTube, Vimeo and Dailymotion by default; add others via `XenForoOptions.Media`), `LIST` / `LIST=1|a|A|i|I` with `[*]`, `LEFT CENTER RIGHT JUSTIFY`, `QUOTE`, `SPOILER`, `ISPOILER`, `CODE` / `CODE=lang` / `CODE=rich`, `ICODE` / `ICODE=rich`, `INDENT`, `TABLE TR TH TD`, `HEADING=1..3`, `PLAIN`, `ATTACH`, `GALLERY`.

Site-specific output is set through `XenForoOptions`: profile URLs (`UserURL`), attachment rendering (`Attachment`), gallery embeds (`Gallery`), media sites (`Media`), and link `rel`/`target`. Without a `Gallery` handler, `[GALLERY]` renders as text, as XenForo does for unknown items.

## Error handling

| Input | Output |
| --- | --- |
| `[B]unclosed` | `[B]unclosed` |
| `stray [/B]` | `stray [/B]` |
| `[B]x[I]y[/B]z[/I]` | `<b>x[I]y</b>z[/I]` |
| `[URL=javascript:alert(1)]x[/URL]` | `[URL=javascript:alert(1)]x[/URL]` |
| `[COLOR=red;background:url(x)]y[/COLOR]` | literal text |
| `[*]item` outside a list | `[*]item` |
| `[LIST]intro[*]a[/LIST]` | `<ul><li>intro</li><li>a</li></ul>` |
| `[CODE]unterminated [B]x[/B]` | `[CODE]unterminated <b>x</b>` |

A single newline next to a block element (`QUOTE`, `LIST`, `CODE`, …) is dropped, since the element already breaks the line. Other newlines become `<br />`.

## Custom tags

```go
tags := append(bbcode.XenForoTags(bbcode.XenForoOptions{}), bbcode.TagDef{
	Name: "mark",
	Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
		if t.HasOption() {
			return dst, false // reject: rendered as text
		}
		return append(dst, "<mark>"...), true
	},
	Close: func(dst []byte, t bbcode.TagInfo) []byte { return append(dst, "</mark>"...) },
})
p, err := bbcode.New(tags, bbcode.Options{})
```

`TagDef` also controls block behaviour, verbatim or raw content (`ContentMode`), allowed parents, forbidden ancestors (`NotInside`), auto-closing items, and container tags.

**See [the custom processor tutorial](docs/custom-processor.md)** for a step-by-step guide covering all of these, plus validating options safely, extending the XenForo set, and keeping custom tags allocation-free.

## Inspecting a parsed document

A `Document` can be walked before (or instead of) rendering. Walking allocates nothing, and rendering afterwards reuses the same tree. For example, to send mention notifications:

```go
doc := p.Parse(&a, src)
for n := range doc.Tags("user") {   // only [USER] tags that will render as links
	if n.Within("quote") {
		continue                    // skip mentions in quoted text
	}
	notify(n.Option(), n.TextContent(nil))
}
html := doc.AppendHTML(buf)
```

- `doc.All()` iterates over every node.
- `doc.Walk(fn)` does the same with control over the walk (`WalkSkipChildren`, `WalkStop`).
- `Node.Children()` and `Node.Parent()` let you move around the tree directly.
- Each `Node` exposes `Kind`, `Name`, `IsTag`, `Option`, `Attr`, `Content`, `Text`, `Source` and `TextContent`.

`Node.Renders()` reports whether a tag will render as a tag or as literal text, using exactly the renderer's rules: unclosed tags, rejected options and broken parents all count. A fuzz test checks that the two always agree. Tags inside `[CODE]`, `[PLAIN]` and `[ICODE]` are never parsed, so they never appear as nodes. `Renders` calls the tag's `OpenFunc` on a scratch buffer, so `OpenFunc`s should have no side effects.

## Design

1. **Scan**: a single pass jumps between `[` characters with `bytes.IndexByte`. Tags are recognized in place, and names are resolved through a case-insensitive open-addressing hash table, with no lowercase copy.
2. **Tree**: nodes are fixed-size structs that hold byte offsets into the source and are linked by index. Their number is bounded up front (`2·count('[') + 2`), so one contiguous block is reserved from the arena and never reallocated during the parse.
3. **Arena**: a bump allocator for nodes, plus reusable parse stacks and an output buffer. Earlier documents stay valid when the arena grows, and `Reset` makes all of it reusable.
4. **Render**: renderers append to a `[]byte`. When a tag rejects its option, the buffer is truncated to where the tag started and the tag is written as text. The same truncation handles newline trimming around block elements.

Go's experimental `arena` package is not used: it requires `GOEXPERIMENT=arenas` and its development is on hold. The custom `Arena` gets the same effect with ordinary memory.

## Benchmarks

AMD Ryzen 5 3600, Go 1.27. `go test -bench .`

| Benchmark | Time | Throughput | Allocs |
| --- | --- | --- | --- |
| Tag-heavy forum post (1.1 KB), arena | 5.2 µs | 160 MB/s | 0 |
| Plain text post, arena | 0.58 µs | 1060 MB/s | 0 |
| Malformed post, arena | 7.9 µs | 99 MB/s | 0 |
| 20-post thread page, one arena | 90 µs | 164 MB/s | 0 |
| Parse only | 2.5 µs | 335 MB/s | 0 |
| Parse, scan for mentions, render | 6.2 µs | 132 MB/s | 0 |
| `AppendHTML` (pooled arena) | 5.4 µs | 152 MB/s | 0 |
| `RenderString` | 5.9 µs | 140 MB/s | 1 |
| Parallel (12 threads) | 1.1 µs | 720 MB/s | 0 |

Adversarial inputs (100,000 `[`, 20,000 unterminated `[CODE]`, deep nesting, …) run in linear time at 55–200 MB/s.

## Testing

```sh
go test ./...                               # golden tests for every doc example, tolerance, security, zero-alloc checks
go test -run XXX -fuzz FuzzRender .         # checks every output is balanced HTML with safe URLs
go test -run XXX -bench .
```
