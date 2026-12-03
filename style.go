package folio

import (
	"strings"
)

// A Style is how a run of text looks. The zero value changes nothing: text
// in a zero Style looks like the text around it.
//
// Styles nest. A style inside another one keeps the colors of the outer
// style unless it sets its own, and it adds its attributes to those of the
// outer style.
type Style struct {
	// Color is the color of the text.
	Color Color `json:"color,omitempty" desc:"The color of the text."`
	// Background is the color behind the text.
	Background Color `json:"background,omitempty" desc:"The color behind the text."`

	Bold          bool `json:"bold,omitempty" desc:"Show the text in bold."`
	Italic        bool `json:"italic,omitempty" desc:"Show the text in italics."`
	Underline     bool `json:"underline,omitempty" desc:"Underline the text."`
	Strikethrough bool `json:"strikethrough,omitempty" desc:"Strike the text through."`
	Faint         bool `json:"faint,omitempty" desc:"Show the text with less intensity."`
}

// The attributes of a resolved style.
const (
	attrBold uint8 = 1 << iota
	attrItalic
	attrUnderline
	attrStrikethrough
	attrFaint
)

// A cstyle is a style that is ready to be drawn: its colors are resolved.
// It is comparable, so it can be the key of a map.
type cstyle struct {
	fg, bg rcolor
	attrs  uint8
}

// with returns the style s with the style child inside it. The child keeps
// the colors of s unless it sets its own.
func (s cstyle) with(child cstyle) cstyle {
	if child.fg.isSet() {
		s.fg = child.fg
	}
	if child.bg.isSet() {
		s.bg = child.bg
	}
	s.attrs |= child.attrs
	return s
}

// sgr returns the escape sequence that selects the style in the color
// profile, or the empty string if the profile shows no styles or the style
// changes nothing.
func (s cstyle) sgr(profile ColorProfile) string {
	if profile <= NoTTY {
		return ""
	}

	var b strings.Builder
	if s.attrs&attrBold != 0 {
		writeParam(&b, "1")
	}
	if s.attrs&attrFaint != 0 {
		writeParam(&b, "2")
	}
	if s.attrs&attrItalic != 0 {
		writeParam(&b, "3")
	}
	if s.attrs&attrUnderline != 0 {
		writeParam(&b, "4")
	}
	if s.attrs&attrStrikethrough != 0 {
		writeParam(&b, "9")
	}
	s.fg.writeSGR(&b, profile, false)
	s.bg.writeSGR(&b, profile, true)

	if b.Len() == 0 {
		return ""
	}
	return "\x1b[" + b.String() + "m"
}

// resetSGR is the escape sequence that ends a style.
const resetSGR = "\x1b[m"
