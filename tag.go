package bbcode

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Names of the built-in tags. They are ordinary strings: these constants only
// guard against typos, and custom tags are identified by name in the same way.
const (
	Text = "" // plain text, not a tag

	Bold          = "b"        // [b]
	Italic        = "i"        // [i]
	Underline     = "u"        // [u]
	Strike        = "s"        // [s]
	Color         = "color"    // [color=red]
	Font          = "font"     // [font=name]
	Size          = "size"     // [size=1]
	URL           = "url"      // [url]target[/url] or [url=target]
	Email         = "email"    // [email]address[/email] or [email=address]
	User          = "user"     // [user=id]name[/user], a mention
	Image         = "img"      // [img]url[/img]
	Media         = "media"    // [media=site]id[/media]
	List          = "list"     // [list] or [list=1]
	ListItem      = "*"        // [*]
	Left          = "left"     // [left]
	Center        = "center"   // [center]
	Right         = "right"    // [right]
	Quote         = "quote"    // [quote] or [quote=source]
	Spoiler       = "spoiler"  // [spoiler] or [spoiler=title]
	InlineSpoiler = "ispoiler" // [ispoiler]
	Code          = "code"     // [code] or [code=language]
	InlineCode    = "icode"    // [icode]
	Indent        = "indent"   // [indent] or [indent=2]
	Table         = "table"    // [table]
	TableRow      = "tr"       // [tr]
	TableHeader   = "th"       // [th]
	TableCell     = "td"       // [td]
	Heading       = "heading"  // [heading=1]
	Plain         = "plain"    // [plain]
	Attach        = "attach"   // [attach]id[/attach] or [attach=full]
	Gallery       = "gallery"  // [gallery=media, id]
)

// ContentMode controls whether BBCode inside a tag is parsed.
type ContentMode uint8

const (
	// ContentParsed parses nested tags.
	ContentParsed ContentMode = iota
	// ContentRaw treats everything up to the first matching closing tag as
	// text. If there is no closing tag, the opening tag is itself text.
	ContentRaw
	// ContentRawWithoutOption is raw unless the tag has an option. It suits
	// tags like [url], whose content is the target when no option is given.
	ContentRawWithoutOption
	// ContentRawUnlessRich is raw unless the tag's option is "rich".
	ContentRawUnlessRich
)

// Tag defines how a tag is recognized and parsed.
type Tag struct {
	// Name identifies the tag, ignoring ASCII case. It may contain ASCII
	// letters, digits, '-', '_' and '*', up to 32 bytes.
	Name    string
	Content ContentMode
	// ItemOf, if set, names a container tag that this is an item of, as [*] is
	// of [list]. An item is only recognized inside its container, and ends at the
	// next item or at the end of the container.
	ItemOf string
}

var builtins = []Tag{
	{Name: Bold},
	{Name: Italic},
	{Name: Underline},
	{Name: Strike},
	{Name: Color},
	{Name: Font},
	{Name: Size},
	{Name: URL, Content: ContentRawWithoutOption},
	{Name: Email, Content: ContentRawWithoutOption},
	{Name: User, Content: ContentRaw},
	{Name: Image, Content: ContentRaw},
	{Name: Media, Content: ContentRaw},
	{Name: List},
	{Name: ListItem, ItemOf: List},
	{Name: Left},
	{Name: Center},
	{Name: Right},
	{Name: Quote},
	{Name: Spoiler},
	{Name: InlineSpoiler},
	{Name: Code, Content: ContentRawUnlessRich},
	{Name: InlineCode, Content: ContentRawUnlessRich},
	{Name: Indent},
	{Name: Table},
	{Name: TableRow},
	{Name: TableHeader},
	{Name: TableCell},
	{Name: Heading},
	{Name: Plain, Content: ContentRaw},
	{Name: Attach, Content: ContentRaw},
	{Name: Gallery},
}

// AllTags returns the names of every built-in tag.
func AllTags() []string {
	names := make([]string, len(builtins))
	for i, t := range builtins {
		names[i] = t.Name
	}
	return names
}

const maxTagName = 32

// TagSet is the set of tags enabled for a parse. Tags outside it are left as
// literal text. A TagSet never changes once built, so it can be shared freely.
type TagSet struct {
	// A tag's index in tags is its slot. Nodes store slots rather than names,
	// which keeps them small and pointer-free and makes comparison cheap.
	// Slots are private to a set. Slot 0 is always text.
	tags  []Tag
	slots map[string]uint16 // lowercase name -> slot, excluding text
	// containers holds the slot of each tag's ItemOf, or textSlot, by slot.
	containers []uint16
	// packed is a hash table of the names that fit in a packedName, which is
	// faster to search than slots. Its size is a power of two, and it is never
	// full, so a search always ends at an empty entry.
	packed []packedEntry
}

// packedName holds a lowercase name of up to maxPackedName bytes, one per byte.
// No name contains a zero byte, so different names never pack to the same value.
type packedName uint64

const maxPackedName = 8

