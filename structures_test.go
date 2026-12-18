package bbcode

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"unsafe"
)

// builder drives the parser's building blocks by hand, locating each piece of source in order.
type builder struct {
	t   testing.TB
	p   *Parser
	pos uint32
}

func (b *builder) take(s string) span {
	b.t.Helper()
	if !strings.HasPrefix(b.p.src[b.pos:], s) {
		b.t.Fatalf("expected %q at offset %d of %q", s, b.pos, b.p.src)
	}
	sp := span{b.pos, b.pos + uint32(len(s))}
	b.pos = sp.end
	return sp
}

func (b *builder) slot(name string) uint16 {
	b.t.Helper()
	slot, ok := b.p.set.lookup(name)
	if !ok {
		b.t.Fatalf("no tag %q", name)
	}
	return slot
}

func (b *builder) text(s string) {
	b.t.Helper()
	b.p.addText(b.take(s))
}

func (b *builder) openTag(name, option string) bool {
	b.t.Helper()
	first := b.p.nextAttr()
	start := b.take("[" + name).start
	if option != "" {
		b.take("=")
		b.p.addAttr(first, attr{value: b.take(option)})
	}
	return b.p.openTag(b.slot(name), span{start, b.take("]").end}, first)
}

func (b *builder) closeTag(name string) bool {
	b.t.Helper()
	return b.p.closeTag(b.slot(name), b.take("[/"+name+"]"))
}

func build(t testing.TB, p *Parser, src string, f func(b *builder)) *Doc {
	t.Helper()
	p.begin(src, fullSet)
	f(&builder{t: t, p: p})
	return p.finish()
}

var fullSet = MustTagSet(AllTagNames()...)

// dump renders a tree as e.g. `b("x" quote{option name:value}("y"))`.
func dump(nodes func(func(Node) bool)) string {
	var parts []string
	for n := range nodes {
		if n.Tag() == Text {
			parts = append(parts, `"`+n.Content()+`"`)
			continue
		}
		var attrs []string
		d := n.data()
		for _, a := range n.doc.attrs[d.attrStart:][:d.attrCount] {
			s := a.value.of(n.doc.src)
			if a.name.start != a.name.end {
				s = a.name.of(n.doc.src) + ":" + s
			}
			attrs = append(attrs, s)
		}
		name := n.Tag()
		if attrs != nil {
			name += "{" + strings.Join(attrs, " ") + "}"
		}
		parts = append(parts, name+"("+dump(n.Children())+")")
	}
	return strings.Join(parts, " ")
}

func mention(b *builder) {
	b.text("hi ")
	b.openTag("b", "")
	b.text("dear ")
	b.openTag("user", "42")
	b.text("bob")
	b.closeTag("user")
	b.closeTag("b")
	b.text("!")
}

const mentionSrc = "hi [b]dear [user=42]bob[/user][/b]!"

func TestDoc(t *testing.T) {
	d := build(t, NewParser(), mentionSrc, mention)
	if got, want := dump(d.Children()), `"hi " b("dear " user{42}("bob")) "!"`; got != want {
		t.Errorf("tree = %s, want %s", got, want)
	}
	users := slices.Collect(d.All(User))
	if len(users) != 1 {
		t.Fatalf("found %d users, want 1", len(users))
	}
	u := users[0]
	if id, ok := u.Option(); !ok || id != "42" {
		t.Errorf("Option() = %q, %v", id, ok)
	}
	if v, ok := u.Attr("missing"); ok {
		t.Errorf("Attr(missing) = %q, true", v)
	}
	if u.Source() != "[user=42]bob[/user]" || u.Content() != "bob" {
		t.Errorf("Source() = %q, Content() = %q", u.Source(), u.Content())
	}
	for b := range d.All(Bold) {
		if _, ok := b.Option(); ok {
			t.Error("bold has an option")
		}
	}
}

