package bbcode_test

import (
	"fmt"

	"pkg.termer.net/fast-bbcode"
)

// PageData is what handlers need to know to render a page.
type PageData struct {
	// Usernames by ID.
	Users map[string]string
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
	w.Raw("</a>")
}

var (
	mention = bbcode.Tag{Name: "mention", Category: bbcode.CategoryLink}

	postTags = bbcode.MustTagSet(bbcode.AllTags()...).
			MustWithout(bbcode.User, bbcode.Media, bbcode.Attach, bbcode.Gallery).
			MustWith(mention)

	// Comments have fewer features than posts.
	commentTags = postTags.MustWithout(bbcode.Image, bbcode.Heading)

	// MustHandle makes sure that no tag was forgotten.
	handlers = bbcode.HTMLHandlersData[PageData]().
			With(mention, renderMention).
			MustHandle(postTags, commentTags)

	html = bbcode.NewRendererPoolData(bbcode.ConfigData[PageData]{Handlers: handlers})
)

func Example() {
	tags := bbcode.MustTagSet(bbcode.Bold, bbcode.URL)
	html := bbcode.NewRendererPool(bbcode.Config{Handlers: bbcode.HTMLHandlers()})

	fmt.Println(html.Render("[b]Hello[/b], [url=example.com]world[/url]!", tags))

	// Output:
	// <strong>Hello</strong>, <a href="https://example.com" rel="nofollow ugc">world</a>!
}

// Sets can have your own tags added, and unwanted ones removed. Their handlers can use your own data.
func Example_customData() {
	data := PageData{Users: map[string]string{"42": "alice"}}
	const src = "[heading=1]Hi[/heading][mention=42]x[/mention] and [mention=7]y[/mention]"

	fmt.Println(html.Render(src, postTags, data))
	fmt.Println(html.Render(src, commentTags, data))

	// Output:
	// <h2>Hi</h2><a href="/users/42">@alice</a> and [mention=7]y[/mention]
	// [heading=1]Hi[/heading]<a href="/users/42">@alice</a> and [mention=7]y[/mention]
}

// Every tag should have a handler, even if it's nil.
func ExampleHandlersData_Unhandled() {
	typo := bbcode.HTMLHandlersData[PageData]().With(bbcode.Tag{Name: "mentoin"}, renderMention)

	fmt.Println(typo.Unhandled(postTags))
	fmt.Println(handlers.Unhandled(postTags))

	// Output:
	// [mention]
	// []
}
