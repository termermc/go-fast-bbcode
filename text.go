package bbcode

// EmptyPlainTextHandlers returns plain-text handlers without any tags, to add your own to using [HandlersData.With].
//
// It is meant for sites whose tags have little in common with the built-in ones. Otherwise, start from
// [PlainTextHandlers].
//
// The output is not escaped, so it must not be put in a page as it is. The [html/template] package escapes it by
// default.
func EmptyPlainTextHandlers() Handlers {
	return EmptyPlainTextHandlersData[struct{}]()
}

// EmptyPlainTextHandlersData is like [EmptyPlainTextHandlers], for use with handlers that use the caller's own data.
func EmptyPlainTextHandlersData[T any]() HandlersData[T] {
	return HandlersData[T]{plain: true}
}

// PlainTextHandlers returns handlers that render the built-in tags as plain text, for things like previews and
// notifications.
//
// Formatting tags and quotes show only their contents. [Image], [Media], [Attach] and [Gallery] are omitted. [Spoiler]
// and [InlineSpoiler] are replaced with "[spoiler]".
//
// The output is not escaped, so it must not be put in a page as it is. The [html/template] package escapes it by
// default.
func PlainTextHandlers() Handlers {
	return PlainTextHandlersData[struct{}]()
}

// PlainTextHandlersData is like [PlainTextHandlers], for use with handlers that use the caller's own data.
func PlainTextHandlersData[T any]() HandlersData[T] {
	h := HandlersData[T]{
		plain: true,
		byName: map[string]HandlerData[T]{
			Image.Name:         Omit[T],
			Media.Name:         Omit[T],
			Attach.Name:        Omit[T],
			Gallery.Name:       Omit[T],
			InlineSpoiler.Name: textSpoiler[T],
			Spoiler.Name: func(w *WriterData[T], n Node) {
				w.Edge()
				textSpoiler(w, n)
				w.Edge()
			},
		},
	}
	for _, tag := range []Tag{List, ListItem, Left, Center, Right, Quote, Code, Indent,
		Table, TableRow, TableHeader, TableCell, Heading} {
		h.byName[tag.Name] = textBlock[T]
	}
	// These show their contents. They are listed so that Handlers.Unhandled doesn't report them.
	for _, tag := range []Tag{Bold, Italic, Underline, Strike, Color, Font, Size, URL, Email, User, InlineCode,
		Plain} {
		h.byName[tag.Name] = nil
	}
	return h
}

// Omit is a [Handler] or [HandlerData] that shows nothing.
func Omit[T any](*WriterData[T], Node) {}

func textSpoiler[T any](w *WriterData[T], _ Node) {
	w.Text("[spoiler]")
}

// textBlock puts a tag's contents on their own line.
func textBlock[T any](w *WriterData[T], n Node) {
	w.Edge()
	w.Children(n)
	w.Edge()
}
