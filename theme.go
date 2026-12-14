package folio

// The appearances of a theme.
const (
	// Dark is the appearance of a theme with a dark paper.
	Dark = "dark"
	// Light is the appearance of a theme with a light paper.
	Light = "light"
)

// A Theme tells how a page looks: its colors, and the marks that it draws
// around the text, such as bullets and rules.
//
// A theme has three layers. The Palette gives names to a small set of
// colors. The element styles, such as H1 and Blockquote, tell how each part
// of a document looks, and they usually name colors of the palette. Syntax
// tells how the code in code blocks looks.
//
// The easy way to make a theme is to start from one that exists. Get it
// with [LookupTheme], [DefaultTheme], or [NewTheme], and then change its
// fields. A theme can also come from a JSON file: see [ParseTheme].
type Theme struct {
	// Schema is the address of the JSON schema of theme files. Editors
	// use it to complete and to check a theme file.
	Schema string `json:"$schema,omitempty" desc:"The address of the JSON schema of theme files. Editors use it to complete and to check the file."`

	Name       string `json:"name" desc:"The name of the theme."`
	Appearance string `json:"appearance" enum:"dark,light" desc:"Tells if the paper of the theme is dark or light."`
	Author     string `json:"author,omitempty" desc:"The person who made the theme."`
	Source     string `json:"source,omitempty" desc:"Where the theme comes from, such as the address of its repository."`

	// Extends is the name of the theme that a theme file starts from.
	// A theme file sets only the fields that are different.
	Extends string `json:"extends,omitempty" desc:"The name of the theme that this theme starts from. The file then sets only the fields that are different. The default is the standard look of folio."`

	Palette Palette `json:"palette" desc:"The named colors of the theme. Styles refer to these colors by name."`

	Layout LayoutStyle `json:"layout" desc:"How the text sits on the screen: the margins, the space between blocks, and how lines fill the column."`

	Title         Style       `json:"title,omitzero" desc:"The name of the document above the page."`
	Text          Style       `json:"text,omitzero" desc:"Body text."`
	Emphasis      Style       `json:"emphasis,omitzero" desc:"Emphasized text, such as *this*."`
	Strong        Style       `json:"strong,omitzero" desc:"Strong text, such as **this**."`
	Strikethrough Style       `json:"strikethrough,omitzero" desc:"Deleted text, such as ~~this~~."`
	Code          InlineStyle `json:"code,omitzero" desc:"Code in a line of text."`
	Key           InlineStyle `json:"key,omitzero" desc:"The name of a key in a <kbd> element."`
	Link          Style       `json:"link,omitzero" desc:"The text of a link."`
	LinkURL       Style       `json:"link_url,omitzero" desc:"The address of a link, when it is shown after the text."`
	Image         InlineStyle `json:"image,omitzero" desc:"The description of an image."`
	Footnote      Style       `json:"footnote,omitzero" desc:"The number of a footnote."`
	Term          Style       `json:"term,omitzero" desc:"A term in a definition list."`

	H1 HeadingStyle `json:"h1,omitzero" desc:"Headings of level 1."`
	H2 HeadingStyle `json:"h2,omitzero" desc:"Headings of level 2."`
	H3 HeadingStyle `json:"h3,omitzero" desc:"Headings of level 3."`
	H4 HeadingStyle `json:"h4,omitzero" desc:"Headings of level 4."`
	H5 HeadingStyle `json:"h5,omitzero" desc:"Headings of level 5."`
	H6 HeadingStyle `json:"h6,omitzero" desc:"Headings of level 6."`

	Blockquote BlockquoteStyle `json:"blockquote,omitzero" desc:"Block quotes."`
	Alerts     AlertStyles     `json:"alerts,omitzero" desc:"Alerts, which are quotes that start with a mark such as [!NOTE]."`
	List       ListStyle       `json:"list,omitzero" desc:"Lists and task lists."`
	Table      TableStyle      `json:"table,omitzero" desc:"Tables."`
	CodeBlock  CodeBlockStyle  `json:"code_block,omitzero" desc:"Code blocks."`
	Rule       RuleStyle       `json:"rule,omitzero" desc:"Thematic breaks, written as --- in markdown."`

	// Syntax holds the styles of the code in code blocks. See the
	// package documentation for the names.
	Syntax map[string]Style `json:"syntax,omitempty" desc:"The styles of the code in code blocks. The keys are names such as keyword, string, and comment."`

	Pager PagerStyle `json:"pager,omitzero" desc:"The parts of the pager around the page."`
}

