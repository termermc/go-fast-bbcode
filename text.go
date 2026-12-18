package bbcode

// EmptyPlainTextHandlers returns plain-text handlers without any tags, to add your own to using [Handlers.With].
//
// It is meant for sites whose tags have little in common with the built-in ones. Otherwise, start from
// [PlainTextHandlers].
//
// The output is not escaped, so it must not be put in a page as it is. The [html/template] package escapes it by
// default.
func EmptyPlainTextHandlers[T any]() Handlers[T] {
	return Handlers[T]{plain: true}
}

// PlainTextHandlers returns handlers that render the built-in tags as plain text, for things like previews and
// notifications.
//
// Formatting tags and quotes show only their contents. [Image], [Media], [Attach] and [Gallery] are omitted. [Spoiler]
// and [InlineSpoiler] are replaced with "[spoiler]".
//
// The output is not escaped, so it must not be put in a page as it is. The [html/template] package escapes it by
// default.
func PlainTextHandlers[T any]() Handlers[T] {
	h := Handlers[T]{
		plain: true,
		byName: map[string]Handler[T]{
			Image:         Omit[T],
			Media:         Omit[T],
			Attach:        Omit[T],
			Gallery:       Omit[T],
			InlineSpoiler: textSpoiler[T],
			Spoiler: func(w *Writer[T], n Node) {
				w.Edge()
				textSpoiler(w, n)
				w.Edge()
			},
		},
	}
	for _, tag := range []string{List, ListItem, Left, Center, Right, Quote, Code, Indent,
		Table, TableRow, TableHeader, TableCell, Heading} {
		h.byName[tag] = textBlock[T]
	}
	// These show their contents. They are listed so that Handlers.Unhandled doesn't report them.
	for _, tag := range []string{Bold, Italic, Underline, Strike, Color, Font, Size, URL, Email, User, InlineCode,
		Plain} {
		h.byName[tag] = nil
	}
	return h
}

// Omit is a [Handler] that shows nothing.
func Omit[T any](*Writer[T], Node) {}

func textSpoiler[T any](w *Writer[T], _ Node) { w.Text("[spoiler]") }

// textBlock puts a tag's contents on their own line.
func textBlock[T any](w *Writer[T], n Node) {
	w.Edge()
	w.Children(n)
	w.Edge()
}
