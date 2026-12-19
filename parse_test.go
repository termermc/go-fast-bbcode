package bbcode

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var basicSet = MustTagSet(Bold, Italic)

func TestParse(t *testing.T) {
	long := strings.Repeat("x", maxTagLen)
	for _, tt := range []struct {
		name string
		src  string
		want string
	}{
		{"empty", "", ``},
		{"text", "hello", `"hello"`},
		{"nested", "a[b]b[i]c[/i][/b]d", `"a" b("b" i("c")) "d"`},
		{"empty tag", "[b][/b]", `b()`},
		{"case", "[B]x[/b][UsEr=1]y[/USER]", `b("x") user{1}("y")`},
		{"utf-8", "é[b]日本[/b]", `"é" b("日本")`},

		{"option", "[color=#00c]x[/color]", `color{#00c}("x")`},
		{"option with spaces", "[font=Courier New]x[/font]", `font{Courier New}("x")`},
		{"option with equals", "[url=https://a.b/?c=d&e=f]x[/url]", `url{https://a.b/?c=d&e=f}("x")`},
		{"empty option", "[quote=]x[/quote]", `quote{}("x")`},
		{"double quotes", `[quote="a [b] c"]x[/quote]`, `quote{a [b] c}("x")`},
		{"single quotes", `[quote='a "b" c']x[/quote]`, `quote{a "b" c}("x")`},
		{"unmatched quote", `[quote='tis me]x[/quote]`, `quote{'tis me}("x")`},
		{"inner quotes", `[quote="a" b"]x[/quote]`, `"[quote="a" b"]x[/quote]"`},
		{"option and attributes", `[quote="Bob" post=12 x='y z' ]x[/quote]`, `quote{Bob post:12 x:y z}("x")`},
		{"attributes", "[img width=10\theight=20]a.png[/img]", `img{width:10 height:20}("a.png")`},
		{"empty attribute", "[b a= c=d]x[/b]", `b{a: c:d}("x")`},
		{"space before bracket", "[b ]x[/b]", `b("x")`},

		{"not tags", "a[0] [] [ b] [/] [/ b] [b [=x] [", `"a[0] [] [ b] [/] [/ b] [b [=x] ["`},
		{"words after name", "[i think so]", `"[i think so]"`},
		{"unknown tag", "[foo]x[/foo][b]y[/b]", `"[foo]x[/foo]" b("y")`},
		{"no space after quotes", `[quote="a"b=c]x`, `quote{"a"b=c}("x")`},
		{"line break in tag", "[b\n][quote=a\nb][quote=\"a\nb\"]", "\"[b\n][quote=a\nb][quote=\"a\nb\"]\""},
		{"too long", "[quote=" + long + "]x", `"[quote=` + long + `]x"`},
		{"too many attributes", "[b" + strings.Repeat(" a=1", maxAttrs+1) + "]",
			`"[b` + strings.Repeat(" a=1", maxAttrs+1) + `]"`},
		{"tag inside broken tag", "[b [i]x[/i]", `"[b " i("x")`},

		{"stray close", "x[/b]y", `"x[/b]y"`},
		{"unclosed", "[b]x[i]y", `b("x" i("y"))`},
		{"misnested", "[b][i]x[/b]y[/i]", `b(i("x")) "y[/i]"`},

		{"raw", "[code]a[b]c[/b][user=1]x[/user][/code]", `code("a[b]c[/b][user=1]x[/user]")`},
		{"raw language", "[code=php][b][/code]", `code{php}("[b]")`},
		{"raw rich", "[code=Rich][b]x[/b][/code]", `code{Rich}(b("x"))`},
		{"raw close case", "[plain][b][/PLAIN]x", `plain("[b]") "x"`},
		{"raw empty", "[code][/code]", `code()`},
		{"raw first close wins", "[code][code]x[/code][/code]", `code("[code]x") "[/code]"`},
		{"raw ignores parent close", "[b][code]x[/b]y[/code]", `b(code("x[/b]y"))`},
		{"raw unclosed", "[code][b]x[/b][code]y", `"[code]" b("x") "[code]y"`},
		{"raw close prefix", "[code]x[/codes][/code", `"[code]x[/codes][/code"`},
		{"raw attribute only", `[code a=rich][b][/code]`, `code{a:rich}("[b]")`},

		{"url target", "[url]http://a/[b][/url]", `url("http://a/[b]")`},
		{"url option", "[url=http://a][b]x[/b][/url]", `url{http://a}(b("x"))`},

		{"list", "[list]\n[*]a\n[*]b[/list]", `list("` + "\n" + `" *("a` + "\n" + `") *("b"))`},
		{"list unclosed in item", "[list][*][b]x[*]y[/list]", `list(*(b("x")) *("y"))`},
		{"nested lists", "[list][*]a[list=1][*]b[*]c[/list]d[*]e[/list]",
			`list(*("a" list{1}(*("b") *("c")) "d") *("e"))`},
		{"item closed explicitly", "[list][*]a[/*]b[/list]", `list(*("a") "b")`},
		{"item outside list", "[*]a [list][/list][*]b", `"[*]a " list() "[*]b"`},

		{"table", "[table][tr][td]x[/td][/tr][/table]", `table(tr(td("x")))`},
		{"attach", "[attach=full]123[/attach]", `attach{full}("123")`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := NewParser().Parse(tt.src, fullSet)
			if got := dump(d.Children()); got != tt.want {
				t.Errorf("Parse(%q)\n got %s\nwant %s", tt.src, got, tt.want)
			}
			checkDoc(t, d)
		})
	}
}