// A Palette gives names to the colors of a theme. A style refers to a color
// of the palette by the name of its JSON key, such as "accent".
//
// A color of the palette can refer to another one. For example, Accent can
// be "orange".
type Palette struct {
	Paper     Color `json:"paper" desc:"The background of the page."`
	Panel     Color `json:"panel" desc:"The background of code."`
	Highlight Color `json:"highlight" desc:"The background of search matches and of the selected item in a list."`

	Text   Color `json:"text" desc:"Body text."`
	Strong Color `json:"strong" desc:"Text that stands out: strong text, the title, and the top heading."`
	Muted  Color `json:"muted" desc:"Text that steps back: quotes, captions, and the status line."`
	Faint  Color `json:"faint" desc:"The quietest text: rules, link addresses, and deleted text."`

	Accent Color `json:"accent" desc:"The main accent color: section headings and list markers."`
	Link   Color `json:"link" desc:"The text of links."`

	Red     Color `json:"red" desc:"Red."`
	Orange  Color `json:"orange" desc:"Orange."`
	Yellow  Color `json:"yellow" desc:"Yellow."`
	Green   Color `json:"green" desc:"Green."`
	Cyan    Color `json:"cyan" desc:"Cyan."`
	Blue    Color `json:"blue" desc:"Blue."`
	Purple  Color `json:"purple" desc:"Purple."`
	Magenta Color `json:"magenta" desc:"Magenta."`
}

// A LayoutStyle tells how the text sits on the screen: where the column of
// text is, and the space around it and in it.
type LayoutStyle struct {
	Align  string `json:"align" enum:"center,left" desc:"Where the text column is on a screen that is wider than the column. The default is center."`
	Margin int    `json:"margin" min:"0" max:"40" desc:"The least space at the left and at the right of the text column, in cells. With align left, it is the space at the left. The default is 3."`

	MarginTop    int `json:"margin_top" min:"0" max:"20" desc:"The number of blank lines above the page."`
	MarginBottom int `json:"margin_bottom" min:"0" max:"20" desc:"The number of blank lines below the page."`

	BlockSpacing     int `json:"block_spacing" min:"0" max:"8" desc:"The number of blank lines between blocks, such as a paragraph and a list, and between the items of a loose list. Headings have space_before and space_after. The default is 1."`
	ParagraphSpacing int `json:"paragraph_spacing" min:"0" max:"8" desc:"The number of blank lines between two paragraphs. The default is 1. Books use 0, with paragraph_indent."`
	ParagraphIndent  int `json:"paragraph_indent" min:"0" max:"16" desc:"How far the first line of a paragraph that follows another paragraph is moved to the right, in cells. The default is 0."`

	Justify bool `json:"justify" desc:"Stretch the lines of paragraphs and of list items from edge to edge of the column. The last line of a paragraph keeps its length. The default is false."`
}

// An InlineStyle is the style of a piece of text in a line, with text
// before and after it.
type InlineStyle struct {
	Style
	Prefix string `json:"prefix,omitempty" desc:"Text to show before the element."`
	Suffix string `json:"suffix,omitempty" desc:"Text to show after the element."`
}

// The values of HeadingStyle.Rule.
const (
	// RuleNone draws no rule.
	RuleNone = "none"
	// RuleFill draws a rule from the end of the heading to the edge of
	// the column.
	RuleFill = "fill"
	// RuleBelow draws a rule on the line below the heading.
	RuleBelow = "below"
)

// The values of HeadingStyle.Align.
const (
	AlignLeft   = "left"
	AlignCenter = "center"
	AlignRight  = "right"

	// alignJustify stretches lines from edge to edge. Paragraphs take it
	// from LayoutStyle.Justify.
	alignJustify = "justify"
)

// A HeadingStyle is the style of the headings of one level.
type HeadingStyle struct {
	Style
	Prefix      string `json:"prefix,omitempty" desc:"Text to show before the heading, such as a mark."`
	Suffix      string `json:"suffix,omitempty" desc:"Text to show after the heading."`
	Align       string `json:"align,omitempty" enum:"left,center,right" desc:"Where the heading is in the column. The default is left."`
	Uppercase   bool   `json:"uppercase,omitempty" desc:"Show the heading in capital letters."`
	Size        string `json:"size,omitempty" enum:"normal,large,huge" desc:"The size of the heading. A terminal shows all text in one size, so large and huge draw the letters with blocks: large in capital letters 3 lines high, huge in letters 4 lines high. A heading that is not at the top level of the document, or that has a letter the big letters do not have, such as an emoji, stays normal. So does the text that goes to a program instead of a terminal. The default is normal."`
	Rule        string `json:"rule,omitempty" enum:"none,fill,below" desc:"The rule of the heading. fill draws it from the end of the heading to the edge of the column. below draws it on the next line."`
	RuleGlyph   string `json:"rule_glyph,omitempty" desc:"The character that the rule is made of. The default is ─."`
	RuleColor   Color  `json:"rule_color,omitempty" desc:"The color of the rule. The default is the color of the heading."`
	SpaceBefore int    `json:"space_before,omitempty" min:"0" max:"8" desc:"The number of blank lines before the heading. The least that folio shows is 1."`
	SpaceAfter  int    `json:"space_after" min:"0" max:"8" desc:"The number of blank lines between the heading and the block below it. The default is 1."`
}

