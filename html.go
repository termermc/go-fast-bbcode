package bbcode

import (
	"strconv"
	"strings"
)

// EmptyHTMLHandlers returns HTML handlers without any tags, to add your own to using [HandlersData.With]. Text is
// escaped.
//
// As with [HTMLHandlers], the page must be UTF-8.
//
// It is meant for sites whose tags have little in common with the built-in ones. Otherwise, start from [HTMLHandlers].
func EmptyHTMLHandlers() Handlers {
	return EmptyHTMLHandlersData[struct{}]()
}

// EmptyHTMLHandlersData is like [EmptyHTMLHandlers], for use with handlers that use the caller's own data.
func EmptyHTMLHandlersData[T any]() HandlersData[T] {
	return HandlersData[T]{}
}

// HTMLHandlers returns handlers that render the built-in tags as HTML.
//
// [User], [Media], [Attach] and [Gallery] have no handler, as what they refer to is up to the application, so they just
// show their contents.
//
// The output is meant to be styled with [CSS]. In particular, [InlineSpoiler] relies on it to hide its contents until
// they are clicked.
//
// The page must be UTF-8 and say so, such as with "Content-Type: text/html; charset=utf-8". In other encodings,
// escaping may not be enough to make text safe.
func HTMLHandlers() Handlers {
	return HTMLHandlersData[struct{}]()
}

// HTMLHandlersData is like [HTMLHandlers], for use with handlers that use the caller's own data.
func HTMLHandlersData[T any]() HandlersData[T] {
	return HandlersData[T]{byName: map[string]HandlerData[T]{
		Bold.Name:          WrapData[T]("<strong>", "</strong>"),
		Italic.Name:        WrapData[T]("<em>", "</em>"),
		Underline.Name:     WrapData[T]("<u>", "</u>"),
		Strike.Name:        WrapData[T]("<s>", "</s>"),
		Color.Name:         htmlColor[T],
		Font.Name:          htmlFont[T],
		Size.Name:          htmlSize[T],
		URL.Name:           LinkHandlerData[T](nil),
		Email.Name:         htmlEmail[T],
		Image.Name:         ImageHandlerData[T](nil),
		List.Name:          htmlList[T],
		ListItem.Name:      WrapBlockData[T]("<li>", "</li>"),
		Left.Name:          WrapBlockData[T](`<div style="text-align:left">`, "</div>"),
		Center.Name:        WrapBlockData[T](`<div style="text-align:center">`, "</div>"),
		Right.Name:         WrapBlockData[T](`<div style="text-align:right">`, "</div>"),
		Quote.Name:         htmlQuote[T],
		Spoiler.Name:       htmlSpoiler[T],
		InlineSpoiler.Name: htmlInlineSpoiler[T],
		Code.Name:          htmlCode[T],
		InlineCode.Name:    WrapData[T]("<code>", "</code>"),
		Indent.Name:        htmlIndent[T],
		Table.Name:         htmlTable[T],
		TableRow.Name:      htmlTableRow[T],
		TableHeader.Name:   htmlTableCell[T]("<th>", "</th>"),
		TableCell.Name:     htmlTableCell[T]("<td>", "</td>"),
		Heading.Name:       htmlHeading[T],

		// Shows its contents.
		Plain.Name: nil,
	}}
}

// Wrap returns a handler that puts markup around a tag's contents.
func Wrap(open, close string) Handler {
	return WrapData[struct{}](open, close)
}

// WrapData is like [Wrap], for use with handlers that use the caller's own data.
func WrapData[T any](open, close string) HandlerData[T] {
	return func(w *WriterData[T], n Node) {
		w.Raw(open)
		w.Children(n)
		w.Raw(close)
	}
}

// WrapBlock is like [Wrap], for markup that starts a new line.
func WrapBlock(open, close string) Handler {
	return WrapBlockData[struct{}](open, close)
}

// WrapBlockData is like [WrapBlock], for use with handlers that use the caller's own data.
func WrapBlockData[T any](open, close string) HandlerData[T] {
	return func(w *WriterData[T], n Node) {
		w.Block(open, n, close)
	}
}