func TestIntAttr(t *testing.T) {
	const src = `[img="7" a=12 b=-3 c=1.5 d=5px e='' f=99999999999999999999 g=0x10]x[/img]`
	for n := range NewParser().Parse(src, fullSet).All(Image) {
		for _, tt := range []struct {
			name string
			want int
			ok   bool
		}{
			{"", 7, true}, {"a", 12, true}, {"A", 12, true}, {"b", -3, true}, {"c", 0, false}, {"d", 0, false},
			{"e", 0, false}, {"f", 0, false}, {"g", 0, false}, {"missing", 0, false},
		} {
			if got, ok := n.IntAttr(tt.name); got != tt.want || ok != tt.ok {
				t.Errorf("IntAttr(%q) = %d, %v, want %d, %v", tt.name, got, ok, tt.want, tt.ok)
			}
		}
		return
	}
	t.Fatal("no image found")
}

func TestCategories(t *testing.T) {
	const (
		game TagCategory = CategoryCustom << iota
		embed
		unused
	)
	set := fullSet.MustWith(Tag{Name: "dice", Category: game}, Tag{Name: "poll", Category: game | embed})
	p := NewParser()
	// Parents are relative to each document, so check one that isn't the parser's first.
	p.Parse("[b]x[/b]", set)
	d := p.Parse("[dice][b][poll][i]x[/i][/poll][/b][/dice][u]y[/u]", set)
	for _, tt := range []struct {
		tag              string
		category         TagCategory
		inside, contains bool
	}{
		{"dice", game, false, true},
		{"dice", embed, false, true},
		{"b", game, true, true},
		{"b", embed, false, true},
		{"b", embed | unused, false, true},
		{"poll", game, true, false},
		{"i", embed, true, false},
		{"i", unused | CategoryLink, false, false},
		{"i", 0, false, false},
		{"u", game | embed, false, false},
	} {
		for n := range d.All(tt.tag) {
			if got := n.IsInsideCategory(tt.category); got != tt.inside {
				t.Errorf("%s: IsInsideCategory(%#x) = %v", tt.tag, uint64(tt.category), got)
			}
			if got := n.ContainsCategory(tt.category); got != tt.contains {
				t.Errorf("%s: ContainsCategory(%#x) = %v", tt.tag, uint64(tt.category), got)
			}
		}
	}

	// Built-in tags must leave the custom bits alone.
	for _, tag := range builtins {
		if tag.Category >= CategoryCustom {
			t.Errorf("%s has custom category %#x", tag.Name, uint64(tag.Category))
		}
	}
}

func TestIsInside(t *testing.T) {
	const src = "[user=1]a[/user][quote][user=2]b[/user][b][user=3]c[/user][/b][/quote][user=4]d[/user]"
	p := NewParser()
	// Parents are relative to each document, so check one that isn't the parser's first.
	p.Parse(src, fullSet)
	var quoted, others []string
	for n := range p.Parse(src, fullSet).All(User) {
		id, _ := n.Option()
		if n.IsInside("QUOTE") {
			quoted = append(quoted, id)
		} else {
			others = append(others, id)
		}
		if n.IsInside(User) || n.IsInside("unknown") {
			t.Errorf("user %s is inside itself or an unknown tag", id)
		}
	}
	if !slices.Equal(quoted, []string{"2", "3"}) || !slices.Equal(others, []string{"1", "4"}) {
		t.Errorf("quoted %q, others %q", quoted, others)
	}
}

func TestEmptyDoc(t *testing.T) {
	d := build(t, NewParser(), "", func(*builder) {})
	if got := dump(d.Children()); got != "" {
		t.Errorf("tree = %s, want nothing", got)
	}
}

func TestMalformed(t *testing.T) {
	p := NewParser()

	d := build(t, p, "[b][i]x[/b][/i]y", func(b *builder) {
		b.openTag("b", "")
		b.openTag("i", "")
		b.text("x")
		b.closeTag("b")
		start := b.pos
		if b.closeTag("i") {
			t.Error("stray [/i] closed something")
		}
		p.addText(span{start, b.pos})
		// Joins the stray tag.
		b.text("y")
	})
	if got, want := dump(d.Children()), `b(i("x")) "[/i]y"`; got != want {
		t.Errorf("misnested: %s, want %s", got, want)
	}
	for n := range d.All(Italic) {
		if n.Source() != "[i]x" {
			t.Errorf("implicitly closed source = %q", n.Source())
		}
	}

	d = build(t, p, "[b][i]x", func(b *builder) {
		b.openTag("b", "")
		b.openTag("i", "")
		b.text("x")
	})
	if got, want := dump(d.Children()), `b(i("x"))`; got != want {
		t.Errorf("unclosed: %s, want %s", got, want)
	}
}