// A BlockquoteStyle is the style of block quotes: the text, and the bar
// beside it.
type BlockquoteStyle struct {
	Style
	Bar      string `json:"bar,omitempty" desc:"The character of the bar beside the quote."`
	BarColor Color  `json:"bar_color,omitempty" desc:"The color of the bar."`
}

// AlertStyles holds the styles of the five kinds of alerts.
type AlertStyles struct {
	Note      AlertStyle `json:"note,omitzero" desc:"Alerts that start with [!NOTE]."`
	Tip       AlertStyle `json:"tip,omitzero" desc:"Alerts that start with [!TIP]."`
	Important AlertStyle `json:"important,omitzero" desc:"Alerts that start with [!IMPORTANT]."`
	Warning   AlertStyle `json:"warning,omitzero" desc:"Alerts that start with [!WARNING]."`
	Caution   AlertStyle `json:"caution,omitzero" desc:"Alerts that start with [!CAUTION]."`
}

// An AlertStyle is the style of one kind of alert.
type AlertStyle struct {
	Color Color  `json:"color,omitempty" desc:"The color of the bar and of the label."`
	Icon  string `json:"icon,omitempty" desc:"The mark before the label."`
	Label string `json:"label,omitempty" desc:"The label, such as Note."`
}

// A ListStyle is the style of lists.
type ListStyle struct {
	Bullets  []string `json:"bullets,omitempty" desc:"The bullets of lists without numbers: one for each level. Deeper levels start again from the first."`
	Marker   Style    `json:"marker,omitzero" desc:"Bullets, numbers, and task marks."`
	Indent   int      `json:"indent,omitempty" min:"0" max:"16" desc:"How far a list in a list is moved to the right, in cells."`
	TaskDone string   `json:"task_done,omitempty" desc:"The mark of a task that is done."`
	TaskTodo string   `json:"task_todo,omitempty" desc:"The mark of a task that is not done."`
	Done     Style    `json:"done,omitzero" desc:"The text of a task that is done."`
}

// The values of TableStyle.Border.
const (
	// BorderBooktabs draws one rule below the header, and no other lines.
	BorderBooktabs = "booktabs"
	// BorderGrid draws a line around each cell.
	BorderGrid = "grid"
	// BorderRounded is BorderGrid with round corners.
	BorderRounded = "rounded"
	// BorderNone draws no lines.
	BorderNone = "none"
)

// A TableStyle is the style of tables.
type TableStyle struct {
	Header      Style  `json:"header,omitzero" desc:"The cells of the header."`
	Border      string `json:"border,omitempty" enum:"booktabs,grid,rounded,none" desc:"The lines of the table. booktabs draws one rule below the header. grid and rounded draw a line around each cell."`
	BorderColor Color  `json:"border_color,omitempty" desc:"The color of the lines."`
	Expand      bool   `json:"expand" desc:"Make a table without a frame as wide as the column. If false, the table is as wide as its text."`
}

// A CodeBlockStyle is the style of code blocks. The embedded style is the
// style of code that Syntax gives no style to, and its background is the
// panel behind the code.
type CodeBlockStyle struct {
	Style
	Caption     Style `json:"caption,omitzero" desc:"The name of the language above the code."`
	Padding     int   `json:"padding" min:"0" max:"16" desc:"The space on each side of the code, in cells."`
	LineNumbers bool  `json:"line_numbers,omitempty" desc:"Show the number of each line."`
	LineNumber  Style `json:"line_number,omitzero" desc:"The numbers of the lines."`
	Wrap        bool  `json:"wrap" desc:"Wrap long lines. If false, long lines are cut at the edge of the column."`
}

// A RuleStyle is the style of thematic breaks.
type RuleStyle struct {
	Style
	Glyph string `json:"glyph,omitempty" desc:"The mark of the break. It is shown in the middle of the column."`
	Fill  bool   `json:"fill,omitempty" desc:"Repeat the mark from edge to edge of the column."`
}