// Rewriter decides what to do with a URL. It returns the URL to use, or false to not use one at all. To keep the
// URL as it is, return the result of [ParsedURL.String]. The returned URL is escaped, but otherwise trusted.
type Rewriter = RewriterData[struct{}]

// RewriterData is a [Rewriter] that uses the caller's own data.
type RewriterData[T any] func(w *WriterData[T], u ParsedURL) (url string, ok bool)

// apply rewrites the result of parsing a URL.
func (f RewriterData[T]) apply(w *WriterData[T], u ParsedURL, ok bool) (url string, use bool) {
	if !ok || f == nil {
		return u.raw, ok
	}
	return f(w, u)
}

// LinkHandler returns a handler for tags like [URL], which have their target either as an option or as their contents.
// A target without a scheme is taken to be https, as [ParseLink] describes. If the URL is unsafe or rewrite turns it
// down, only the contents are shown. The same goes for a link inside a tag in [CategoryLink], or around one in
// [CategoryClickable], such as [InlineSpoiler], as clicking it must reveal the spoiler. rewrite may be nil.
//
// Custom tags that use this handler should be in [CategoryLink], so that other links inside them aren't shown as links.
func LinkHandler(rewrite Rewriter) Handler {
	return LinkHandlerData[struct{}](rewrite)
}

// LinkHandlerData is like [LinkHandler], for use with handlers that use the caller's own data.
func LinkHandlerData[T any](rewrite RewriterData[T]) HandlerData[T] {
	return func(w *WriterData[T], n Node) {
		target, ok := n.Option()
		if !ok {
			target = n.Content()
		}
		if !canLink(w, n) || w.IsInside(n.Tag()) {
			w.Children(n)
			return
		}
		u, ok := ParseLink(target)
		url, ok := rewrite.apply(w, u, ok)
		if !ok {
			w.Children(n)
			return
		}
		w.Raw(`<a href="`)
		w.Attr(url)
		w.Raw(`" rel="nofollow ugc">`)
		w.Children(n)
		w.Raw("</a>")
	}
}

// maxImageSize is the largest width or height that a post can give an image.
const maxImageSize = 9999

// ImageHandler returns a handler for tags like [Image], which have an http or https URL as their contents. If the
// URL is anything else or rewrite turns it down, it is shown as text. rewrite may be nil.
//
// The size can be set in pixels, as in [img width=100 height=50]. Either may be left out, and values that aren't whole
// numbers from 1 to 9999 are ignored.
func ImageHandler(rewrite Rewriter) Handler {
	return ImageHandlerData[struct{}](rewrite)
}

// ImageHandlerData is like [ImageHandler], for use with handlers that use the caller's own data.
func ImageHandlerData[T any](rewrite RewriterData[T]) HandlerData[T] {
	return func(w *WriterData[T], n Node) {
		u, ok := ParseURL(n.Content())
		// Images can't have a mailto URL.
		url, ok := rewrite.apply(w, u, ok && u.Scheme != "mailto")
		if !ok {
			w.Text(n.Content())
			return
		}
		w.Raw(`<img src="`)
		w.Attr(url)
		w.Raw(`" alt=""`)
		writeImageSize(w, n, "width")
		writeImageSize(w, n, "height")
		w.Raw(` loading="lazy">`)
	}
}

// writeImageSize writes n's attribute with the given name as an HTML attribute, if it is a valid size in pixels.
func writeImageSize[T any](w *WriterData[T], n Node, name string) {
	size, ok := n.IntAttr(name)
	if !ok || size < 1 || size > maxImageSize {
		return
	}
	w.Raw(" ")
	w.Raw(name)
	w.Raw(`="`)
	w.IntAttr(size)
	w.Raw(`"`)
}

// canLink reports whether n may be a link. Browsers don't allow links inside links, and clicking something like
// an inline spoiler must reveal it, not follow a link.
func canLink[T any](w *WriterData[T], n Node) bool {
	return !w.IsInsideCategory(CategoryLink) && !n.ContainsCategory(CategoryClickable)
}