func TestLimits(t *testing.T) {
	p := NewParser()
	build(t, p, strings.Repeat("[b]", maxDepth+1), func(b *builder) {
		for i := range maxDepth + 1 {
			if got, want := b.openTag("b", ""), i < maxDepth; got != want {
				t.Fatalf("open at depth %d = %v", i, got)
			}
		}
	})
	p.begin("", fullSet)
	for i := range maxAttrs + 1 {
		if got, want := p.addAttr(0, attr{}), i < maxAttrs; got != want {
			t.Fatalf("addAttr %d = %v", i, got)
		}
	}
	p.dropAttrs(0)
	if p.nextAttr() != 0 {
		t.Errorf("%d attributes left after dropAttrs", p.nextAttr())
	}
}

// Documents must survive the storage growing under them.
func TestManyDocs(t *testing.T) {
	p := NewParser()
	var docs []*Doc
	for range 500 {
		docs = append(docs, build(t, p, mentionSrc, mention))
	}
	for i, d := range docs {
		if got, want := dump(d.Children()), `"hi " b("dear " user{42}("bob")) "!"`; got != want {
			t.Fatalf("doc %d = %s, want %s", i, got, want)
		}
		for u := range d.All(User) {
			if id, _ := u.Option(); id != "42" {
				t.Fatalf("doc %d: option = %q", i, id)
			}
		}
	}
}

func TestReset(t *testing.T) {
	p := NewParser()
	build(t, p, mentionSrc, mention)
	before := cap(p.nodes)
	p.Reset()
	if cap(p.nodes) != before || len(p.nodes)+len(p.attrs)+len(p.docs) != 0 {
		t.Error("Reset did not empty and keep the buffers")
	}
	if p.docs[:1][0].src != "" {
		t.Error("Reset kept a reference to the source")
	}
	p.nodes = make([]node, 0, maxRetained)
	p.Reset()
	if cap(p.nodes) != 0 {
		t.Error("Reset kept an oversized buffer")
	}
}

func TestNoAllocsWhenWarm(t *testing.T) {
	p := NewParser()
	src := "[b]x[/b][user=42]bob[/user]"
	bold, _ := fullSet.lookup("b")
	user, _ := fullSet.lookup("user")
	allocs := testing.AllocsPerRun(100, func() {
		p.begin(src, fullSet)
		p.openTag(bold, span{0, 3}, p.nextAttr())
		p.addText(span{3, 4})
		p.closeTag(bold, span{4, 8})
		first := p.nextAttr()
		p.addAttr(first, attr{value: span{14, 16}})
		p.openTag(user, span{8, 17}, first)
		p.addText(span{17, 20})
		p.closeTag(user, span{20, 27})
		d := p.finish()
		for u := range d.All(User) {
			if id, _ := u.Option(); id != "42" || u.Content() != "bob" {
				t.Fatal("wrong mention")
			}
		}
		if _, ok := fullSet.lookup("ISPOILER"); !ok {
			t.Fatal("lookup failed")
		}
		p.Reset()
	})
	if allocs != 0 {
		t.Errorf("%v allocs per run, want 0", allocs)
	}
}

func TestNodeSize(t *testing.T) {
	if got := unsafe.Sizeof(node{}); got != 32 {
		t.Errorf("node is %d bytes, want 32", got)
	}
}