// Tags outside the set must be left alone, including how they affect parsing.
func TestParseBasic(t *testing.T) {
	d := NewParser().Parse("[quote][code][B]x[/B][/code][*]", basicSet)
	if got, want := dump(d.Children()), `"[quote][code]" b("x") "[/code][*]"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestParseDepth(t *testing.T) {
	src := strings.Repeat("[b]", maxDepth+50) + "x" + strings.Repeat("[/b]", maxDepth+50)
	d := NewParser().Parse(src, fullSet)
	checkDoc(t, d)
	if n := len(slices.Collect(d.All(Bold))); n != maxDepth {
		t.Errorf("%d nested tags, want %d", n, maxDepth)
	}
	// An item too deep to open, after its predecessors were closed.
	src = strings.Repeat("[b]", maxDepth-1) + "[list]x[*][b]y[*]z"
	checkDoc(t, NewParser().Parse(src, fullSet))
}

// Every example in the XenForo reference should parse without leftovers.
// A raw tag that can't be opened must not search for its closing tag again and again.
func TestParseUnusedClosing(t *testing.T) {
	const count = 1 << 17
	custom := MustTagSet().MustWith(Tag{Name: "box"}, Tag{Name: "item", Content: ContentRaw, ItemOf: "box"})
	for _, test := range []struct {
		name, src string
		set       *TagSet
	}{
		{"too deep", tooDeep + strings.Repeat("[img][/x", count) + "[/img]", fullSet},
		{"outside container", strings.Repeat("[item][/x", count) + "[/item]", custom},
	} {
		t.Run(test.name, func(t *testing.T) {
			start := time.Now()
			d := NewParser().Parse(test.src, test.set)
			// This takes a few milliseconds, but took minutes when it was quadratic.
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("took %v", took)
			}
			for range d.All("img") {
				t.Fatal("opened a tag nested too deeply")
			}
			for range d.All("item") {
				t.Fatal("opened an item outside its container")
			}
		})
	}
}

// A remembered closing tag must not be used once it has been passed, or before an earlier one.
func TestParseRememberedClosing(t *testing.T) {
	custom := MustTagSet().MustWith(Tag{Name: "box"}, Tag{Name: "item", Content: ContentRaw, ItemOf: "box"})
	for _, test := range []struct {
		src, tag string
		set      *TagSet
		want     []string
	}{
		{"[img]a[/img][img]b[/img][img]c", "img", fullSet, []string{"a", "b"}},
		{tooDeep + "[img]a[/img][/b][img]b[/img]", "img", fullSet, []string{"b"}},
		{tooDeep + "[img]a[/b][img]b[/img][img]c[/img]", "img", fullSet, []string{"b", "c"}},
		{`[item="[box][item]a[/item]"]b[/item]`, "item", custom, []string{"a"}},
	} {
		var got []string
		for n := range NewParser().Parse(test.src, test.set).All(test.tag) {
			got = append(got, n.Content())
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%q has contents %q, want %q", test.src, got, test.want)
		}
	}
}

func TestXenForoExamples(t *testing.T) {
	ref, err := os.ReadFile("xenforo-bbcode.md")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	examples := strings.Split(string(ref), "**Example:**\n\n```text\n")[1:]
	for _, ex := range examples {
		ex, _, _ = strings.Cut(ex, "\n```")
		d := p.Parse(ex, fullSet)
		checkDoc(t, d)
		for n := range d.Children() {
			if n.Tag() == Text && strings.Contains(n.Content(), "[") {
				t.Errorf("unparsed tag in %q of:\n%s", n.Content(), ex)
			}
		}
	}
	if len(examples) < 20 {
		t.Errorf("only found %d examples", len(examples))
	}
}

