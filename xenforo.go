package bbcode

import (
	"bytes"
	"strconv"
	"strings"
	"sync"
)

// MediaFunc renders an embed for a [MEDIA=site]id[/MEDIA] tag. id has been
// checked to contain only [A-Za-z0-9_.:-] characters. Returning ok=false
// renders the tag as text.
type MediaFunc func(dst []byte, id []byte) (out []byte, ok bool)

// XenForoOptions configures the XenForo-compatible tag set. The zero value
// gives sensible defaults.
type XenForoOptions struct {
	Options

	// LinkRel and LinkTarget are applied to [URL] and [EMAIL] links.
	// Defaults: "nofollow ugc noopener" and "_blank". Set to "-" to omit.
	LinkRel    string
	LinkTarget string

	// URLSchemes lists the schemes allowed in [URL] links. Default: http,
	// https, ftp. Schemeless links get "http://" prepended (except for
	// relative paths beginning with '/', '#' or '?').
	URLSchemes []string

	// UserURL appends the profile URL for [USER=id]. id is all digits.
	// Default: "/members/{id}/".
	UserURL func(dst []byte, id []byte) []byte

	// Attachment renders [ATTACH]id[/ATTACH]. id is all digits; full is true
	// for [ATTACH=full] or type="full"; alt is the alt attribute, if any.
	// Default: a "View attachment {id}" link to AttachmentURL.
	Attachment func(dst []byte, id []byte, full bool, alt []byte) ([]byte, bool)

	// AttachmentURL is the URL prefix for the default Attachment renderer.
	// Default: "/attachments/".
	AttachmentURL string

	// Gallery renders [GALLERY=option]content[/GALLERY]. If nil, gallery
	// tags are rendered as text (as XenForo does for unknown items).
	Gallery func(dst []byte, option, content []byte) ([]byte, bool)

	// Media maps lowercase site names to embed renderers. Defaults cover
	// youtube, vimeo and dailymotion. Unknown sites are rendered as text.
	Media map[string]MediaFunc

	// ExtraTags are added to (and may not duplicate) the standard set.
	ExtraTags []TagDef
}

var defaultXenForo = sync.OnceValue(func() *Processor { return NewXenForo(XenForoOptions{}) })

// XenForo returns a shared Processor for the XenForo tag set with default
// options.
func XenForo() *Processor { return defaultXenForo() }

// NewXenForo returns a Processor for the XenForo BB code tag set. It panics
// if ExtraTags are invalid.
func NewXenForo(o XenForoOptions) *Processor {
	p, err := New(XenForoTags(o), o.Options)
	if err != nil {
		panic(err)
	}
	return p
}

