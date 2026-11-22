package bbcode

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type mention struct {
	id, name string
}

func findMentions(doc Document) []mention {
	var ms []mention
	for n := range doc.Tags("user") {
		if n.Within("quote") {
			continue
		}
		ms = append(ms, mention{string(n.Option()), string(n.TextContent(nil))})
	}
	return ms
}

func TestMentions(t *testing.T) {
	src := `Hey [USER=1]@Alice[/USER] and [user=2]@[B]Bob[/B][/user]!
[QUOTE=Carol][USER=3]@Dan[/USER] said hi[/QUOTE]
[QUOTE]unclosed quote [USER=4]@Eve[/USER]
[CODE][USER=5]@NotParsed[/USER][/CODE]
[USER=abc]@Invalid[/USER]
[URL=https://x.com][USER=7]@NoNestedLinks[/USER][/URL]
[LIST=bad][*][USER=8]@InBrokenList[/USER][/LIST]
[USER=6]unclosed`
	p := XenForo()
	var a Arena
	doc := p.Parse(&a, []byte(src))
	got := findMentions(doc)
	want := []mention{{"1", "@Alice"}, {"2", "@Bob"}, {"4", "@Eve"}, {"8", "@InBrokenList"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	// the same document still renders, identically to a fresh parse
	if html := string(doc.AppendHTML(nil)); html != p.RenderString(src) {
		t.Errorf("render after walk differs:\n%s", html)
	}
}

func TestWalkOrder(t *testing.T) {
	doc := XenForo().Parse(nil, []byte("a[b]b[i]c[/i][/b][code]x[/code]d"))
	var trace []string
	for n := range doc.All() {
		switch n.Kind() {
		case TextNode:
			trace = append(trace, string(n.Text()))
		case TagNode:
			trace = append(trace, n.Name())
		}
	}
	if got := strings.Join(trace, " "); got != "a b b i c code d" {
		t.Errorf("order: %q", got)
	}

	trace = trace[:0]
	doc.Walk(func(n Node) WalkAction {
		trace = append(trace, n.Name()+string(n.Text()))
		if n.IsTag("B") {
			return WalkSkipChildren
		}
		if n.IsTag("code") {
			return WalkStop
		}
		return WalkContinue
	})
	if got := strings.Join(trace, " "); got != "a b code" {
		t.Errorf("skip/stop: %q", got)
	}

	var kids []string
	for c := range doc.Root().Children() {
		kids = append(kids, c.Name()+string(c.Text()))
	}
	if got := strings.Join(kids, " "); got != "a b code d" {
		t.Errorf("children: %q", got)
	}
	for n := range doc.All() {
		if n.IsTag("code") && string(n.Content()) != "x" {
			t.Errorf("code content %q", n.Content())
		}
		if n.IsTag("i") {
			p, _ := n.Parent()
			if !p.IsTag("b") {
				t.Errorf("parent of i is %q", p.Name())
			}
		}
	}
	if _, ok := doc.Root().Parent(); ok {
		t.Error("root has a parent")
	}
	Document{}.Walk(func(Node) WalkAction { t.Error("visited node of empty doc"); return WalkContinue })
}

func TestWalkZeroAllocs(t *testing.T) {
	p := XenForo()
	in := []byte(samplePost + "[USER=1]a[/USER] [QUOTE][USER=2]b[/USER][/QUOTE]")
	var a Arena
	var ids [8][]byte
	scan := func() {
		doc := p.Parse(&a, in)
		k := 0
		for n := range doc.Tags("user") {
			if !n.Within("quote") && k < len(ids) {
				ids[k] = n.Option()
				k++
			}
		}
		a.out = doc.AppendHTML(a.out[:0])
		a.Reset()
	}
	scan()
	if allocs := testing.AllocsPerRun(100, scan); allocs != 0 {
		t.Errorf("%v allocs per parse+walk+render, want 0", allocs)
	}
}

// markerProcessor wraps every OpenFunc so that a successful open writes
// "\x01<node start offset>\x02", revealing exactly which nodes rendered.
func markerProcessor(t testing.TB) *Processor {
	tags := XenForoTags(XenForoOptions{})
	for i := range tags {
		open := tags[i].Open
		tags[i].Open = func(dst []byte, ti TagInfo) ([]byte, bool) {
			ok := true
			if open != nil {
				dst, ok = open(dst, ti)
			}
			if ok {
				dst = append(dst, 1)
				dst = strconv.AppendInt(dst, int64(ti.n.start), 10)
				dst = append(dst, 2)
			}
			return dst, ok
		}
	}
	p, err := New(tags, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checkRendersParity(t testing.TB, p *Processor, in []byte) {
	doc := p.Parse(nil, in)
	out := doc.AppendHTML(nil)
	var rendered []string
	for rest := out; ; {
		i := bytes.IndexByte(rest, 1)
		if i < 0 {
			break
		}
		j := bytes.IndexByte(rest[i:], 2)
		rendered = append(rendered, string(rest[i+1:i+j]))
		rest = rest[i+j:]
	}
	var walked []string
	for n := range doc.All() {
		if n.Renders() {
			walked = append(walked, fmt.Sprint(n.nd().start))
		}
	}
	slices.Sort(rendered)
	slices.Sort(walked)
	if !slices.Equal(rendered, walked) {
		t.Fatalf("Renders() disagrees with renderer for %q:\nrendered %v\nwalked   %v", in, rendered, walked)
	}
}

func TestRendersParity(t *testing.T) {
	p := markerProcessor(t)
	for _, s := range []string{
		"[b]x[/b] [b]y", "[list=bad][*]a[/list]", "[list][*]a[*]b[/list]", "[table][tr][td]x[/table]",
		"[url=javascript:x][b]y[/b][/url]", "[user=1]a[/user][user=x]b[/user]", "[*]a", "[list][b][*]x[/list]",
	} {
		checkRendersParity(t, p, []byte(s))
	}
}

func FuzzRendersParity(f *testing.F) {
	for _, s := range []string{"[list][*]a[/list]", "[table][tr][td]x[/td][/tr][/table]", "[quote][user=1]a[/user][/quote]", "[b][i]x[/b]"} {
		f.Add(s)
	}
	p := markerProcessor(f)
	f.Fuzz(func(t *testing.T, s string) {
		in := bytes.Map(func(r rune) rune {
			if r == 1 || r == 2 {
				return -1
			}
			return r
		}, []byte(s))
		checkRendersParity(t, p, in)
	})
}