func TestParseReuse(t *testing.T) {
	p := NewParser()
	srcs := []string{"[code]x", "[code]x[/code]", "[b]y", benchSrc}
	for range 3 {
		var docs []*Doc
		for _, s := range srcs {
			docs = append(docs, p.Parse(s, fullSet))
			docs = append(docs, p.Parse(s, basicSet))
		}
		for i, d := range docs {
			set := []*TagSet{fullSet, basicSet}[i%2]
			want := dump(NewParser().Parse(srcs[i/2], set).Children())
			if got := dump(d.Children()); got != want {
				t.Errorf("reused parser: got %s, want %s", got, want)
			}
		}
		p.Reset()
	}

	n := testing.AllocsPerRun(100, func() {
		p.Parse(benchSrc, fullSet)
		p.Reset()
	})
	if n != 0 {
		t.Errorf("%v allocs per warm parse, want 0", n)
	}
}

// checkDoc verifies that the tree accounts for every byte of the source exactly once, and other invariants that hold
// for any input.
func checkDoc(t testing.TB, d *Doc) {
	t.Helper()
	var check func(parent, first, end uint32, within span, depth int)
	check = func(parent, first, end uint32, within span, depth int) {
		if depth > maxDepth {
			t.Fatalf("depth %d exceeds limit", depth)
		}
		pos := within.start
		prevText := false
		for i := first; i < end; i = d.nodes[i].next {
			n := d.nodes[i]
			if n.outer.start != pos || n.next <= i || n.next > end {
				t.Fatalf("node %d %+v doesn't follow offset %d in %q", i, n, pos, d.src)
			}
			if n.parent != parent {
				t.Fatalf("node %d has parent %d, want %d, in %q", i, n.parent, parent, d.src)
			}
			pos = n.outer.end
			if n.slot == textSlot {
				if prevText || n.outer != n.inner || n.outer.start >= n.outer.end || n.next != i+1 {
					t.Fatalf("bad text node %d %+v in %q", i, n, d.src)
				}
				prevText = true
				continue
			}
			prevText = false
			if n.inner.start <= n.outer.start || n.inner.end < n.inner.start || n.outer.end < n.inner.end {
				t.Fatalf("bad spans in node %d %+v in %q", i, n, d.src)
			}
			name := d.set.tags[n.slot].Name
			if o := n.outer.of(d.src); !strings.EqualFold(o[1:1+len(name)], name) {
				t.Fatalf("node %q starts with %q", name, o)
			}
			if c := n.outer.of(d.src)[n.inner.end-n.outer.start:]; c != "" && !strings.EqualFold(c, "[/"+name+"]") {
				t.Fatalf("node %q closed by %q", name, c)
			}
			for _, a := range d.attrs[n.attrStart:][:n.attrCount] {
				if a.value.start < n.outer.start || a.value.start > a.value.end || a.value.end >= n.inner.start {
					t.Fatalf("attribute %+v outside its tag %+v in %q", a, n, d.src)
				}
			}
			check(i, i+1, n.next, n.inner, depth+1)
		}
		if pos != within.end {
			t.Fatalf("content ends at %d, want %d, in %q", pos, within.end, d.src)
		}
	}
	check(noParent, 0, uint32(len(d.nodes)), span{0, uint32(len(d.src))}, 0)
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{benchSrc, "[b][i]x[/b][/i]", "[list][*]a[*][b]b[/list]", "[code][b][/code]",
		`[quote="a" b=c d='e']`, "[url]x[/url][url=y]z", "[code=rich][code][/code]", "[dice][roll][/dice]"} {
		f.Add(s)
	}
	custom, err := fullSet.With(Tag{Name: "dice"}, Tag{Name: "roll", ItemOf: "dice", Content: ContentRaw})
	if err != nil {
		f.Fatal(err)
	}
	p := NewParser()
	f.Fuzz(func(t *testing.T, src string) {
		var docs []*Doc
		for _, set := range []*TagSet{fullSet, basicSet, custom} {
			docs = append(docs, p.Parse(src, set))
		}
		for _, d := range docs {
			checkDoc(t, d)
		}
		p.Reset()
	})
}