// A PagerStyle holds the styles of the parts of the pager around the page.
type PagerStyle struct {
	Status        Style `json:"status,omitzero" desc:"Messages in the status line."`
	Error         Style `json:"error,omitzero" desc:"Error messages in the status line."`
	Position      Style `json:"position,omitzero" desc:"The position in the document, at the right of the status line."`
	Match         Style `json:"match,omitzero" desc:"Search matches."`
	SelectedMatch Style `json:"selected_match,omitzero" desc:"The selected search match."`
	Prompt        Style `json:"prompt,omitzero" desc:"The prompt of the search and of the lists."`
	HelpKey       Style `json:"help_key,omitzero" desc:"Keys in the help."`
	HelpText      Style `json:"help_text,omitzero" desc:"The text beside the keys in the help."`
	Border        Style `json:"border,omitzero" desc:"The frame of a list, such as the outline."`
	Item          Style `json:"item,omitzero" desc:"The items of a list."`
	SelectedItem  Style `json:"selected_item,omitzero" desc:"The selected item of a list."`
	ItemDetail    Style `json:"item_detail,omitzero" desc:"The quiet text beside an item of a list."`
	Pinned        Color `json:"pinned" desc:"The band across the screen behind the headings that stay at the top of the view while their section is read. Empty for no band."`
}

// DefaultTheme returns the standard theme of folio: Flexoki, in the dark
// or the light appearance.
func DefaultTheme(appearance string) *Theme {
	t := NewTheme("Flexoki Dark", Dark, flexokiDark)
	if appearance == Light {
		t = NewTheme("Flexoki Light", Light, flexokiLight)
	}
	// The headings of the parts of a document are bigger than its text.
	t.H1.Size = SizeHuge
	t.H2.Size = SizeLarge
	return t
}

// NewTheme returns a theme with the standard look of folio in the colors of
// the palette. All its styles refer to the palette by name.
func NewTheme(name, appearance string, palette Palette) *Theme {
	t := baseTheme()
	t.Name = name
	t.Appearance = appearance
	t.Palette = palette
	return t
}