type packedEntry struct {
	name packedName
	slot uint16 // textSlot if the entry is empty
}

const textSlot = 0

// MustTagSet returns a set of built-in tags. It panics if a name is repeated or
// is not a built-in tag. Use [TagSet.With] to add custom tags.
func MustTagSet(names ...string) *TagSet {
	tags := make([]Tag, len(names))
	for i, name := range names {
		b := slices.IndexFunc(builtins, func(t Tag) bool { return t.Name == strings.ToLower(name) })
		if b < 0 {
			panic(fmt.Sprintf("bbcode: %q is not a built-in tag", name))
		}
		tags[i] = builtins[b]
	}
	set, err := newTagSet(tags)
	if err != nil {
		panic(err)
	}
	return set
}

// With returns a new set containing the tags in s plus the given custom tags.
// s is not modified. A custom tag may use a built-in tag's name if s does not
// already include that tag.
func (s *TagSet) With(custom ...Tag) (*TagSet, error) {
	return newTagSet(slices.Concat(s.tags[1:], custom))
}

func newTagSet(tags []Tag) (*TagSet, error) {
	if len(tags) > math.MaxUint16 {
		return nil, fmt.Errorf("bbcode: too many tags (%d)", len(tags))
	}
	s := &TagSet{
		tags:  append(make([]Tag, 1, len(tags)+1), tags...),
		slots: make(map[string]uint16, len(tags)),

		containers: make([]uint16, len(tags)+1),
	}
	for i := 1; i < len(s.tags); i++ {
		t := &s.tags[i]
		var buf [maxTagName]byte
		folded, ok := foldName(&buf, t.Name)
		if !ok {
			return nil, fmt.Errorf("bbcode: invalid tag name %q", t.Name)
		}
		t.Name = string(folded)
		t.ItemOf = strings.ToLower(t.ItemOf)
		if _, dup := s.slots[t.Name]; dup {
			return nil, fmt.Errorf("bbcode: duplicate tag name %q", t.Name)
		}
		if t.Content > ContentRawUnlessRich {
			return nil, fmt.Errorf("bbcode: tag %q has invalid content mode %d", t.Name, t.Content)
		}
		s.slots[t.Name] = uint16(i)
	}
	for i, t := range s.tags {
		if t.ItemOf == "" {
			continue
		}
		container, ok := s.slots[t.ItemOf]
		if !ok || t.ItemOf == t.Name {
			return nil, fmt.Errorf("bbcode: tag %q needs its container tag %q in the set", t.Name, t.ItemOf)
		}
		s.containers[i] = container
	}
	s.buildPacked()
	return s, nil
}

func (s *TagSet) buildPacked() {
	// Keep the table at most a quarter full so that searches are short.
	size := 4
	for size < 4*len(s.slots) {
		size *= 2
	}
	s.packed = make([]packedEntry, size)
	for slot, t := range s.tags {
		if slot == textSlot || len(t.Name) > maxPackedName {
			continue
		}
		name, _ := packName(t.Name)
		i := name.hash()
		for s.packed[i&uint64(size-1)].slot != textSlot {
			i++
		}
		s.packed[i&uint64(size-1)] = packedEntry{name, uint16(slot)}
	}
}

// lookup finds a tag's slot by name, ignoring ASCII case. It does not allocate.
func (s *TagSet) lookup(name string) (slot uint16, ok bool) {
	if len(name) > maxPackedName {
		return s.lookupLong(name)
	}
	packed, ok := packName(name)
	if !ok {
		return 0, false
	}
	mask := uint64(len(s.packed) - 1)
	for i := packed.hash(); ; i++ {
		e := &s.packed[i&mask]
		if e.slot == textSlot {
			return 0, false
		}
		if e.name == packed {
			return e.slot, true
		}
	}
}

func (s *TagSet) lookupLong(name string) (slot uint16, ok bool) {
	var buf [maxTagName]byte
	folded, ok := foldName(&buf, name)
	if !ok {
		return 0, false
	}
	slot, ok = s.slots[string(folded)]
	return slot, ok
}

// packName lowercases and packs a name of at most maxPackedName bytes,
// reporting whether it is a valid tag name.
func packName(name string) (packed packedName, ok bool) {
	for i := range len(name) {
		c := name[i]
		if !isNameByte(c) {
			return 0, false
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		packed = packed<<8 | packedName(c)
	}
	return packed, len(name) > 0
}

// hash spreads out names that differ in only a few bits. The multiplier is
// 2^64 divided by the golden ratio, and the high bits are the best mixed.
func (n packedName) hash() uint64 { return uint64(n) * 0x9E3779B97F4A7C15 >> 32 }

// foldName lowercases name into buf, reporting whether it is a valid tag name.
func foldName(buf *[maxTagName]byte, name string) ([]byte, bool) {
	if len(name) == 0 || len(name) > maxTagName {
		return nil, false
	}
	for i := range len(name) {
		c := name[i]
		if !isNameByte(c) {
			return nil, false
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return buf[:len(name)], true
}
