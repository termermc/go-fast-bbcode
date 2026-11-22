package bbcode_test

import (
	"fmt"

	bbcode "pkg.termer.net/fast-bbcode"
)

func Example() {
	p := bbcode.XenForo()
	fmt.Println(p.RenderString("[B]Hello[/B], [URL=https://example.com]world[/URL]!"))
	fmt.Println(p.RenderString("[B]unclosed and [COLOR=javascript:x]invalid[/COLOR]"))
	// Output:
	// <b>Hello</b>, <a href="https://example.com" class="link link--external" rel="nofollow ugc noopener" target="_blank">world</a>!
	// [B]unclosed and [COLOR=javascript:x]invalid[/COLOR]
}

func ExampleArena() {
	p := bbcode.XenForo()
	posts := []string{"[I]first[/I]", "[S]second[/S]"}

	var a bbcode.Arena
	for _, post := range posts {
		html := a.RenderString(p, post) // no allocations once warm
		fmt.Println(string(html))
	}
	a.Reset() // reuse the memory for the next batch
	// Output:
	// <i>first</i>
	// <s>second</s>
}

func ExampleNew() {
	tags := append(bbcode.XenForoTags(bbcode.XenForoOptions{}), bbcode.TagDef{
		Name: "mark",
		Open: func(dst []byte, t bbcode.TagInfo) ([]byte, bool) {
			return append(dst, "<mark>"...), true
		},
		Close: func(dst []byte, t bbcode.TagInfo) []byte {
			return append(dst, "</mark>"...)
		},
	})
	p, err := bbcode.New(tags, bbcode.Options{})
	if err != nil {
		panic(err)
	}
	fmt.Println(p.RenderString("[MARK]highlighted[/MARK]"))
	// Output:
	// <mark>highlighted</mark>
}

// Scan a post for mentions before rendering it, using one parse.
func ExampleDocument_Tags() {
	p := bbcode.XenForo()
	src := []byte(`Thanks [USER=1]@Alice[/USER]!
[QUOTE=Bob][USER=2]@Carol[/USER] said this first.[/QUOTE]`)

	var a bbcode.Arena
	doc := p.Parse(&a, src)
	for n := range doc.Tags("user") { // only tags that will render as links
		if n.Within("quote") {
			continue // don't notify people mentioned in quoted text
		}
		fmt.Printf("notify user %s (%s)\n", n.Option(), n.TextContent(nil))
	}
	html := doc.AppendHTML(nil) // render the same tree, no re-parse
	_ = html
	a.Reset()
	// Output:
	// notify user 1 (@Alice)
}
