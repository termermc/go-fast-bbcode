package bbcode

import (
	"fmt"
	"strings"
	"testing"
)

const benchSentence = "The quick brown fox jumps over the lazy dog, " +
	"then stops to think about what it has done and why. "

// benchPosts are different kinds of posts, from the simplest to the most demanding.
var benchPosts = []struct{ name, src string }{
	{"one-liner", "lol same, thanks for posting"},
	{"plain", strings.TrimSpace(strings.Repeat(benchSentence, 3))},
	{"reply", "[user=42]Bob[/user] I agree, [b]this[/b] is the way to go: [url]https://example.com/thread/123[/url]"},
	{"quotes", `[quote="Al, post: 1"][quote="Bo, post: 2"][quote="Cy, post: 3"]` +
		strings.Repeat(benchSentence+"[/quote]", 3) + "\nAgreed."},
	{"typical", benchSrc},
	{"code", "Try this:\n[code=go]\n" + strings.Repeat("\tx[i] = y[i+1] // shift down\n", 40) +
		"[/code]\nDoes that work?"},
	{"list", benchList()},
	{"article", benchArticle()},
	{"table", benchTable()},
	{"rainbow", strings.Repeat("[color=red]a[/color][color=blue]b[/color]", 100)},
}

func benchList() string {
	var sb strings.Builder
	sb.WriteString("My favourites:\n[list]\n")
	for i := range 15 {
		fmt.Fprintf(&sb, "[*][b]Item %d[/b]: some words about why it is on the list\n", i)
	}
	sb.WriteString("[/list]")
	return sb.String()
}

func benchArticle() string {
	section := "[heading=2]Section[/heading]\n" + strings.Repeat(benchSentence, 6) +
		"\n\n[b]Note:[/b] see [url=https://example.com/page]this page[/url] and [i]that[/i] one.\n" +
		strings.Repeat(benchSentence, 5) + "\n[img]https://example.com/a.png[/img]\n"
	return strings.Repeat(section, 8)
}

func benchTable() string {
	var sb strings.Builder
	sb.WriteString("[table]\n[tr][th]Name[/th][th]Size[/th][th]Notes[/th][/tr]\n")
	for i := range 20 {
		fmt.Fprintf(&sb, "[tr][td]file%d.txt[/td][td]%d KB[/td][td][i]updated[/i] recently[/td][/tr]\n", i, i*37)
	}
	sb.WriteString("[/table]")
	return sb.String()
}

// BenchmarkPosts measures how many posts of each kind a single thread can handle per second, reusing all memory between
// posts. Run it with:
//
//	go test -run '^$' -bench Posts -cpu 1
func BenchmarkPosts(b *testing.B) {
	for _, post := range benchPosts {
		b.Run(post.name+"/parse", func(b *testing.B) {
			p := NewParser()
			benchPost(b, post.src, func() {
				p.Reset()
				p.Parse(post.src, fullSet)
			})
		})
		b.Run(post.name+"/parse+html", func(b *testing.B) {
			p := NewParser()
			r := NewRenderer(Config[struct{}]{Handlers: HTMLHandlers[struct{}]()})
			var buf []byte
			benchPost(b, post.src, func() {
				p.Reset()
				buf = r.Append(buf[:0], p.Parse(post.src, fullSet), struct{}{})
			})
		})
	}
}

// benchPost measures handle, which handles src once.
func benchPost(b *testing.B, src string, handle func()) {
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		handle()
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "posts/s")
}
