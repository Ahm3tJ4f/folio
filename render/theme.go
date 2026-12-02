package render

import (
	glamansi "charm.land/glamour/v2/ansi"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
)

// A Palette holds the colors of one variant of the Flexoki theme. See
// https://stephango.com/flexoki.
type Palette struct {
	Paper     string // the page
	Code      string // the panel behind code
	Highlight string // the background of search matches
	Text      string // body text
	Strong    string // strong text, the title, and first-level headings
	Muted     string // quotes, captions, and the status line
	Faint     string // link addresses, rules, and deleted text
	Red       string
	Orange    string
	Yellow    string
	Green     string
	Cyan      string
	Blue      string
	Purple    string
	Magenta   string
}

var (
	// Themes holds the palettes by the names of their themes.
	Themes = map[string]Palette{
		"dark":  Dark,
		"light": Light,
	}

	// Dark is the dark variant of the Flexoki palette.
	Dark = Palette{
		Paper:     "#100F0F",
		Code:      "#1C1B1A",
		Highlight: "#343331",
		Text:      "#CECDC3",
		Strong:    "#E6E4D9",
		Muted:     "#878580",
		Faint:     "#575653",
		Red:       "#D14D41",
		Orange:    "#DA702C",
		Yellow:    "#D0A215",
		Green:     "#879A39",
		Cyan:      "#3AA99F",
		Blue:      "#4385BE",
		Purple:    "#8B7EC8",
		Magenta:   "#CE5D97",
	}

	// Light is the light variant of the Flexoki palette.
	Light = Palette{
		Paper:     "#FFFCF0",
		Code:      "#F2F0E5",
		Highlight: "#DAD8CE",
		Text:      "#282726",
		Strong:    "#100F0F",
		Muted:     "#6F6E69",
		Faint:     "#B7B5AC",
		Red:       "#AF3029",
		Orange:    "#BC5215",
		Yellow:    "#AD8301",
		Green:     "#66800B",
		Cyan:      "#24837B",
		Blue:      "#205EA6",
		Purple:    "#5E409D",
		Magenta:   "#A02F6F",
	}
)

// styles holds everything a page is drawn with, in the colors of one
// palette.
type styles struct {
	title     lipgloss.Style // the name of the document
	rule      lipgloss.Style // the rule after a second-level heading
	quoteBar  lipgloss.Style // the bar beside a quote
	marker    lipgloss.Style // bullets, numbers, and task marks
	tableRule lipgloss.Style // the rule under the header of a table
	ornament  lipgloss.Style // a thematic break
	caption   lipgloss.Style // the language of a code block
	panel     lipgloss.Style // the background of a code block

	body   glamansi.StyleConfig // glamour styles for text
	quote  glamansi.StyleConfig // glamour styles for the text of quotes
	strong glamansi.StyleConfig // glamour styles for table headers and terms

	code   *chroma.Style                       // the colors of code
	tokens map[chroma.TokenType]lipgloss.Style // code styles, made on first use
}

// newStyles returns the styles of a page in the colors of the palette.
func newStyles(p Palette) *styles {
	fg := func(c string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(c))
	}

	s := &styles{
		title:     fg(p.Strong).Bold(true),
		rule:      fg(p.Faint),
		quoteBar:  fg(p.Text),
		marker:    fg(p.Orange),
		tableRule: fg(p.Muted),
		ornament:  fg(p.Faint),
		caption:   fg(p.Muted).Italic(true),
		panel:     lipgloss.NewStyle().Background(lipgloss.Color(p.Code)),
		body:      glamourStyle(p),
		quote:     glamourStyle(p),
		strong:    glamourStyle(p),
		code:      chromaStyle(p),
		tokens:    map[chroma.TokenType]lipgloss.Style{},
	}
	s.quote.Document.Color = &p.Muted
	s.quote.Document.Italic = new(true)
	s.strong.Document.Color = &p.Strong
	s.strong.Document.Bold = new(true)
	return s
}

// token returns the style of code of the token type: its color in the
// palette, on the panel.
func (s *styles) token(t chroma.TokenType) lipgloss.Style {
	if style, ok := s.tokens[t]; ok {
		return style
	}

	entry := s.code.Get(t)
	style := s.panel.
		Bold(entry.Bold == chroma.Yes).
		Italic(entry.Italic == chroma.Yes).
		Underline(entry.Underline == chroma.Yes)
	if entry.Colour.IsSet() {
		style = style.Foreground(lipgloss.Color(entry.Colour.String()))
	}

	s.tokens[t] = style
	return style
}

// glamourStyle returns the glamour styles for the palette. Glamour draws
// only the text of the page: headings, paragraphs, and the text in quotes,
// lists, and tables. Folio lays out the blocks around the text itself, so
// their glamour styles are left empty.
func glamourStyle(p Palette) glamansi.StyleConfig {
	return glamansi.StyleConfig{
		Document: glamansi.StyleBlock{
			// Set only the color here. The other attributes of the
			// document apply to all of its text.
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Text},
		},
		Heading: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Strong, Bold: new(true)},
		},
		H2: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Orange},
		},
		H3: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Purple, Prefix: "◆ "},
		},
		H4: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Green, Prefix: "◇ "},
		},
		H5: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Yellow, Prefix: "› "},
		},
		H6: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Muted, Bold: new(false), Italic: new(true)},
		},
		Strikethrough: glamansi.StylePrimitive{Color: &p.Faint, CrossedOut: new(true)},
		Emph:          glamansi.StylePrimitive{Italic: new(true)},
		Strong:        glamansi.StylePrimitive{Color: &p.Strong, Bold: new(true)},
		Link:          glamansi.StylePrimitive{Color: &p.Faint},
		LinkText:      glamansi.StylePrimitive{Color: &p.Blue},
		Image:         glamansi.StylePrimitive{Color: &p.Faint},
		ImageText:     glamansi.StylePrimitive{Color: &p.Muted, Format: "▣ {{.text}}"},
		Code: glamansi.StyleBlock{
			StylePrimitive: glamansi.StylePrimitive{Color: &p.Cyan, BackgroundColor: &p.Code},
		},
	}
}

// chromaStyle returns the colors of code in the palette.
func chromaStyle(p Palette) *chroma.Style {
	return chroma.MustNewStyle("flexoki", chroma.StyleEntries{
		chroma.Text:                p.Text,
		chroma.Error:               p.Red,
		chroma.Comment:             "italic " + p.Faint,
		chroma.CommentPreproc:      p.Magenta,
		chroma.Keyword:             p.Green,
		chroma.KeywordNamespace:    p.Red,
		chroma.KeywordType:         p.Yellow,
		chroma.Operator:            p.Muted,
		chroma.Punctuation:         p.Muted,
		chroma.NameBuiltin:         p.Blue,
		chroma.NameTag:             p.Blue,
		chroma.NameAttribute:       p.Yellow,
		chroma.NameClass:           p.Yellow,
		chroma.NameConstant:        p.Yellow,
		chroma.NameDecorator:       p.Magenta,
		chroma.NameFunction:        p.Orange,
		chroma.LiteralNumber:       p.Purple,
		chroma.LiteralString:       p.Cyan,
		chroma.LiteralStringEscape: p.Magenta,
		chroma.GenericDeleted:      p.Red,
		chroma.GenericEmph:         "italic",
		chroma.GenericInserted:     p.Green,
		chroma.GenericStrong:       "bold",
		chroma.GenericSubheading:   p.Orange,
	})
}