const benchSrc = `[quote="Bob, post: 123"]I think [b]this[/b] is [i]great[/i].[/quote]
Hey [user=42]alice[/user], have a look at [url=https://example.com/a?b=c]this page[/url]!
It's a fairly ordinary comment with a few sentences of plain text in it, array[0] included.
[list]
[*]First point
[*]Second [color=red]point[/color]
[/list]
[code]if a[b] { return }[/code]
[attach=full]123[/attach]
`

func BenchmarkParse(b *testing.B) {
	p := NewParser()
	b.SetBytes(int64(len(benchSrc)))
	b.ReportAllocs()
	for b.Loop() {
		p.Parse(benchSrc, fullSet)
		p.Reset()
	}
}

func BenchmarkParseDense(b *testing.B) {
	src := strings.Repeat("[b]x[/b][color=red]y[/color][user=1]z[/user][i]u[/i]", 20)
	p := NewParser()
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		p.Parse(src, fullSet)
		p.Reset()
	}
}

// tooDeep makes any tag after it nested too deeply.
var tooDeep = strings.Repeat("[b]", maxDepth)

// Hostile input. Throughput should stay similar as the size grows.
func BenchmarkHostile(b *testing.B) {
	for _, unit := range []string{"[", "[b=", `[b="`, `[b='"`, "[b a=", "[b a=1 ", "[b]", "[/b]", "[code]",
		"[b][i][/b]", "[list][*]", "[/", "[b=x\n", "[b=\"[b='", tooDeep + "[img][/x"} {
		for _, size := range []int{64 << 10, 1 << 20} {
			var src string
			if repeated, ok := strings.CutPrefix(unit, tooDeep); ok {
				src = tooDeep + strings.Repeat(repeated, size/len(repeated)) + "[/img]"
			} else {
				src = strings.Repeat(unit, size/len(unit))
			}
			b.Run(fmt.Sprintf("%q/%dK", unit, size>>10), func(b *testing.B) {
				p := NewParser()
				b.SetBytes(int64(len(src)))
				for b.Loop() {
					p.Parse(src, fullSet)
					p.Reset()
				}
			})
		}
	}
}