var (
	// flexokiDark is the dark variant of the Flexoki palette. See
	// https://stephango.com/flexoki.
	flexokiDark = Palette{
		Paper:     "#100F0F",
		Panel:     "#1C1B1A",
		Highlight: "#343331",
		Text:      "#CECDC3",
		Strong:    "#E6E4D9",
		Muted:     "#878580",
		Faint:     "#575653",
		Accent:    "orange",
		Link:      "blue",
		Red:       "#D14D41",
		Orange:    "#DA702C",
		Yellow:    "#D0A215",
		Green:     "#879A39",
		Cyan:      "#3AA99F",
		Blue:      "#4385BE",
		Purple:    "#8B7EC8",
		Magenta:   "#CE5D97",
	}

	// flexokiLight is the light variant of the Flexoki palette.
	flexokiLight = Palette{
		Paper:     "#FFFCF0",
		Panel:     "#F2F0E5",
		Highlight: "#DAD8CE",
		Text:      "#282726",
		Strong:    "#100F0F",
		Muted:     "#6F6E69",
		Faint:     "#B7B5AC",
		Accent:    "orange",
		Link:      "blue",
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

// baseTheme returns the standard look of folio, in the dark Flexoki
// palette. Every other theme starts from it.
func baseTheme() *Theme {
	return &Theme{
		Name:       "Flexoki Dark",
		Appearance: Dark,
		Palette:    flexokiDark,

		Layout: LayoutStyle{Align: AlignCenter, Margin: sideMargin, BlockSpacing: 1, ParagraphSpacing: 1},

		Title:         Style{Color: "strong", Bold: true},
		Text:          Style{Color: "text"},
		Emphasis:      Style{Italic: true},
		Strong:        Style{Color: "strong", Bold: true},
		Strikethrough: Style{Color: "faint", Strikethrough: true},
		Code:          InlineStyle{Style: Style{Color: "cyan", Background: "panel"}},
		Key:           InlineStyle{Style: Style{Color: "strong", Background: "highlight"}, Prefix: " ", Suffix: " "},
		Link:          Style{Color: "link"},
		LinkURL:       Style{Color: "faint"},
		Image:         InlineStyle{Style: Style{Color: "muted"}, Prefix: "▣ "},
		Footnote:      Style{Color: "link"},
		Term:          Style{Color: "strong", Bold: true},

		H1: HeadingStyle{Style: Style{Color: "strong", Bold: true}, SpaceBefore: 2, SpaceAfter: 1},
		H2: HeadingStyle{Style: Style{Color: "accent", Bold: true}, Rule: RuleFill, RuleColor: "faint", SpaceBefore: 2, SpaceAfter: 1},
		H3: HeadingStyle{Style: Style{Color: "purple", Bold: true}, Prefix: "◆ ", SpaceAfter: 1},
		H4: HeadingStyle{Style: Style{Color: "green", Bold: true}, Prefix: "◇ ", SpaceAfter: 1},
		H5: HeadingStyle{Style: Style{Color: "yellow", Bold: true}, Prefix: "› ", SpaceAfter: 1},
		H6: HeadingStyle{Style: Style{Color: "muted", Italic: true}, SpaceAfter: 1},

		Blockquote: BlockquoteStyle{
			Style:    Style{Color: "muted", Italic: true},
			Bar:      "▎",
			BarColor: "text",
		},
		Alerts: AlertStyles{
			Note:      AlertStyle{Color: "blue", Icon: "●", Label: "Note"},
			Tip:       AlertStyle{Color: "green", Icon: "✦", Label: "Tip"},
			Important: AlertStyle{Color: "purple", Icon: "◆", Label: "Important"},
			Warning:   AlertStyle{Color: "yellow", Icon: "▲", Label: "Warning"},
			Caution:   AlertStyle{Color: "red", Icon: "■", Label: "Caution"},
		},
		List: ListStyle{
			Bullets:  []string{"•", "◦", "▪"},
			Marker:   Style{Color: "accent"},
			Indent:   3,
			TaskDone: "✓",
			TaskTodo: "○",
			Done:     Style{Color: "muted"},
		},
		Table: TableStyle{
			Header:      Style{Color: "strong", Bold: true},
			Border:      BorderBooktabs,
			BorderColor: "muted",
			Expand:      true,
		},
		CodeBlock: CodeBlockStyle{
			Style:      Style{Color: "text", Background: "panel"},
			Caption:    Style{Color: "muted", Italic: true},
			Padding:    2,
			LineNumber: Style{Color: "faint"},
			Wrap:       true,
		},
		Rule: RuleStyle{Style: Style{Color: "faint"}, Glyph: "·   ◆   ·"},

		Syntax: map[string]Style{
			"error":            {Color: "red"},
			"comment":          {Color: "faint", Italic: true},
			"preproc":          {Color: "magenta"},
			"keyword":          {Color: "green"},
			"keyword.import":   {Color: "red"},
			"operator":         {Color: "muted"},
			"punctuation":      {Color: "muted"},
			"function":         {Color: "orange"},
			"function.builtin": {Color: "blue"},
			"type":             {Color: "yellow"},
			"constant":         {Color: "yellow"},
			"boolean":          {Color: "yellow"},
			"attribute":        {Color: "yellow"},
			"tag":              {Color: "blue"},
			"number":           {Color: "purple"},
			"string":           {Color: "cyan"},
			"string.escape":    {Color: "magenta"},
			"heading":          {Color: "orange", Bold: true},
			"emphasis":         {Italic: true},
			"strong":           {Bold: true},
			"inserted":         {Color: "green"},
			"deleted":          {Color: "red"},
		},

		Pager: PagerStyle{
			Status:        Style{Color: "muted"},
			Error:         Style{Color: "red"},
			Position:      Style{Color: "faint"},
			Match:         Style{Background: "highlight"},
			SelectedMatch: Style{Color: "paper", Background: "yellow"},
			Prompt:        Style{Color: "accent"},
			HelpKey:       Style{Color: "text"},
			HelpText:      Style{Color: "muted"},
			Border:        Style{Color: "faint"},
			Item:          Style{Color: "text"},
			SelectedItem:  Style{Color: "strong", Background: "highlight", Bold: true},
			ItemDetail:    Style{Color: "faint"},
			Pinned:        "highlight",
		},
	}
}

// heading returns the style of the headings of the level, from 1 to 6.
func (t *Theme) heading(level int) *HeadingStyle {
	switch level {
	case 1:
		return &t.H1
	case 2:
		return &t.H2
	case 3:
		return &t.H3
	case 4:
		return &t.H4
	case 5:
		return &t.H5
	default:
		return &t.H6
	}
}

// Clone returns a copy of the theme. Changes to the copy do not change the
// theme.
func (t *Theme) Clone() *Theme {
	c := *t
	c.List.Bullets = append([]string(nil), t.List.Bullets...)
	if t.Syntax != nil {
		c.Syntax = make(map[string]Style, len(t.Syntax))
		for k, v := range t.Syntax {
			c.Syntax[k] = v
		}
	}
	return &c
}
