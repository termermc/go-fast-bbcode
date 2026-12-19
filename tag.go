package bbcode

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Text is what [Node.Tag] returns for plain text, which is not a tag.
const Text = ""

// The tags that this package defines. They are ordinary [Tag] values, no different from ones you define yourself. Treat
// them as constants. To change one, modify a copy:
//
//	rawQuote := bbcode.Quote
//	rawQuote.Content = bbcode.ContentRaw
var (
	// Bold is the BBCode [b] tag.
	Bold = Tag{Name: "b"}

	// Italic is the BBCode [i] tag.
	Italic = Tag{Name: "i"}

	// Underline is the BBCode [u] tag.
	Underline = Tag{Name: "u"}

	// Strike is the BBCode [s] tag.
	Strike = Tag{Name: "s"}

	// Color is the BBCode [color=red] tag.
	Color = Tag{Name: "color"}

	// Font is the BBCode [font=name] tag.
	Font = Tag{Name: "font"}

	// Size is the BBCode [size=1] tag.
	Size = Tag{Name: "size"}

	// URL is the BBCode [url]target[/url] or [url=target] tag.
	URL = Tag{Name: "url", Content: ContentRawWithoutOption, Category: CategoryLink}

	// Email is the BBCode [email]address[/email] or [email=address] tag.
	Email = Tag{Name: "email", Content: ContentRawWithoutOption, Category: CategoryLink}

	// User is the BBCode [user=id]name[/user] tag.
	User = Tag{Name: "user", Content: ContentRaw}

	// Image is the BBCode [img]url[/img] tag.
	Image = Tag{Name: "img", Content: ContentRaw}

	// Media is the BBCode [media=site]id[/media] tag.
	Media = Tag{Name: "media", Content: ContentRaw}

	// List is the BBCode [list] or [list=1] tag.
	List = Tag{Name: "list"}

	// ListItem is the BBCode [*] tag.
	ListItem = Tag{Name: "*", ItemOf: List.Name}

	// Left is the BBCode [left] tag.
	Left = Tag{Name: "left"}

	// Center is the BBCode [center] tag.
	Center = Tag{Name: "center"}

	// Right is the BBCode [right] tag.
	Right = Tag{Name: "right"}

	// Quote is the BBCode [quote] or [quote=source] tag.
	Quote = Tag{Name: "quote"}

	// Spoiler is the BBCode [spoiler] or [spoiler=title] tag.
	Spoiler = Tag{Name: "spoiler"}

	// InlineSpoiler is the BBCode [ispoiler] tag.
	InlineSpoiler = Tag{Name: "ispoiler", Category: CategoryClickable}

	// Code is the BBCode [code] or [code=language] tag.
	Code = Tag{Name: "code", Content: ContentRawUnlessRich}

	// InlineCode is the BBCode [icode] tag.
	InlineCode = Tag{Name: "icode", Content: ContentRawUnlessRich}

	// Indent is the BBCode [indent] or [indent=2] tag.
	Indent = Tag{Name: "indent"}

	// Table is the BBCode [table] tag.
	Table = Tag{Name: "table"}

	// TableRow is the BBCode [tr] tag.
	TableRow = Tag{Name: "tr"}

	// TableHeader is the BBCode [th] tag.
	TableHeader = Tag{Name: "th"}

	// TableCell is the BBCode [td] tag.
	TableCell = Tag{Name: "td"}

	// Heading is the BBCode [heading=1] tag.
	Heading = Tag{Name: "heading", Category: CategoryHeading}

	// Plain is the BBCode [plain] tag.
	Plain = Tag{Name: "plain", Content: ContentRaw}

	// Attach is the BBCode [attach]id[/attach] or [attach=full] tag.
	Attach = Tag{Name: "attach", Content: ContentRaw}

	// Gallery is the BBCode [gallery=media, id] tag.
	Gallery = Tag{Name: "gallery"}
)

// ContentMode controls whether BBCode inside a tag is parsed.
type ContentMode uint8