// XenForoTags returns the XenForo BB code tag definitions, for use with
// New, possibly after modification.
func XenForoTags(o XenForoOptions) []TagDef {
	if o.LinkRel == "" {
		o.LinkRel = "nofollow ugc noopener"
	}
	if o.LinkTarget == "" {
		o.LinkTarget = "_blank"
	}
	if o.URLSchemes == nil {
		o.URLSchemes = []string{"http", "https", "ftp"}
	}
	schemes := make([]string, len(o.URLSchemes))
	for i, s := range o.URLSchemes {
		schemes[i] = strings.ToLower(s)
	}
	if o.UserURL == nil {
		o.UserURL = func(dst, id []byte) []byte {
			dst = append(dst, "/members/"...)
			dst = append(dst, id...)
			return append(dst, '/')
		}
	}
	if o.AttachmentURL == "" {
		o.AttachmentURL = "/attachments/"
	}
	if o.Attachment == nil {
		base := o.AttachmentURL
		o.Attachment = func(dst, id []byte, full bool, alt []byte) ([]byte, bool) {
			dst = append(dst, `<a href="`...)
			dst = AppendAttr(dst, []byte(base))
			dst = append(dst, id...)
			dst = append(dst, `/" class="bbAttachment">View attachment `...)
			dst = append(dst, id...)
			return append(dst, "</a>"...), true
		}
	}
	if o.Media == nil {
		o.Media = DefaultMedia()
	}

	var linkAttrs []byte
	if o.LinkRel != "-" {
		linkAttrs = append(linkAttrs, ` rel="`...)
		linkAttrs = AppendAttr(linkAttrs, []byte(o.LinkRel))
		linkAttrs = append(linkAttrs, '"')
	}
	if o.LinkTarget != "-" {
		linkAttrs = append(linkAttrs, ` target="`...)
		linkAttrs = AppendAttr(linkAttrs, []byte(o.LinkTarget))
		linkAttrs = append(linkAttrs, '"')
	}
	links := []string{"url", "email", "user"}

	tags := []TagDef{
		simple("b", "<b>", "</b>"),
		simple("i", "<i>", "</i>"),
		simple("u", "<u>", "</u>"),
		simple("s", "<s>", "</s>"),
		{
			Name: "color",
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				c := t.Option()
				if !validColor(c) {
					return dst, false
				}
				dst = append(dst, `<span style="color: `...)
				dst = append(dst, c...)
				return append(dst, `">`...), true
			},
			Close: closeStr("</span>"),
		},
		{
			Name: "font",
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				f := t.Option()
				if !validFont(f) {
					return dst, false
				}
				dst = append(dst, `<span style="font-family: '`...)
				dst = append(dst, f...)
				return append(dst, `'">`...), true
			},
			Close: closeStr("</span>"),
		},
		{
			Name: "size",
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				px, ok := fontSize(t.Option())
				if !ok {
					return dst, false
				}
				dst = append(dst, `<span style="font-size: `...)
				dst = strconv.AppendInt(dst, int64(px), 10)
				return append(dst, `px">`...), true
			},
			Close: closeStr("</span>"),
		},
		{
			Name:        "url",
			NotInside:   links,
			ContentFunc: rawUnlessOption,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				u, text := t.Option(), t.Content()
				if u == nil {
					u = trimSpace(text)
				}
				start := len(dst)
				dst = append(dst, `<a href="`...)
				dst, ok := appendURL(dst, u, schemes)
				if !ok {
					return dst[:start], false
				}
				dst = append(dst, `" class="link link--external"`...)
				dst = append(dst, linkAttrs...)
				dst = append(dst, '>')
				if t.Option() == nil {
					dst = AppendEscaped(dst, trimSpace(text), true)
				}
				return dst, true
			},
			Close: closeStr("</a>"),
		},
		{
			Name:        "email",
			NotInside:   links,
			ContentFunc: rawUnlessOption,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				addr := t.Option()
				if addr == nil {
					addr = trimSpace(t.Content())
				}
				if !validEmail(addr) {
					return dst, false
				}
				dst = append(dst, `<a href="mailto:`...)
				dst = AppendAttr(dst, addr)
				dst = append(dst, '"')
				dst = append(dst, linkAttrs...)
				dst = append(dst, '>')
				if t.Option() == nil {
					dst = AppendEscaped(dst, addr, true)
				}
				return dst, true
			},
			Close: closeStr("</a>"),
		},
		{
			Name:      "user",
			NotInside: links,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				id := t.Option()
				if !allDigits(id) {
					return dst, false
				}
				dst = append(dst, `<a href="`...)
				dst = o.UserURL(dst, id)
				dst = append(dst, `" class="username" data-user-id="`...)
				dst = append(dst, id...)
				return append(dst, `">`...), true
			},
			Close: closeStr("</a>"),
		},
		{
			Name:    "img",
			Content: ContentRaw,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				start := len(dst)
				dst = append(dst, `<img src="`...)
				dst, ok := appendURL(dst, trimSpace(t.Content()), imageSchemes)
				if !ok {
					return dst[:start], false
				}
				dst = append(dst, `" class="bbImage" loading="lazy" alt="`...)
				if alt, ok := t.Attr("alt"); ok {
					dst = AppendAttr(dst, alt)
				}
				dst = append(dst, '"')
				if w, ok := t.Attr("width"); ok && validDimension(w) {
					dst = append(dst, ` style="width: `...)
					dst = append(dst, w...)
					if allDigits(w) {
						dst = append(dst, "px"...)
					}
					dst = append(dst, '"')
				}
				return append(dst, " />"...), true
			},
		},
		{
			Name:    "media",
			Content: ContentRaw,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				site := t.Option()
				id := trimSpace(t.Content())
				if len(site) == 0 || len(site) > 32 || !validMediaID(id) {
					return dst, false
				}
				var buf [32]byte
				for i, c := range site {
					buf[i] = lower(c)
				}
				f := o.Media[string(buf[:len(site)])]
				if f == nil {
					return dst, false
				}
				start := len(dst)
				dst, ok := f(dst, id)
				if !ok {
					return dst[:start], false
				}
				return dst, true
			},
		},
		{
			Name:      "list",
			Block:     true,
			Container: true, StrayOpen: "<li>", StrayClose: "</li>",
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				typ, ok := listType(t)
				if !ok {
					return dst, false
				}
				if typ == 0 {
					return append(dst, "<ul>"...), true
				}
				if typ == '1' {
					return append(dst, "<ol>"...), true
				}
				dst = append(dst, `<ol type="`...)
				dst = append(dst, typ)
				return append(dst, `">`...), true
			},
			Close: func(dst []byte, t TagInfo) []byte {
				if typ, _ := listType(t); typ == 0 {
					return append(dst, "</ul>"...)
				}
				return append(dst, "</ol>"...)
			},
		},
		{
			Name:      "*",
			Block:     true,
			AutoClose: true,
			Parents:   []string{"list"},
			Open:      openStr("<li>"),
			Close:     closeStr("</li>"),
		},
		align("left"), align("center"), align("right"), align("justify"),
		{
			Name:  "quote",
			Block: true,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				dst = append(dst, `<blockquote class="bbCodeBlock bbCodeBlock--quote">`...)
				if name := quoteName(t.Option()); len(name) > 0 {
					dst = append(dst, `<div class="bbCodeBlock-title">`...)
					dst = AppendEscaped(dst, name, false)
					dst = append(dst, ` said:</div>`...)
				}
				return append(dst, `<div class="bbCodeBlock-content">`...), true
			},
			Close: closeStr("</div></blockquote>"),
		},
		{
			Name:  "spoiler",
			Block: true,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				dst = append(dst, `<details class="bbCodeSpoiler"><summary>Spoiler`...)
				if title := t.Option(); len(title) > 0 {
					dst = append(dst, ": "...)
					dst = AppendEscaped(dst, title, false)
				}
				return append(dst, `</summary><div class="bbCodeSpoiler-content">`...), true
			},
			Close: closeStr("</div></details>"),
		},
		simple("ispoiler", `<span class="bbCodeInlineSpoiler">`, "</span>"),
		{
			Name:         "code",
			Block:        true,
			Preformatted: true,
			ContentFunc:  verbatimUnlessRich,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				lang := t.Option()
				if !validLang(lang) {
					lang = nil
				}
				dst = append(dst, `<div class="bbCodeBlock bbCodeBlock--code"><div class="bbCodeBlock-title">`...)
				dst = append(dst, langTitle(lang)...)
				dst = append(dst, `:</div><pre class="bbCodeCode"><code`...)
				if len(lang) > 0 && !equalFold(lang, "rich") {
					dst = append(dst, ` class="language-`...)
					dst = appendLower(dst, lang)
					dst = append(dst, '"')
				}
				return append(dst, '>'), true
			},
			Close: closeStr("</code></pre></div>"),
		},
		{
			Name:        "icode",
			ContentFunc: verbatimUnlessRich,
			Open:        openStr(`<code class="bbCodeInline">`),
			Close:       closeStr("</code>"),
		},
		{
			Name:  "indent",
			Block: true,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				n := 1
				if opt := t.Option(); opt != nil {
					v, ok := smallInt(opt)
					if !ok || v < 1 || v > 10 {
						return dst, false
					}
					n = v
				}
				dst = append(dst, `<div style="margin-left: `...)
				dst = strconv.AppendInt(dst, int64(20*n), 10)
				return append(dst, `px">`...), true
			},
			Close: closeStr("</div>"),
		},
		{
			Name:      "table",
			Block:     true,
			Container: true, StrayOpen: "<tr><td>", StrayClose: "</td></tr>",
			Open:  openStr(`<div class="bbTable"><table>`),
			Close: closeStr("</table></div>"),
		},
		{
			Name:      "tr",
			Block:     true,
			Container: true, StrayOpen: "<td>", StrayClose: "</td>",
			Parents: []string{"table"},
			Open:    openStr("<tr>"),
			Close:   closeStr("</tr>"),
		},
		{Name: "th", Block: true, Parents: []string{"tr"}, Open: openStr("<th>"), Close: closeStr("</th>")},
		{Name: "td", Block: true, Parents: []string{"tr"}, Open: openStr("<td>"), Close: closeStr("</td>")},
		{
			Name:  "heading",
			Block: true,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				opt := t.Option()
				if len(opt) != 1 || opt[0] < '1' || opt[0] > '3' {
					return dst, false
				}
				dst = append(dst, "<h"...)
				dst = append(dst, opt[0]+1)
				return append(dst, ` class="bbHeading">`...), true
			},
			Close: func(dst []byte, t TagInfo) []byte {
				dst = append(dst, "</h"...)
				dst = append(dst, t.Option()[0]+1)
				return append(dst, '>')
			},
		},
		{Name: "plain", Content: ContentVerbatim},
		{
			Name:    "attach",
			Content: ContentRaw,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				id := trimSpace(t.Content())
				if !allDigits(id) {
					return dst, false
				}
				full := equalFold(t.Option(), "full")
				if typ, ok := t.Attr("type"); ok && equalFold(typ, "full") {
					full = true
				}
				alt, _ := t.Attr("alt")
				start := len(dst)
				dst, ok := o.Attachment(dst, id, full, alt)
				if !ok {
					return dst[:start], false
				}
				return dst, true
			},
		},
		{
			Name:    "gallery",
			Content: ContentRaw,
			Open: func(dst []byte, t TagInfo) ([]byte, bool) {
				if o.Gallery == nil || !t.HasOption() {
					return dst, false
				}
				start := len(dst)
				dst, ok := o.Gallery(dst, t.Option(), t.Content())
				if !ok {
					return dst[:start], false
				}
				return dst, true
			},
		},
	}
	return append(tags, o.ExtraTags...)
}

