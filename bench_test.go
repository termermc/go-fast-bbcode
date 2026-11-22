package bbcode

import (
	"strings"
	"testing"
)

// A typical forum post exercising most tags.
const samplePost = `[QUOTE="SomeUser, post: 123456, member: 789"]I tried [B]everything[/B] and it still doesn't work. Any ideas?[/QUOTE]

Hi there,

Have you checked the [URL=https://example.com/docs/troubleshooting]troubleshooting guide[/URL]? The relevant part is:

[CODE=php]<?php
$config['debug'] = true;
echo "Hello & goodbye";
[/CODE]

A few things to try:
[LIST=1]
[*]Clear your [I]cache[/I]
[*]Restart the [COLOR=red]server[/COLOR]
[*]Check the logs at [ICODE]/var/log/app.log[/ICODE]
[/LIST]

[SPOILER=Screenshot][IMG alt="screenshot"]https://example.com/images/screenshot.png[/IMG][/SPOILER]

If that fails, ping [USER=42]Admin[/USER] or email [EMAIL]support@example.com[/EMAIL].

[TABLE]
[TR][TH]Setting[/TH][TH]Value[/TH][/TR]
[TR][TD]debug[/TD][TD][SIZE=2]true[/SIZE][/TD][/TR]
[/TABLE]

Good luck! [MEDIA=youtube]kQ0Eo1UccEE[/MEDIA]`

var plainPost = strings.Repeat("Just a plain paragraph of text with no markup at all, typical of many posts.\n", 8)

var malformedPost = strings.Repeat("[b]unclosed [i]tags [url=javascript:x]bad[/url] [/quote] stray [list][*]a[*]b ", 10)

func benchArena(b *testing.B, src string) {
	p := XenForo()
	in := []byte(src)
	var a Arena
	b.SetBytes(int64(len(in)))
	b.ReportAllocs()
	for b.Loop() {
		a.Render(p, in)
		a.Reset()
	}
}

func BenchmarkRenderArena(b *testing.B)          { benchArena(b, samplePost) }
func BenchmarkRenderArenaPlain(b *testing.B)     { benchArena(b, plainPost) }
func BenchmarkRenderArenaMalformed(b *testing.B) { benchArena(b, malformedPost) }

// Many posts rendered back to back into one arena, as when rendering a
// thread page; the arena is reset once per page.
func BenchmarkRenderThreadPage(b *testing.B) {
	p := XenForo()
	posts := make([][]byte, 20)
	total := 0
	for i := range posts {
		switch i % 3 {
		case 0:
			posts[i] = []byte(samplePost)
		case 1:
			posts[i] = []byte(plainPost)
		default:
			posts[i] = []byte(malformedPost)
		}
		total += len(posts[i])
	}
	var a Arena
	b.SetBytes(int64(total))
	b.ReportAllocs()
	for b.Loop() {
		for _, src := range posts {
			a.Render(p, src)
		}
		a.Reset()
	}
}

func BenchmarkParseOnly(b *testing.B) {
	p := XenForo()
	in := []byte(samplePost)
	var a Arena
	b.SetBytes(int64(len(in)))
	b.ReportAllocs()
	for b.Loop() {
		p.Parse(&a, in)
		a.Reset()
	}
}

func BenchmarkAppendHTML(b *testing.B) {
	p := XenForo()
	in := []byte(samplePost)
	buf := make([]byte, 0, 8192)
	b.SetBytes(int64(len(in)))
	b.ReportAllocs()
	for b.Loop() {
		buf = p.AppendHTML(buf[:0], in)
	}
}

func BenchmarkRenderString(b *testing.B) {
	p := XenForo()
	b.SetBytes(int64(len(samplePost)))
	b.ReportAllocs()
	for b.Loop() {
		p.RenderString(samplePost)
	}
}

func BenchmarkRenderParallel(b *testing.B) {
	p := XenForo()
	in := []byte(samplePost)
	b.SetBytes(int64(len(in)))
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		var a Arena
		for pb.Next() {
			a.Render(p, in)
			a.Reset()
		}
	})
}

// Pathological inputs must stay linear.
func BenchmarkPathological(b *testing.B) {
	cases := map[string]string{
		"brackets":      strings.Repeat("[", 100000),
		"unclosedCode":  strings.Repeat("[code]", 20000),
		"unclosedB":     strings.Repeat("[b]", 20000),
		"quotedOptions": strings.Repeat(`[quote="`, 20000),
		"closeTags":     strings.Repeat("[/b]", 20000),
		"deep":          strings.Repeat("[b]", 1000) + strings.Repeat("[/b]", 1000),
	}
	p := XenForo()
	for name, src := range cases {
		b.Run(name, func(b *testing.B) {
			in := []byte(src)
			var a Arena
			b.SetBytes(int64(len(in)))
			b.ReportAllocs()
			for b.Loop() {
				a.Render(p, in)
				a.Reset()
			}
		})
	}
}

// Parse, scan for mentions, then render the same tree.
func BenchmarkParseWalkRender(b *testing.B) {
	p := XenForo()
	in := []byte(samplePost)
	var a Arena
	var ids [16][]byte
	b.SetBytes(int64(len(in)))
	b.ReportAllocs()
	for b.Loop() {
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
}
