package bbcode

import "strings"

// maxTagLen limits the length in bytes of one opening tag, including its attributes. It bounds the work wasted on text
// that only looks like a tag.
const maxTagLen = 4096

// Parse parses src, recognizing only the tags in set. It never fails: anything that is not a valid tag is kept as text.
//
//   - Opening tags are [tag], [tag=option], [tag="option"] or [tag name=value other="value"]. A quoted option can be
//     followed by attributes, while an unquoted one extends to the next ']'. Quotes may be single or double, there are
//     no escapes, and a tag can't span lines.
//   - A closing tag also closes any unclosed tags inside the one it matches. If it matches nothing, it is text.
//   - Tags still open at the end of src are closed there, except that a tag with raw content is text if it has no
//     closing tag.
//
// The returned Doc is valid until [Parser.Reset]. Parse panics if src is larger than 4 GiB.
func (p *Parser) Parse(src string, set *TagSet) *Doc {
	i := strings.IndexByte(src, '[')
	if i < 0 {
		return p.parseText(src, set)
	}
	p.begin(src, set)
	// src[textStart:pos] is text not yet added.
	pos := 0
	textStart := 0
	for ; i >= 0; i = strings.IndexByte(src[pos:], '[') {
		pos += i
		end, ok := p.parseTag(textStart, pos)
		if ok {
			pos = end
			textStart = end
		} else {
			pos++
		}
	}
	p.addText(span{uint32(textStart), uint32(len(src))})
	return p.finish()
}

// parseText is Parse for when src has no tags. It skips setting up what is only needed for them.
func (p *Parser) parseText(src string, set *TagSet) *Doc {
	checkLen(src)
	nodeBase := len(p.nodes)
	if src != "" {
		all := span{0, uint32(len(src))}
		p.nodes = append(p.nodes, node{
			outer:  all,
			inner:  all,
			parent: noParent,
			next:   1,
		})
	}
	return p.addDoc(src, set, nodeBase, len(p.attrs))
}

// parseTag handles the tag starting at src[start], if there is one, and returns the position to resume from. If it
// returns true, it has also added the pending text from textStart to start.
func (p *Parser) parseTag(textStart int, start int) (end int, ok bool) {
	src := p.src
	pending := span{uint32(textStart), uint32(start)}

	if strings.HasPrefix(src[start:], "[/") {
		nameEnd := skipName(src, start+2)
		if nameEnd == len(src) || src[nameEnd] != ']' {
			return 0, false
		}
		slot, ok := p.set.lookup(src[start+2 : nameEnd])
		if !ok || p.slots[slot].open == 0 {
			return 0, false
		}
		end = nameEnd + 1
		p.addText(pending)
		p.closeTag(slot, span{uint32(start), uint32(end)})
		return end, true
	}

	nameEnd := skipName(src, start+1)
	slot, ok := p.set.lookup(src[start+1 : nameEnd])
	if !ok {
		return 0, false
	}
	firstAttr := p.nextAttr()
	end, ok = p.parseAttrs(nameEnd, min(len(src), start+maxTagLen))
	if !ok {
		p.dropAttrs(firstAttr)
		return 0, false
	}
	tag := span{uint32(start), uint32(end)}

	container := p.set.containers[slot]
	if container != textSlot && p.slots[container].open == 0 {
		p.dropAttrs(firstAttr)
		return 0, false
	}

	// Find the end of raw content first, as without one this isn't a tag.
	raw := p.isRaw(slot, firstAttr)
	var closing span
	if raw {
		if closing, ok = p.findClosing(slot, end); !ok {
			p.dropAttrs(firstAttr)
			return 0, false
		}
	}

	p.addText(pending)
	if container != textSlot {
		// End the previous item, along with anything left open in it.
		for p.stack[len(p.stack)-1].slot != container {
			p.closeTop(tag.start, tag.start)
		}
	}
	if !p.openTag(slot, tag, firstAttr) {
		p.dropAttrs(firstAttr)
		p.addText(tag)
		return end, true
	}
	if raw {
		p.addText(span{tag.end, closing.start})
		p.closeTag(slot, closing)
		end = int(closing.end)
	}
	return end, true
}

