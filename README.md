# fast-bbcode

A safe, nice-to-use and extensible BBCode library for Go. It's also 
[one of the fastest in the world](https://github.com/termermc/bbcode-benchmarks).

Get it:

```sh
go get pkg.termer.net/fast-bbcode
```

## Features

 - Safe HTML rendering or plaintext rendering for previews and notifications
 - Extensible parser and renderer with custom tag support
 - Built-in support for most [XenForo tags](https://xenforo.com/community/help/bb-codes/) with included CSS
 - Exclude certain tags or only use a subset of tags
 - Override rendering for built-in tags
 - Standalone parser, which can be used for finding tags without rendering (such as for finding mentioned users)
 - Tolerance for bad input, anything it doesn't understand is included verbatim (HTML sanitization still applies)
 - Reuses its memory between posts, so rendering many posts is extremely fast

## Getting started

Choose your tags and handlers once, as package-level variables, and render with them from anywhere:

```go
import "pkg.termer.net/fast-bbcode"

var tags = bbcode.MustTagSet(bbcode.AllTags()...)
var html = bbcode.NewRendererPool(bbcode.Config{
	Handlers: bbcode.HTMLHandlers(),
})

func renderPost(src string) string {
	return html.Render(src, tags)
}
```

```go
renderPost("[b]Hello[/b], [url=example.com]world[/url]!")
```

...returns:

```html
<strong>Hello</strong>, <a href="https://example.com" rel="nofollow ugc">world</a>!
```

The output is escaped, so it's safe to put in a page. With `html/template`, pass it as `template.HTML`. Put it in an
element with the class `bbcode`, and serve the stylesheet in `bbcode.CSS` to style it. The stylesheet is needed for
spoilers to hide their contents.

The page must be UTF-8 and say so, such as with the header `Content-Type: text/html; charset=utf-8`. In other encodings,
escaping may not be enough to make text safe.

Everything here is safe to use from many goroutines at once.

## Choosing tags

A `TagSet` is the list of tags that are recognized. Anything else in square brackets is shown as text.

Start from every built-in tag and remove the ones you don't want:

```go
var postTags = bbcode.MustTagSet(bbcode.AllTags()...).
	MustWithout(bbcode.User, bbcode.Media, bbcode.Attach, bbcode.Gallery)
```

Or list exactly the tags you want, which is safer for places where you want to keep things simple, since new versions
of this package may add tags:

```go
var signatureTags = bbcode.MustTagSet(bbcode.Bold, bbcode.Italic, bbcode.URL)
```

Sets can be built from each other, so different parts of a site can allow different things:

```go
var commentTags = postTags.
	MustWithout(bbcode.Image, bbcode.Table, bbcode.TableRow, bbcode.TableHeader, bbcode.TableCell, bbcode.Heading)
```

### Adding your own tags

A tag is a `Tag` value. The built-in ones, such as `bbcode.Bold`, are no different from your own, so you can use them
together:

```go
var (
	mentionTag = bbcode.Tag{Name: "mention", Category: bbcode.CategoryLink}

	// The content of a `[youtube]` is a video ID, not BBCode, so its content should be passed to the renderer raw.
	youtubeTag = bbcode.Tag{Name: "youtube", Content: bbcode.ContentRaw}
)

var chatTags = bbcode.MustTagSet(bbcode.Bold, bbcode.Italic, mentionTag)
```

Add tags to an existing set with `MustWith`:

```go
var postTags = bbcode.MustTagSet(bbcode.AllTags()...).
	MustWith(mentionTag, youtubeTag)
```

To change how a tag is parsed, modify a copy of it, and use that in place of the original:

```go
func rawQuote() bbcode.Tag {
	t := bbcode.Quote
	t.Content = bbcode.ContentRaw
	return t
}

var rawQuoteTags = postTags.MustWithout(bbcode.Quote).MustWith(rawQuote())
```

### Tag categories

Some tags can't be inside each other. For example, browsers don't allow links inside links. The built-in handlers
recognize such tags by their category, so give your own tags the ones that apply:

```go
bbcode.Tag{Name: "link", Category: bbcode.CategoryLink}
```

| Category            | For tags that             | Effect in the built-in handlers               | Built-in tags  |
|---------------------|---------------------------|-----------------------------------------------|----------------|
| `CategoryLink`      | are shown as links        | Links inside them only show their contents    | `url`, `email` |
| `CategoryClickable` | do something when clicked | Links around them only show their contents    | `ispoiler`     |
| `CategoryHeading`   | are shown as headings     | Headings inside them only show their contents | `heading`      |

Categories are bit flags, so a tag can have several, such as `CategoryLink | CategoryHeading`. The lower 32 bits are
reserved for this package. The upper 32 are yours, starting from `CategoryCustom`, to make rules of your own:

```go
const (
	CategoryGame bbcode.TagCategory = bbcode.CategoryCustom << iota
	CategoryEmbed
)

var (
	diceTag = bbcode.Tag{Name: "dice", Category: CategoryGame}
	pollTag = bbcode.Tag{Name: "poll", Category: CategoryGame | CategoryEmbed}
)

// Games can't be inside each other.
func renderDice(w *bbcode.Writer, n bbcode.Node) {
	if w.IsInsideCategory(CategoryGame) {
		w.Children(n)
		return
	}
	w.Raw(`<span class="dice">`)
	w.Children(n)
	w.Raw("</span>")
}
```

`IsInsideCategory` and `ContainsCategory` are also available on nodes. Given several categories, they look for tags in
any of them.

## Changing how tags look

Each tag is rendered by a handler. `HTMLHandlers` implements renderers for all built-in tags.
Existing renderers like `HTMLHandlers` can be extended using `With`:

```go
var handlers = bbcode.HTMLHandlers().
	With(bbcode.Bold, bbcode.Wrap("<b>", "</b>")).
	With(youtubeTag, renderYouTube)

func renderYouTube(w *bbcode.Writer, n bbcode.Node) {
	w.Raw(`<a class="video" href="https://www.youtube.com/watch?v=`)
	w.Attr(n.Content())
	w.Raw(`">Watch on YouTube</a>`)
}
```

A handler writes to a `Writer`:

- `w.Raw` writes raw output, unescaped. Never use it for user input.
- `w.Text` writes text, escaped. Suitable for user input.
- `w.Attr` writes the value of an HTML attribute, escaped. `w.IntAttr` and `w.FloatAttr` do the same for
  integers and floats.
- `w.Children(n)` writes the tag's contents, rendered with their own handlers. Leave it out to drop them.
- `w.AsWritten(n)` shows the tag as the user typed it, escaped. It's useful as a fallback when a tag isn't valid.
- `w.Block(open, n, close)` writes the tag's contents with markup around them that starts a new line, such as a `<div>`.

It reads the tag from a `Node`: `n.Option()` is the value in `[tag=value]`, `n.Attr("name")` the value in
`[tag name=value]`, and `n.Content()` the source of its contents. `n.IntAttr("name")` only accepts integers,
and `n.FloatAttr("name")` only decimal numbers.

`Wrap` and `WrapBlock` make handlers that put fixed markup around a tag's contents, and `Omit` hides a tag completely.

### Reusing handlers

`Get` returns the handler for a tag. Use it to give one tag's handler to another, or to fall back to the original when
you replace it:

```go
var colourTag = bbcode.Tag{Name: "colour"}

var base = bbcode.HTMLHandlers()
var baseQuote = base.Get(bbcode.Quote)

var handlers = base.
	With(colourTag, base.Get(bbcode.Color)).
	With(bbcode.Quote, func(w *bbcode.Writer, n bbcode.Node) {
		if source, _ := n.Option(); source == "staff" {
			w.Block(`<div class="staff-note">`, n, "</div>")
			return
		}
		baseQuote(w, n)
	})
```

### Tags that only accept certain children

`w.Node` writes a single child, so a handler can choose which ones to show, as `[table]` does with its rows:

```go
func renderGallery(w *bbcode.Writer, n bbcode.Node) {
	w.Raw("<ul>")
	for child := range n.Children() {
		if w.IsTruncated() {
			break
		}
		if child.Tag() == bbcode.Image.Name && !child.IsDangling() {
			w.Raw("<li>")
			w.Node(child)
			w.Raw("</li>")
		}
	}
	w.Raw("</ul>")
}
```

`w.IsTruncated` is true once the output has reached `MaxLen`, after which only markup is written. `IsDangling` is true
for a tag with neither contents nor a closing tag, such as a `[b]` at the end of a post, which is shown as text.

### Providing custom data for rendering

Handlers often need to know something about the page, such as the names of users. For that, use the versions of the
types and functions that end in `Data`, with the type of your data. Each render is then given a value of that type,
which handlers can use as `w.Data`:

```go
type PageData struct {
	Users map[string]string // usernames by ID
}

func renderMention(w *bbcode.WriterData[PageData], n bbcode.Node) {
	id, _ := n.Option()
	name, ok := w.Data.Users[id]
	if !ok {
		w.AsWritten(n)
		return
	}
	if w.IsInsideCategory(bbcode.CategoryLink) {
		// Links can't be inside each other.
		w.Text("@" + name)
		return
	}
	w.Raw(`<a href="/users/`)
	w.Attr(id)
	w.Raw(`">@`)
	w.Text(name)
	w.Raw(`</a>`)
}

var html = bbcode.NewRendererPoolData(bbcode.ConfigData[PageData]{
	Handlers: bbcode.HTMLHandlersData[PageData]().With(mentionTag, renderMention),
})
```

Then `html.Render("Thanks [mention=42]joe[/mention]!", postTags, data)` links to joe's profile, using the name
you know rather than the one in the post.

Everything that deals with handlers has a `Data` version that works the same way, such as `WrapData[PageData]` for
`Wrap`. `Omit` works with both.

### Starting from scratch

If your site's BBCode is very different from what's built-in, use only your own tags and handlers:

```go
var (
	shoutTag   = bbcode.Tag{Name: "shout"}
	whisperTag = bbcode.Tag{Name: "whisper"}
)

var siteTags = bbcode.MustTagSet(shoutTag, whisperTag)

var siteHTML = bbcode.EmptyHTMLHandlers().
	With(shoutTag, bbcode.Wrap("<strong>", "</strong>")).
	With(whisperTag, bbcode.Wrap("<small>", "</small>"))

var siteText = bbcode.EmptyPlainTextHandlers().
	With(shoutTag, nil). // just show the contents
	With(whisperTag, bbcode.Omit)
```

`EmptyHTMLHandlers` escapes text for HTML, and `EmptyPlainTextHandlers` leaves it as it is.

### Catching missing handlers

A tag without a handler just shows its contents, so a forgotten one is easy to miss. To catch that, finish your
handlers with `MustHandle` and the tag sets you'll use them with:

```go
var siteTags = bbcode.MustTagSet(bbcode.Bold, bbcode.User, mentionTag)

// Oops, there's nothing for mentionTag.
var siteHandlers = bbcode.HTMLHandlersData[PageData]().
	MustHandle(siteTags)
```

This panics as soon as the program starts or its tests run:

```
bbcode: no handler for ["mention" "user"]
```

`[user]` is listed because `HTMLHandlers` has no handlers for `[user]`, `[media]`, `[attach]` and `[gallery]`, since
what they refer to depends on your site. Add your own, or remove those tags from the set.

To have a tag show its contents on purpose, give it a `nil` handler with `With`. To get the list without panicking, use
`Unhandled`.

## Optimizing for multiple posts

`Render` handles one post at a time. For a whole page, it's faster and more flexible to lease a parser and renderer from
the pool yourself. This also lets you look through the posts before rendering them, such as to load everyone they
mention in one database query:

```go
var parsers bbcode.ParserPool

func renderPage(posts []string) []template.HTML {
	// Lease a parser that can be used for multiple posts.
	parser := parsers.Lease()
	defer parser.Release()

	docs := make([]*bbcode.Doc, len(posts))
	var mentioned []string
	for i, post := range posts {
		docs[i] = parser.Parse(post, postTags)
		
		// Collect mentions.
		for n := range docs[i].All(mentionTag.Name) {
			id, _ := n.Option()
			mentioned = append(mentioned, id)
		}
	}
	data := PageData{
		Users: loadUsernames(mentioned),
	}

	// Lease a renderer that can be used for multiple posts.
	renderer := html.Lease()
	defer renderer.Release()

	out := make([]template.HTML, len(docs))
	for i, doc := range docs {
		out[i] = template.HTML(renderer.Render(doc, data))
	}
	return out
}
```

If you're building the page in a buffer of your own, use `Append` instead, which adds the output to a `[]byte`.

A parsed document can be used until its parser is released. Strings taken from it, such as `n.Option()`, stay valid
after that.

Nodes can tell you what they're inside, so you can, for example, skip mentions in quotes when sending notifications.
Parsed documents refer to tags by name, so use the tag's `Name` here:

```go
for n := range doc.All(mentionTag.Name) {
	if !n.IsInside(bbcode.Quote.Name) {
		id, _ := n.Option()
		notify(id)
	}
}
```

## Plain-text previews

`PlainTextHandlers` turns posts into plain text. Images are left out, and spoilers become `[spoiler]`. Combined with
`LineBreak` and `MaxLen`, it makes previews:

```go
var previews = bbcode.NewRendererPool(bbcode.Config{
	Handlers:  bbcode.PlainTextHandlers(),
	LineBreak: " ", // put everything on one line
	MaxLen:    140, // in characters
})
```

To add "…" to previews that were cut short, lease a renderer and call `IsTruncated` after `Render`.

Plain text isn't escaped, so let `html/template` escape it, as it does for strings, rather than marking it as
`template.HTML`.

## Links and images

`[url]` accepts `http:`, `https:` and `mailto:` URLs, and adds `https://` to links without a scheme, such as
`example.com`. A `mailto:` URL can only have a plain address, without things like `?bcc=`.
`[img]` only accepts full `http:` and `https:` URLs. Anything else is shown as text.

Images can be given a size in pixels, as in `[img width=100 height=50]https://example.com/a.png[/img]`. Either may be
left out, and values that aren't whole numbers from 1 to 9999 are ignored. With the included stylesheet, images are
scaled to fit that size without being stretched, and are never wider than the page allows.

To change URLs, such as to send images from other sites through your own proxy, give `ImageHandler` or `LinkHandler`
a function that returns the URL to use, or `false` to turn it down:

```go
func proxyImage(w *bbcode.Writer, u bbcode.ParsedURL) (string, bool) {
	if u.Host == "cdn.example.com" {
		return u.String(), true
	}
	return "/image-proxy?url=" + url.QueryEscape(u.String()), true
}

var handlers = bbcode.HTMLHandlers().
	With(bbcode.Image, bbcode.ImageHandler(proxyImage))
```

### Checking URLs in your own handlers

If your own handler puts a user's URL in a page, check it with `ParseURL` first. Escaping alone isn't enough, as it
doesn't stop `javascript:` links. `ParseURL` only accepts `http:`, `https:` and `mailto:` URLs, and gives you the
`Scheme` and `Host` to check. For example, this only shows videos from one site:

```go
func renderVideo(w *bbcode.Writer, n bbcode.Node) {
	u, ok := bbcode.ParseURL(n.Content())
	if !ok || u.Scheme != "https" || u.Host != "cdn.example.com" {
		w.AsWritten(n)
		return
	}
	w.Raw(`<video controls src="`)
	w.Attr(u.String())
	w.Raw(`"></video>`)
}

var videoTag = bbcode.Tag{Name: "video", Content: bbcode.ContentRaw}
```

`Host` is safe to compare with the hosts you allow. Blocking hosts is harder, as the same one can be written in other
ways, such as `ｅxample.com` for `example.com`. See the documentation of `ParsedURL` for what to do about that. If your
server fetches URLs itself, like an image proxy does, it must also refuse to connect to private addresses.

`ParseLink` is the same, but also accepts links without a scheme, as `[url]` does. For the path or query, pass
`u.String()` to `net/url` after checking it.

## How mistakes in BBCode are handled

Users make mistakes, and the output should still look right:

- Tags that aren't in the set, such as `[sic]`, are text.
- A tag that is never closed ends with whatever contains it. `[b]bold` is bold to the end of the post.
- A closing tag with no opening tag, such as a stray `[/b]`, is text.
- A tag the handler turns down, such as a link to `javascript:`, shows its contents, or the tag as written.
- `[*]` is only a list item inside `[list]`.

## Example

The [example](example) folder has a small web server with a form that shows how text is rendered:

```
go run ./example
```

## License

MIT