func TestTagSet(t *testing.T) {
	for _, name := range AllTagNames() {
		slot, ok := fullSet.lookup(strings.ToUpper(name))
		if !ok || fullSet.tags[slot].Name != name {
			t.Errorf("lookup(%q) failed", name)
		}
	}
	basic := MustTagSet(Bold, "I")
	for _, name := range []string{"user", "", "b ", strings.Repeat("b", maxTagName+1)} {
		if _, ok := basic.lookup(name); ok {
			t.Errorf("lookup(%q) succeeded", name)
		}
	}
	for name, bad := range map[string]Tag{
		"duplicate name":    {Name: "B"},
		"empty name":        {},
		"invalid name":      {Name: "a b"},
		"invalid mode":      {Name: "x", Content: 99},
		"missing container": {Name: "x", ItemOf: List},
		"own container":     {Name: "x", ItemOf: "X"},
	} {
		if _, err := basic.With(bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// Names of up to maxPackedName bytes are looked up differently from longer ones.
func TestLookupNameLengths(t *testing.T) {
	var tags []Tag
	for n := 1; n <= maxTagName; n++ {
		// Names that are prefixes of each other, or differ in one byte.
		tags = append(tags, Tag{Name: strings.Repeat("a", n)}, Tag{Name: strings.Repeat("a", n-1) + "b"})
	}
	set, err := MustTagSet().With(tags...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range tags {
		for _, name := range []string{tag.Name, strings.ToUpper(tag.Name)} {
			slot, ok := set.lookup(name)
			if !ok || set.tags[slot].Name != tag.Name {
				t.Errorf("lookup(%q) = %d, %v", name, slot, ok)
			}
		}
		last := len(tag.Name) - 1
		for _, name := range []string{tag.Name[:last] + "c", tag.Name[:last] + "\x00",
			tag.Name[:last] + "]", "\x00" + tag.Name} {
			if _, ok := set.lookup(name); ok {
				t.Errorf("lookup(%q) succeeded", name)
			}
		}
	}
	if _, ok := MustTagSet().lookup("b"); ok {
		t.Error("found a tag in an empty set")
	}
}

func TestNameCodes(t *testing.T) {
	seen := make(map[uint8]byte)
	for i := range 256 {
		c := byte(i)
		valid := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			c == '-' || c == '_' || c == '*'
		code := nameCodes[c]
		if (code != 0) != valid || int(code) >= packedBase {
			t.Errorf("code for %q is %d", c, code)
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if other, ok := seen[code]; valid && ok && other != c {
			t.Errorf("%q and %q share code %d", other, c, code)
		}
		seen[code] = c
	}
}

// The largest packed name must not overflow, or different names could pack to the same value.
func TestPackedNameFits(t *testing.T) {
	largest := new(big.Int)
	for range maxPackedName {
		largest.Mul(largest, big.NewInt(int64(packedBase)))
		largest.Add(largest, big.NewInt(int64(packedBase-1)))
	}
	if !largest.IsUint64() {
		t.Fatalf("%d characters need %d bits", maxPackedName, largest.BitLen())
	}
	last := nameChars[len(nameChars)-1:]
	if packed, ok := packName(strings.Repeat(last, maxPackedName)); !ok || uint64(packed) != largest.Uint64() {
		t.Errorf("largest name packs to %d, %v, want %d", packed, ok, largest)
	}
}

// The packed table must stay correct for sets much larger than usual.
func TestLookupManyTags(t *testing.T) {
	var tags []Tag
	for i := range 5000 {
		tags = append(tags, Tag{Name: fmt.Sprintf("t%d", i)})
	}
	set, err := fullSet.With(tags...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range set.tags[1:] {
		if slot, ok := set.lookup(tag.Name); !ok || set.tags[slot].Name != tag.Name {
			t.Fatalf("lookup(%q) = %d, %v", tag.Name, slot, ok)
		}
	}
	if _, ok := set.lookup("t5000"); ok {
		t.Error("found a tag that isn't in the set")
	}
}

func TestAllTagNames(t *testing.T) {
	names := slices.DeleteFunc(AllTagNames(), func(name string) bool {
		return name == Image
	})
	set := MustTagSet(names...)
	if _, ok := set.lookup(Image); ok || len(set.tags) != len(fullSet.tags)-1 {
		t.Errorf("set without images has %d tags, includes images: %v", len(set.tags)-1, ok)
	}
	// Modifying the names must not affect later calls.
	if names := AllTagNames(); len(names) != len(builtins) || !slices.Contains(names, Image) {
		t.Errorf("AllTagNames() = %q after modifying an earlier result", names)
	}
}

func TestCustomTags(t *testing.T) {
	basic := MustTagSet(Bold)
	set, err := basic.With(
		Tag{Name: "Dice"},
		Tag{Name: "Roll", ItemOf: "DICE"},
		// Redefines a built-in tag that basic lacks.
		Tag{Name: User},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := basic.lookup("dice"); ok {
		t.Error("With modified the original set")
	}

	p := NewParser()
	p.begin("[DICE]2d6[/DICE]", set)
	b := &builder{t: t, p: p}
	b.openTag("DICE", "")
	b.text("2d6")
	b.closeTag("DICE")
	d := p.finish()

	for _, name := range []string{"dice", "Dice"} {
		found := slices.Collect(d.All(name))
		if len(found) != 1 || found[0].Tag() != "dice" || found[0].Content() != "2d6" {
			t.Errorf("All(%q) found %d nodes", name, len(found))
		}
	}
	if n := len(slices.Collect(d.All(Text))); n != 1 {
		t.Errorf("All(Text) found %d nodes, want 1", n)
	}
	if n := len(slices.Collect(d.All("unknown"))); n != 0 {
		t.Errorf("All(unknown) found %d nodes, want 0", n)
	}
}

func TestWithout(t *testing.T) {
	names := func(s *TagSet) []string {
		var names []string
		for _, tag := range s.tags[1:] {
			names = append(names, tag.Name)
		}
		return names
	}
	base := MustTagSet(Bold, List, ListItem, Italic).MustWith(
		// Listed before its container, to check that order doesn't matter.
		Tag{Name: "subitem", ItemOf: "item"},
		Tag{Name: "item", ItemOf: "menu"},
		Tag{Name: "menu"},
	)
	all := names(base)
	for _, tt := range []struct {
		remove, want []string
	}{
		{nil, all},
		{[]string{"B"}, []string{List, ListItem, Italic, "subitem", "item", "menu"}},
		{[]string{List}, []string{Bold, Italic, "subitem", "item", "menu"}},
		{[]string{List, ListItem}, []string{Bold, Italic, "subitem", "item", "menu"}},
		{[]string{ListItem}, []string{Bold, List, Italic, "subitem", "item", "menu"}},
		{[]string{"menu", Bold}, []string{List, ListItem, Italic}},
		{all, nil},
	} {
		if got := names(base.MustWithout(tt.remove...)); !slices.Equal(got, tt.want) {
			t.Errorf("MustWithout(%q) = %q, want %q", tt.remove, got, tt.want)
		}
	}
	if got := names(base); !slices.Equal(got, all) {
		t.Errorf("the original set is now %q", got)
	}

	// A removed tag is literal text, and its name can be reused.
	p := NewParser()
	const src = "[b]x[/b][i]y[/i]"
	if got, want := dump(p.Parse(src, base.MustWithout(Bold)).Children()), `"[b]x[/b]" i("y")`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	raw := base.MustWithout(Italic).MustWith(Tag{Name: Italic, Content: ContentRaw})
	if got, want := dump(p.Parse("[i][b]x[/b][/i]", raw).Children()), `i("[b]x[/b]")`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTagSetErrors(t *testing.T) {
	bold := MustTagSet(Bold)
	newSet := func(names ...string) func() (*TagSet, error) {
		return func() (*TagSet, error) {
			return NewTagSet(names...)
		}
	}
	without := func(names ...string) func() (*TagSet, error) {
		return func() (*TagSet, error) {
			return bold.Without(names...)
		}
	}
	for name, f := range map[string]func() (*TagSet, error){
		"NewTagSet with text":                newSet(Text),
		"NewTagSet with an unknown tag":      newSet("dice"),
		"NewTagSet with a repeated tag":      newSet(Bold, Bold),
		"NewTagSet with an item but no list": newSet(ListItem),
		"Without a tag not in the set":       without(Italic),
		"Without an invalid name":            without(""),
	} {
		if set, err := f(); err == nil || set != nil {
			t.Errorf("%s: got %v, %v, want an error", name, set, err)
		}
	}
}

func TestTagSetPanics(t *testing.T) {
	for name, f := range map[string]func(){
		"MustTagSet": func() {
			MustTagSet("dice")
		},
		"MustWith": func() {
			MustTagSet(Bold).MustWith(Tag{Name: Bold})
		},
		"MustWithout": func() {
			MustTagSet(Bold).MustWithout(Italic)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			f()
		})
	}
}
