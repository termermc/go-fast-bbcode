//go:build !esgo

package bbcode

import (
	"math"
	"strconv"
	"sync"
	"unsafe"
)

// This file holds what differs when compiled to JavaScript. See platform_esgo.go.

// buffer holds output.
type buffer = []byte

func appendText(b buffer, s string) buffer { return append(b, s...) }

func appendByte(b buffer, c byte) buffer { return append(b, c) }

func appendInt(b buffer, n int) buffer { return strconv.AppendInt(b, int64(n), 10) }

func appendFloat(b buffer, f float64) buffer { return strconv.AppendFloat(b, f, 'f', -1, 64) }

// recycle returns s without its elements, or nil if it is too large to keep.
func recycle[T any](s []T) []T {
	var zero T
	if uintptr(cap(s))*unsafe.Sizeof(zero) > maxRetained {
		return nil
	}
	return s[:0]
}

// checkLen panics if src is too long for 32-bit offsets.
func checkLen(src string) {
	if uint64(len(src)) > math.MaxUint32 {
		panic("bbcode: source is larger than 4 GiB")
	}
}

// pool is a [sync.Pool] of *T.
type pool[T any] struct {
	pool sync.Pool
}

// get returns nil if the pool is empty.
func (p *pool[T]) get() *T {
	x, _ := p.pool.Get().(*T)
	return x
}

func (p *pool[T]) put(x *T) {
	p.pool.Put(x)
}

// packedTable is a hash table of the names that fit in a packedName, which is faster to search than TagSet.slots. Its size
// is a power of two, and it is never full, so a search always ends at an empty entry.
type packedTable struct {
	packed []packedEntry
}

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

func (s *TagSet) buildTable() {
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

func recycleBuffer(b buffer) buffer { return recycle(b) }

// textFrom is Text for when the first clean bytes of s are known to have nothing to replace.
func (w *WriterData[T]) textFrom(s string, clean int) {
	if w.singleLine || w.maxLen > 0 {
		w.textSlow(s)
		return
	}
	special := &htmlSpecial
	if w.plain {
		special = &plainSpecial
	}
	start := 0
	for i := clean; i < len(s); i++ {
		c := s[i]
		if !special[c] {
			continue
		}
		if start < i {
			w.flushBreaks()
			w.buf = appendText(w.buf, s[start:i])
		}
		start = i + 1
		switch {
		case c == '\n':
			w.lineBreakSeen()
		case c == '\r' && start < len(s) && s[start] == '\n':
			// Part of the line break.
		default:
			w.flushBreaks()
			w.buf = appendEntity(w.buf, c)
		}
	}
	if start < len(s) {
		w.flushBreaks()
		w.buf = appendText(w.buf, s[start:])
	}
}