func openStr(s string) OpenFunc {
	return func(dst []byte, _ TagInfo) ([]byte, bool) { return append(dst, s...), true }
}

func closeStr(s string) CloseFunc {
	return func(dst []byte, _ TagInfo) []byte { return append(dst, s...) }
}

// simple defines an inline tag that takes no option.
func simple(name, open, close string) TagDef {
	return TagDef{
		Name: name,
		Open: func(dst []byte, t TagInfo) ([]byte, bool) {
			if t.HasOption() {
				return dst, false
			}
			return append(dst, open...), true
		},
		Close: closeStr(close),
	}
}

func align(name string) TagDef {
	open := `<div style="text-align: ` + name + `">`
	return TagDef{Name: name, Block: true, Open: openStr(open), Close: closeStr("</div>")}
}

func rawUnlessOption(opt []byte) ContentMode {
	if opt == nil {
		return ContentRaw
	}
	return ContentParse
}

func verbatimUnlessRich(opt []byte) ContentMode {
	if equalFold(opt, "rich") {
		return ContentParse
	}
	return ContentVerbatim
}

func listType(t TagInfo) (byte, bool) {
	opt := t.Option()
	if opt == nil {
		return 0, true
	}
	if len(opt) == 1 {
		switch opt[0] {
		case '1', 'a', 'A', 'i', 'I':
			return opt[0], true
		}
	}
	return 0, false
}