func htmlEmail[T any](w *WriterData[T], n Node) {
	address, ok := n.Option()
	if !ok {
		address = n.Content()
	}
	address = strings.TrimSpace(address)
	if !isEmail(address) || !canLink(w, n) {
		w.Children(n)
		return
	}
	w.Raw(`<a href="mailto:`)
	w.Attr(address)
	w.Raw(`">`)
	w.Children(n)
	w.Raw("</a>")
}

// isEmail accepts only plain addresses, as mailto links can also set headers.
func isEmail(s string) bool {
	user, host, ok := strings.Cut(s, "@")
	return ok && user != "" && host != "" && isOnlyAlnumOr(user, ".+-_") && isOnlyAlnumOr(host, ".-")
}

func isOnlyAlnumOr(s, others string) bool {
	for i := range len(s) {
		if !isAlnum(s[i]) && strings.IndexByte(others, s[i]) < 0 {
			return false
		}
	}
	return true
}

// writeStyled wraps n in a span. value must already have been validated.
func writeStyled[T any](w *WriterData[T], property, value string, n Node) {
	w.Raw(`<span style="`)
	w.Raw(property)
	w.Attr(value)
	w.Raw(`">`)
	w.Children(n)
	w.Raw("</span>")
}

func htmlColor[T any](w *WriterData[T], n Node) {
	color, _ := n.Option()
	if !isColor(color) {
		w.Children(n)
		return
	}
	writeStyled(w, "color:", color, n)
}

// isColor accepts names, #hex, rgb() and rgba().
func isColor(s string) bool {
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		for i := range len(hex) {
			if c := hex[i] | 0x20; !isAlnum(hex[i]) || c > 'f' && c <= 'z' {
				return false
			}
		}
		return len(hex) == 3 || len(hex) == 4 || len(hex) == 6 || len(hex) == 8
	}
	if args, ok := strings.CutSuffix(s, ")"); ok {
		name, args, _ := strings.Cut(args, "(")
		if name != "rgb" && name != "rgba" || len(args) > 40 {
			return false
		}
		for i := range len(args) {
			if c := args[i]; (c < '0' || c > '9') && strings.IndexByte("., %", c) < 0 {
				return false
			}
		}
		return args != ""
	}
	for i := range len(s) {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return s != "" && len(s) <= 20
}

func htmlFont[T any](w *WriterData[T], n Node) {
	font, _ := n.Option()
	if font == "" || len(font) > 100 || !isOnlyAlnumOr(font, " -,") {
		w.Children(n)
		return
	}
	writeStyled(w, "font-family:", font, n)
}

var sizes = [...]string{"9px", "10px", "12px", "15px", "18px", "22px", "26px"}

// htmlSize accepts sizes from 1 to 7, or from 8px to 36px.
func htmlSize[T any](w *WriterData[T], n Node) {
	size, _ := n.Option()
	if len(size) == 1 && '1' <= size[0] && size[0] <= '7' {
		writeStyled(w, "font-size:", sizes[size[0]-'1'], n)
		return
	}
	if px, ok := strings.CutSuffix(size, "px"); ok && len(px) <= 2 && isOnlyAlnumOr(px, "") {
		if v, err := strconv.ParseUint(px, 10, 8); err == nil && 8 <= v && v <= 36 {
			writeStyled(w, "font-size:", size, n)
			return
		}
	}
	w.Children(n)
}

func htmlList[T any](w *WriterData[T], n Node) {
	opener := "<ul>"
	closer := "</ul>"
	switch kind, _ := n.Option(); kind {
	case "1":
		opener = "<ol>"
		closer = "</ol>"
	case "a":
		opener = `<ol type="a">`
		closer = "</ol>"
	case "A":
		opener = `<ol type="A">`
		closer = "</ol>"
	case "i":
		opener = `<ol type="i">`
		closer = "</ol>"
	case "I":
		opener = `<ol type="I">`
		closer = "</ol>"
	}
	w.Block(opener, n, closer)
}