// parseAttrs parses what follows a tag name at src[pos], up to and including the ']', without looking beyond limit. It
// returns the position after the ']'.
func (p *Parser) parseAttrs(pos, limit int) (end int, ok bool) {
	src := p.src[:limit]
	first := p.nextAttr()

	if pos < limit && src[pos] == '=' {
		pos++
		value, next, ok := quoted(src, pos)
		if !ok {
			// An unquoted option is everything up to the ']'.
			n := strings.IndexByte(src[pos:], ']')
			if n < 0 || strings.IndexByte(src[pos:pos+n], '\n') >= 0 {
				return 0, false
			}
			value = span{uint32(pos), uint32(pos + n)}
			next = pos + n
		}
		p.addAttr(first, attr{value: value})
		pos = next
	}

	for {
		attrStart := pos
		for pos < limit && isBlank(src[pos]) {
			pos++
		}
		if pos == limit {
			return 0, false
		}
		if src[pos] == ']' {
			return pos + 1, true
		}
		// Values are required, or "[i think]" would be an italic tag.
		nameEnd := skipName(src, pos)
		if pos == attrStart || nameEnd == pos || nameEnd == limit || src[nameEnd] != '=' {
			return 0, false
		}
		name := span{uint32(pos), uint32(nameEnd)}
		pos = nameEnd + 1
		value, next, ok := quoted(src, pos)
		if !ok {
			next = pos
			for next < limit && src[next] != ']' && src[next] != '\n' && !isBlank(src[next]) {
				next++
			}
			value = span{uint32(pos), uint32(next)}
		}
		if !p.addAttr(first, attr{name: name, value: value}) {
			return 0, false
		}
		pos = next
	}
}

// quoted parses a quoted value at src[pos], returning the value without its quotes and the position after it. The
// closing quote must be followed by a blank or ']'.
func quoted(src string, pos int) (value span, end int, ok bool) {
	if pos == len(src) || src[pos] != '"' && src[pos] != '\'' {
		return span{}, 0, false
	}
	n := strings.IndexByte(src[pos+1:], src[pos])
	if n < 0 || strings.IndexByte(src[pos+1:pos+1+n], '\n') >= 0 {
		return span{}, 0, false
	}
	end = pos + n + 2
	if end == len(src) || src[end] != ']' && !isBlank(src[end]) {
		return span{}, 0, false
	}
	return span{uint32(pos + 1), uint32(end - 1)}, end, true
}

// isRaw returns whether the tag about to be opened has raw content.
func (p *Parser) isRaw(slot uint16, firstAttr uint32) bool {
	mode := p.set.tags[slot].Content
	if mode == ContentParsed || mode == ContentRaw {
		return mode == ContentRaw
	}
	// An option is always the first attribute, and has no name.
	var option string
	hasOption := false
	if firstAttr < p.nextAttr() {
		a := p.attrs[p.attrBase+int(firstAttr)]
		hasOption = a.name.start == a.name.end
		option = a.value.of(p.src)
	}
	if mode == ContentRawWithoutOption {
		return !hasOption
	}
	return !hasOption || !strings.EqualFold(option, "rich")
}

// findClosing finds the first closing tag for slot at or after src[pos]. Once it has found one, later calls for the same
// slot must not have a lower pos.
func (p *Parser) findClosing(slot uint16, pos int) (closing span, ok bool) {
	// Searching again after a failure would make input like "[code][code]..." take quadratic time. So would searching
	// again for a closing tag that wasn't used, as happens when tags are nested too deeply.
	state := &p.slots[slot]
	if state.noClosing {
		return span{}, false
	}
	name := p.set.tags[slot].Name
	if state.closing != 0 && int(state.closing) >= pos {
		return span{state.closing, state.closing + uint32(len("[/]")+len(name))}, true
	}
	for {
		i := strings.Index(p.src[pos:], "[/")
		if i < 0 {
			state.noClosing = true
			return span{}, false
		}
		start := pos + i
		pos = start + 2
		end := pos + len(name)
		if end < len(p.src) && p.src[end] == ']' && strings.EqualFold(p.src[pos:end], name) {
			state.closing = uint32(start)
			return span{uint32(start), uint32(end + 1)}, true
		}
	}
}

// skipName returns the position after the name at src[pos], stopping early if the name is too long to be valid.
func skipName(src string, pos int) int {
	limit := min(len(src), pos+maxTagName+1)
	for pos < limit && isNameByte(src[pos]) {
		pos++
	}
	return pos
}

func isNameByte(c byte) bool {
	return nameCodes[c] != 0
}

func isBlank(c byte) bool {
	return c == ' ' || c == '\t'
}