const (
	// ContentParsed parses nested tags.
	ContentParsed ContentMode = iota

	// ContentRaw treats everything up to the first matching closing tag as text. If there is no closing tag, the
	// opening tag is itself text.
	ContentRaw

	// ContentRawWithoutOption is raw unless the tag has an option. It suits tags like [url], whose content is the
	// target when no option is given.
	ContentRawWithoutOption

	// ContentRawUnlessRich is raw unless the tag's option is "rich".
	ContentRawUnlessRich
)

// TagCategory is a set of flags that say what kind of tag a [Tag] is. Handlers use them to enforce rules such as "no
// links inside links" without knowing the name of every tag. Combine categories using the | operator.
//
// The lower 32 bits are reserved for this package, including those that have no meaning yet. The upper 32 bits are for
// defining your own categories, starting from [CategoryCustom].
type TagCategory uint64

const (
	// CategoryLink is for tags that are shown as links, which can't be inside each other. [URL] and [Email] have it.
	CategoryLink TagCategory = 1 << iota

	// CategoryClickable is for tags that do something when clicked, so can't be inside a link. [InlineSpoiler] has it.
	// Links don't need it.
	CategoryClickable

	// CategoryHeading is for tags that are shown as headings, which can't be inside each other. [Heading] has it.
	CategoryHeading
)

// CategoryCustom is the first category that isn't reserved for this package. Use it to define your own:
//
//	const (
//		CategoryGame bbcode.TagCategory = bbcode.CategoryCustom << iota
//		CategoryEmbed
//	)
const CategoryCustom TagCategory = 1 << 32

// Tag defines how a tag is recognized and parsed.
type Tag struct {
	// Name identifies the tag, ignoring ASCII case. It may contain ASCII letters, digits, '-', '_' and '*', up to 32
	// bytes.
	Name string

	Content ContentMode

	// ItemOf, if set, names a container tag that this is an item of, as [*] is of [list]. An item is only recognized
	// inside its container, and ends at the next item or at the end of the container.
	ItemOf string

	// Category is the categories that the tag belongs to, if any. It doesn't affect parsing, only what handlers do.
	Category TagCategory
}

// AllTags returns every tag that this package defines, for use with [NewTagSet]. The slice is a new copy that the
// caller may modify.
//
// Since this function allocates a new slice, it is recommended to call this once for your program if you need it,
// storing it as a top-level variable.
//
// IMPORTANT: Later versions may add tags, so where only certain tags should be allowed, list them explicitly instead.
func AllTags() []Tag {
	return []Tag{
		Bold,
		Italic,
		Underline,
		Strike,
		Color,
		Font,
		Size,
		URL,
		Email,
		User,
		Image,
		Media,
		List,
		ListItem,
		Left,
		Center,
		Right,
		Quote,
		Spoiler,
		InlineSpoiler,
		Code,
		InlineCode,
		Indent,
		Table,
		TableRow,
		TableHeader,
		TableCell,
		Heading,
		Plain,
		Attach,
		Gallery,
	}
}

const maxTagName = 32

// TagSet is the set of tags enabled for a parse. Tags outside it are left as literal text. A TagSet never changes once
// built, so it can be shared freely.
type TagSet struct {
	// A tag's index in tags is its slot. Nodes store slots rather than names, which keeps them small and pointer-free
	// and makes comparison cheap.
	// Slots are private to a set. Slot 0 is always text.
	tags []Tag

	// lowercase name -> slot, excluding text
	slots map[string]uint16

	// containers holds the slot of each tag's ItemOf, or textSlot, by slot.
	containers []uint16

	// packed is a hash table of the names that fit in a packedName, which is faster to search than slots. Its size is a
	// power of two, and it is never full, so a search always ends at an empty entry.
	packed []packedEntry
}

// nameChars is every character allowed in a tag name, in lowercase.
const nameChars = "abcdefghijklmnopqrstuvwxyz0123456789-_*"

