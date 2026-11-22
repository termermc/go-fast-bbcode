// Package bbcode is a fast, low-allocation BB code to HTML renderer with a
// XenForo-compatible tag set.
//
// Parsing is a single pass that records byte offsets into the source rather
// than copying text. The resulting tree lives in an [Arena], a bump
// allocator that is reused across documents: parsing and rendering any
// number of posts into one arena performs no heap allocations once it has
// grown to fit the workload.
//
//	p := bbcode.XenForo()
//	var a bbcode.Arena
//	for _, post := range posts {
//		html := a.Render(p, post) // valid until a.Reset()
//		w.Write(html)
//	}
//	a.Reset()
//
// For one-off use, [Processor.RenderString] and [Processor.AppendHTML] use
// a pooled arena internally.
//
// # Error tolerance
//
// The renderer never guesses at what malformed input meant, and it always
// produces well-formed HTML:
//
//   - A tag without a matching closing tag is rendered as the literal text
//     the user typed. Its content is still rendered normally.
//   - A closing tag with no matching opening tag is rendered as text.
//   - Overlapping tags such as [B][I]x[/B][/I] close the outer tag; the
//     inner tag, being unclosed, is shown as text.
//   - Tags with invalid options (an unknown color, a javascript: URL, an
//     out-of-range size) are rendered as text.
//   - Tags in the wrong place ([*] outside [LIST], [TD] outside [TR]) are
//     rendered as text, and stray content inside [LIST] or [TABLE] is
//     wrapped in an implicit item or cell.
//   - Nesting deeper than [Options.MaxDepth] is rendered as text.
//
// All text and attribute values are HTML-escaped, and URLs are restricted
// to an allow-list of schemes.
//
// # Custom tags
//
// A [Processor] is built from a list of [TagDef]s. Start from
// [XenForoTags] to extend or modify the standard set, or build your own.
package bbcode