// smallInt parses a decimal integer of at most 6 digits.
func smallInt(s []byte) (int, bool) {
	if len(s) == 0 || len(s) > 6 {
		return 0, false
	}
	v := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

func allDigits(s []byte) bool {
	if len(s) == 0 || len(s) > 20 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isAlpha(c byte) bool  { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isAlnum(c byte) bool  { return isAlpha(c) || isDigit(c) }
func isHexDig(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// validColor accepts named colors, #rgb[a] / #rrggbb[aa] and
// rgb()/rgba()/hsl()/hsla() with numeric arguments.
func validColor(c []byte) bool {
	if len(c) == 0 || len(c) > 64 {
		return false
	}
	if c[0] == '#' {
		h := c[1:]
		switch len(h) {
		case 3, 4, 6, 8:
		default:
			return false
		}
		for _, x := range h {
			if !isHexDig(x) {
				return false
			}
		}
		return true
	}
	if i := bytes.IndexByte(c, '('); i >= 0 {
		fn := c[:i]
		if !(equalFold(fn, "rgb") || equalFold(fn, "rgba") || equalFold(fn, "hsl") || equalFold(fn, "hsla")) {
			return false
		}
		args := c[i+1:]
		if len(args) == 0 || args[len(args)-1] != ')' {
			return false
		}
		for _, x := range args[:len(args)-1] {
			if !(isDigit(x) || x == '.' || x == ',' || x == '%' || x == ' ' || x == '/') {
				return false
			}
		}
		return true
	}
	for _, x := range c {
		if !isAlpha(x) {
			return false
		}
	}
	return true
}

func validFont(f []byte) bool {
	if len(f) == 0 || len(f) > 64 {
		return false
	}
	for _, x := range f {
		if !(isAlnum(x) || x == ' ' || x == '-' || x == '_') {
			return false
		}
	}
	return true
}

// xfSizes maps [SIZE=1] to [SIZE=7] to pixel sizes, as XenForo does.
var xfSizes = [8]int{0, 9, 10, 12, 15, 18, 22, 26}

func fontSize(opt []byte) (int, bool) {
	if len(opt) == 1 && opt[0] >= '1' && opt[0] <= '7' {
		return xfSizes[opt[0]-'0'], true
	}
	if len(opt) > 2 && equalFold(opt[len(opt)-2:], "px") {
		n := opt[:len(opt)-2]
		if v, ok := smallInt(n); ok && v >= 6 && v <= 72 {
			return v, true
		}
	}
	return 0, false
}

func validDimension(w []byte) bool {
	n := w
	if len(n) > 2 && equalFold(n[len(n)-2:], "px") {
		n = n[:len(n)-2]
	} else if len(n) > 1 && n[len(n)-1] == '%' {
		n = n[:len(n)-1]
	}
	return allDigits(n) && len(n) <= 5
}

func validEmail(a []byte) bool {
	if len(a) < 3 || len(a) > 254 {
		return false
	}
	at := bytes.IndexByte(a, '@')
	if at <= 0 || at == len(a)-1 || bytes.IndexByte(a[at+1:], '@') >= 0 {
		return false
	}
	for _, c := range a {
		if c <= ' ' || c >= 0x7f {
			return false
		}
		switch c {
		case '<', '>', '"', '\'', '(', ')', '[', ']', '\\', ',', ';', ':', '`':
			return false
		}
	}
	return true
}

func validMediaID(id []byte) bool {
	if len(id) == 0 || len(id) > 256 {
		return false
	}
	for _, c := range id {
		if !(isAlnum(c) || c == '_' || c == '-' || c == '.' || c == ':') {
			return false
		}
	}
	return true
}

func validLang(l []byte) bool {
	if len(l) == 0 || len(l) > 32 {
		return false
	}
	for _, c := range l {
		if !(isAlnum(c) || c == '_' || c == '-' || c == '+' || c == '#' || c == '.') {
			return false
		}
	}
	return true
}

var langTitles = []struct{ name, title string }{
	{"rich", "Rich (BB code)"},
	{"php", "PHP"},
	{"javascript", "JavaScript"},
	{"js", "JavaScript"},
	{"html", "HTML"},
	{"css", "CSS"},
	{"sql", "SQL"},
	{"xml", "XML"},
	{"json", "JSON"},
	{"python", "Python"},
	{"go", "Go"},
	{"c", "C"},
	{"cpp", "C++"},
	{"c++", "C++"},
	{"csharp", "C#"},
	{"java", "Java"},
	{"bash", "Bash"},
	{"shell", "Shell"},
}

func langTitle(lang []byte) string {
	for _, l := range langTitles {
		if equalFold(lang, l.name) {
			return l.title
		}
	}
	return "Code"
}

// quoteName extracts the display name from a quote option such as
// `Name, post: 123, member: 45`.
func quoteName(opt []byte) []byte {
	for i := 0; i+2 < len(opt); i++ {
		if opt[i] != ',' || opt[i+1] != ' ' {
			continue
		}
		j := i + 2
		for j < len(opt) && isAlpha(opt[j]) {
			j++
		}
		if j > i+2 && j < len(opt) && opt[j] == ':' {
			return trimSpace(opt[:i])
		}
	}
	return opt
}

var imageSchemes = []string{"http", "https"}

// appendURL validates u and appends it, attribute-escaped, to dst. URLs
// with a scheme must use one of schemes; schemeless URLs are made absolute
// with "http://" unless they are relative paths.
func appendURL(dst, u []byte, schemes []string) ([]byte, bool) {
	if len(u) == 0 || len(u) > 8192 {
		return dst, false
	}
	for _, c := range u {
		if c <= ' ' || c == 0x7f {
			return dst, false
		}
	}
	switch u[0] {
	case '/', '#', '?':
		return AppendAttr(dst, u), true
	}
	// scheme = ALPHA *( ALPHA / DIGIT / "+" / "-" / "." ) ":"
	hasScheme := false
	if isAlpha(u[0]) {
		i := 1
		for i < len(u) && (isAlnum(u[i]) || u[i] == '+' || u[i] == '-' || u[i] == '.') {
			i++
		}
		if i < len(u) && u[i] == ':' {
			scheme := u[:i]
			if bytes.IndexByte(scheme, '.') < 0 { // "example.com:8080" is a host, not a scheme
				hasScheme = true
				ok := false
				for _, s := range schemes {
					if equalFold(scheme, s) {
						ok = true
						break
					}
				}
				if !ok {
					return dst, false
				}
				rest := u[i+1:]
				if len(rest) == 0 {
					return dst, false
				}
				if equalFold(scheme, "http") || equalFold(scheme, "https") || equalFold(scheme, "ftp") {
					// hierarchical: require "//host"
					if len(rest) < 3 || rest[0] != '/' || rest[1] != '/' || !isAlnum(rest[2]) && rest[2] != '[' {
						return dst, false
					}
				}
			}
		}
	}
	if !hasScheme {
		if !isAlnum(u[0]) {
			return dst, false
		}
		dst = append(dst, "http://"...)
	}
	return AppendAttr(dst, u), true
}

// DefaultMedia returns the default [MEDIA] site renderers.
func DefaultMedia() map[string]MediaFunc {
	return map[string]MediaFunc{
		"youtube": func(dst, id []byte) ([]byte, bool) {
			vid, start, _ := bytes.Cut(id, []byte{':'})
			if len(vid) == 0 || bytes.IndexByte(vid, '.') >= 0 {
				return dst, false
			}
			dst = append(dst, `<div class="bbMediaWrapper"><iframe src="https://www.youtube-nocookie.com/embed/`...)
			dst = append(dst, vid...)
			if allDigits(start) {
				dst = append(dst, "?start="...)
				dst = append(dst, start...)
			}
			return append(dst, `" loading="lazy" allowfullscreen></iframe></div>`...), true
		},
		"vimeo":       iframeEmbed("https://player.vimeo.com/video/"),
		"dailymotion": iframeEmbed("https://www.dailymotion.com/embed/video/"),
	}
}

func iframeEmbed(prefix string) MediaFunc {
	return func(dst, id []byte) ([]byte, bool) {
		dst = append(dst, `<div class="bbMediaWrapper"><iframe src="`...)
		dst = append(dst, prefix...)
		dst = append(dst, id...)
		return append(dst, `" loading="lazy" allowfullscreen></iframe></div>`...), true
	}
}
