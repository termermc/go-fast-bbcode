package bbcode

import _ "embed"

// CSS is a stylesheet for the output of [HTMLHandlers], which should be placed in an element with the class "bbcode".
// It works in both light and dark pages.
//
// Pages that don't use it need their own styles for ".bbcode-spoiler", or the contents of [InlineSpoiler] are visible.
//
//go:embed bbcode.css
var CSS string