func htmlQuote[T any](w *WriterData[T], n Node) {
	w.Edge()
	w.Raw("<blockquote>")
	if source, _ := n.Option(); source != "" {
		w.Raw("<cite>")
		w.Text(source)
		w.Text(" said:")
		w.Raw("</cite>")
	}
	w.Block("<div>", n, "</div>")
	w.Raw("</blockquote>")
	w.Edge()
}

func htmlSpoiler[T any](w *WriterData[T], n Node) {
	w.Edge()
	w.Raw("<details><summary>")
	w.Text("Spoiler")
	if title, _ := n.Option(); title != "" {
		w.Text(": ")
		w.Text(title)
	}
	w.Raw("</summary>")
	w.Block("<div>", n, "</div>")
	w.Raw("</details>")
	w.Edge()
}

func htmlInlineSpoiler[T any](w *WriterData[T], n Node) {
	if w.IsInside(InlineSpoiler.Name) {
		// Already hidden by the outer one.
		w.Children(n)
		return
	}
	w.Raw(`<label class="bbcode-spoiler"><input type="radio" aria-label="Show spoiler"><span><span>`)
	w.Children(n)
	w.Raw("</span></span></label>")
}

func htmlCode[T any](w *WriterData[T], n Node) {
	language, _ := n.Option()
	if strings.EqualFold(language, "rich") {
		w.Block("<pre><code>", n, "</code></pre>")
		return
	}
	w.Edge()
	w.Raw("<pre><code")
	if language != "" && len(language) <= 32 && isOnlyAlnumOr(language, "+#-_.") {
		w.Raw(` class="language-`)
		w.Attr(language)
		w.Raw(`"`)
	}
	w.Raw(">")
	w.Verbatim(trimLine(n.Content()))
	w.Raw("</code></pre>")
	w.Edge()
}

// trimLine removes one line break from each end of s.
func trimLine(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "\r"), "\n")
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
}

func htmlIndent[T any](w *WriterData[T], n Node) {
	open := `<div style="margin-left:20px">`
	if level, _ := n.Option(); len(level) == 1 && '2' <= level[0] && level[0] <= '5' {
		open = [...]string{
			`<div style="margin-left:40px">`, `<div style="margin-left:60px">`,
			`<div style="margin-left:80px">`, `<div style="margin-left:100px">`,
		}[level[0]-'2']
	}
	w.Block(open, n, "</div>")
}

// Browsers move anything misplaced in a table out of it, and could even end a table that the page itself uses for
// layout. So only valid structure is output: other contents of tables and rows are dropped, and rows and cells outside
// a table just show their contents.

func htmlTable[T any](w *WriterData[T], n Node) {
	writeOnly(w, n, "<table>", "</table>", TableRow.Name, TableRow.Name)
}

func htmlTableRow[T any](w *WriterData[T], n Node) {
	if w.Parent(0) != Table.Name {
		w.Children(n)
		return
	}
	writeOnly(w, n, "<tr>", "</tr>", TableHeader.Name, TableCell.Name)
}

func htmlTableCell[T any](open, close string) HandlerData[T] {
	return func(w *WriterData[T], n Node) {
		if w.Parent(0) != TableRow.Name || w.Parent(1) != Table.Name {
			w.Children(n)
			return
		}
		w.Block(open, n, close)
	}
}

// writeOnly renders n as a block with just those children that have tag a or b.
func writeOnly[T any](w *WriterData[T], n Node, open, close, a, b string) {
	w.Edge()
	w.Raw(open)
	w.Edge()
	for c := range n.Children() {
		if w.truncated {
			break
		}
		if t := c.Tag(); (t == a || t == b) && !c.isDangling() {
			w.Node(c)
		}
	}
	w.Edge()
	w.Raw(close)
	w.Edge()
}

func htmlHeading[T any](w *WriterData[T], n Node) {
	if w.IsInsideCategory(CategoryHeading) {
		// Not allowed by browsers.
		w.Children(n)
		return
	}
	switch level, _ := n.Option(); level {
	case "1":
		w.Block("<h2>", n, "</h2>")
	case "2":
		w.Block("<h3>", n, "</h3>")
	case "3":
		w.Block("<h4>", n, "</h4>")
	default:
		w.Children(n)
	}
}