// nameCodes maps each byte to its position in nameChars, counting from 1 and ignoring case. Bytes that can't be in a
// name are 0.
var nameCodes = func() (codes [256]uint8) {
	for i, c := range []byte(nameChars) {
		codes[c] = uint8(i + 1)
		if c >= 'a' && c <= 'z' {
			codes[c-'a'+'A'] = codes[c]
		}
	}
	return codes
}()

// packedName holds a name of up to maxPackedName bytes as a number in base 40, whose digits are the nameCodes of its
// characters. Since no digit is 0, different names never pack to the same value.
type packedName uint64

const packedBase = len(nameChars) + 1

// maxPackedName is the most base 40 digits that always fit in 64 bits.
const maxPackedName = 12

type packedEntry struct {
	name packedName

	// textSlot if the entry is empty
	slot uint16
}

const textSlot = 0

// NewTagSet returns a set of the given tags. It returns an error if a tag is invalid, if two have the same name, or if
// an item's container is missing, such as [ListItem] without [List].
func NewTagSet(tags ...Tag) (*TagSet, error) {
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

// MustTagSet is like [NewTagSet], but panics if there is an error. It is meant for sets that are fixed at compile time,
// such as those in package-level variables.
func MustTagSet(tags ...Tag) *TagSet {
	return mustSet(NewTagSet(tags...))
}

// With returns a new set containing the tags in s plus the given ones. It returns an error in the same cases as
// [NewTagSet]. To replace a tag, remove it using [TagSet.Without] first. s is not modified.
func (s *TagSet) With(tags ...Tag) (*TagSet, error) {
	return NewTagSet(slices.Concat(s.tags[1:], tags)...)
}

// MustWith is like [TagSet.With], but panics if there is an error. It is meant for sets that are fixed at compile time,
// such as those in package-level variables.
func (s *TagSet) MustWith(tags ...Tag) *TagSet {
	return mustSet(s.With(tags...))
}

// Without returns a new set containing the tags in s except the given ones, which are matched by name only. It also
// leaves out any items of those tags, such as [ListItem] if [List] is removed. It returns an error if a tag is not in
// s. s is not modified.
//
// The tags used in tables are not items, so to disallow tables, remove [Table], [TableRow], [TableHeader] and
// [TableCell].
func (s *TagSet) Without(tags ...Tag) (*TagSet, error) {
	removed := make(map[string]bool, len(tags))
	for _, t := range tags {
		slot, ok := s.lookup(t.Name)
		if !ok {
			return nil, fmt.Errorf("bbcode: tag %q is not in the set", t.Name)
		}
		removed[s.tags[slot].Name] = true
	}

	// An item may itself have items, so repeat until there is nothing more to remove.
	kept := slices.Clone(s.tags[1:])
	for before := -1; before != len(kept); {
		before = len(kept)
		kept = slices.DeleteFunc(kept, func(t Tag) bool {
			if removed[t.ItemOf] {
				removed[t.Name] = true
			}
			return removed[t.Name]
		})
	}

	return NewTagSet(kept...)
}

// MustWithout is like [TagSet.Without], but panics if there is an error. It is meant for sets that are fixed at compile
// time, such as those in package-level variables.
func (s *TagSet) MustWithout(tags ...Tag) *TagSet {
	return mustSet(s.Without(tags...))
}

func mustSet(set *TagSet, err error) *TagSet {
	if err != nil {
		panic(err)
	}
	return set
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

// packName packs a name of at most maxPackedName bytes, ignoring case, and returns whether it is a valid tag name.
func packName(name string) (packed packedName, ok bool) {
	for i := range len(name) {
		code := nameCodes[name[i]]
		if code == 0 {
			return 0, false
		}
		packed = packed*packedName(packedBase) + packedName(code)
	}
	return packed, len(name) > 0
}

// hash spreads out names that differ in only a few bits (Fibonacci hashing). The multiplier is 2^64 divided by the
// golden ratio. The low bits of the product are poorly mixed, so they are dropped.
func (n packedName) hash() uint64 {
	return uint64(n) * 0x9E3779B97F4A7C15 >> 32
}

// foldName lowercases name into buf, returning whether it is a valid tag name.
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
