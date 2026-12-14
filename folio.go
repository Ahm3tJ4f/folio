package folio

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

// A Renderer sets markdown documents as pages for the terminal.
//
// A Renderer does not change after [New] returns it, and it is safe for
// use by more than one goroutine. To render with other options, make
// another one with [Renderer.With].
type Renderer struct {
	cfg   *config
	theme *Theme
	c     *compiled
	paper string // the escape sequence that selects the paper, if it is painted
}

// New returns a renderer with the options. It returns an error if the
// theme of the options is not found or is not valid.
func New(opts ...Option) (*Renderer, error) {
	return newRenderer(newConfig(opts))
}

// newRenderer returns a renderer with the configuration.
func newRenderer(cfg *config) (*Renderer, error) {
	theme := cfg.theme
	switch {
	case theme != nil:
		theme = theme.Clone()
	case cfg.themeName != "":
		var err error
		if theme, err = LoadTheme(cfg.themeName); err != nil {
			return nil, err
		}
	default:
		theme = DefaultTheme(Dark)
	}

	c, err := compile(theme, cfg.profile)
	if err != nil {
		return nil, err
	}

	cfg.width = max(cfg.width, 1)
	cfg.tabWidth = max(cfg.tabWidth, 1)
	cfg.margin = max(cfg.margin, 0)
	cfg.markdown()

	r := &Renderer{cfg: cfg, theme: theme, c: c}
	if cfg.paper {
		r.paper = cstyle{bg: c.paper}.sgr(cfg.profile)
	}
	return r, nil
}

// With returns a renderer with the options of r and the options given.
// The renderer r does not change.
func (r *Renderer) With(opts ...Option) (*Renderer, error) {
	cfg := *r.cfg
	cfg.theme = r.theme
	cfg.themeName = ""
	cfg.md = nil
	// The options must not change the maps and the list of r, which
	// other goroutines can read.
	cfg.extensions = slices.Clip(cfg.extensions)
	cfg.blocks = maps.Clone(cfg.blocks)
	cfg.inlines = maps.Clone(cfg.inlines)
	cfg.code = maps.Clone(cfg.code)
	for _, opt := range opts {
		opt(&cfg)
	}
	return newRenderer(&cfg)
}

// Theme returns a copy of the theme of the renderer.
func (r *Renderer) Theme() *Theme {
	return r.theme.Clone()
}

// Width returns the width of the text column of the renderer.
func (r *Renderer) Width() int {
	return r.cfg.width
}

// ColorProfile returns the color profile of the renderer.
func (r *Renderer) ColorProfile() ColorProfile {
	return r.cfg.profile
}

// Parse parses the markdown source with the extensions of the renderer.
func (r *Renderer) Parse(source []byte) *Document {
	return parse(source, r.cfg)
}

// Render sets the markdown source as a page. If a part of the document
// fails to render, Render returns the rest of the page with the error.
func (r *Renderer) Render(source []byte) (*Page, error) {
	return r.RenderDocument(parse(source, r.cfg))
}

// RenderDocument sets the document as a page. The document can be a part
// of a document, such as a section. If a part of the document fails to
// render, RenderDocument returns the rest of the page with the error.
func (r *Renderer) RenderDocument(doc *Document) (*Page, error) {
	l := &layout{
		doc:   doc,
		c:     r.c,
		cfg:   r.cfg,
		theme: r.c.theme,
		sgr:   make(map[cstyle]string, 32),
	}
	f := frame{width: r.cfg.width, base: r.c.text}

	var lines []line
	if r.cfg.title != "" {
		lines = append(lines, l.title(f))
	}
	doc.warm()
	blocks := doc.blocks()
	var prev ast.Node
	for _, n := range blocks {
		lines, prev = l.appendBlock(lines, prev, n, f)
	}
	if !doc.whole() {
		lines = l.appendNotes(lines, blocks, f)
	}

	first, last := doc.from, doc.from
	if len(lines) > 0 {
		first, last = lines[0].src, lines[len(lines)-1].src
	}
	layout := l.theme.Layout
	top, bottom := r.cfg.margin+max(0, layout.MarginTop), r.cfg.margin+max(0, layout.MarginBottom)

	page := &Page{
		Width:   r.cfg.width,
		Lines:   make([]string, 0, len(lines)+top+bottom),
		sources: make([]int, 0, len(lines)+top+bottom),
	}
	fit := func(text string, width int) string {
		if width > r.cfg.width {
			// Only a column that is narrower than a list marker or a
			// wide letter gets here. No line is wider than the page.
			text, width = ansi.Truncate(text, r.cfg.width, ""), r.cfg.width
		}
		if r.paper != "" {
			text = paint(text, width, r.cfg.width, r.paper)
		}
		return text
	}
	add := func(text string, width, src int) {
		page.Lines = append(page.Lines, fit(text, width))
		page.sources = append(page.sources, src)
	}
	for range top {
		add("", 0, first)
	}
	// A page shows the lines of the source in order, so that LineOf can
	// find them. Some blocks come from earlier in the source, such as the
	// footnotes at the end: they belong to the line before them.
	src := first
	var big *bigLines
	for _, ln := range lines {
		src = max(src, ln.src)
		if ln.big != nil {
			if ln.big != big {
				page.bigs = append(page.bigs, BigHeading{First: len(page.Lines), Text: ln.big.text, Line: fit(ln.big.small.text, ln.big.small.width)})
			}
			page.bigs[len(page.bigs)-1].Last = len(page.Lines)
		}
		big = ln.big
		add(ln.text, ln.width, src)
	}
	for range bottom {
		add("", 0, last)
	}
	return page, l.err
}

// Measure returns the width of the text column on a screen that is width
// cells wide, in the layout of the theme: the screen less the margins of
// the layout, at most limit cells, and at least [MinMeasure]. A limit of
// zero or less is no limit. A program that shows pages, such as a pager,
// sets the width of the renderer to it.
func (r *Renderer) Measure(width, limit int) int {
	return r.c.theme.Layout.measure(width, limit)
}

// Margin returns the space on the left of a text column that is measure
// cells wide, on a screen that is width cells wide, in the layout of the
// theme: in the middle of the screen, or at the left margin.
func (r *Renderer) Margin(width, measure int) int {
	return r.c.theme.Layout.margin(width, measure)
}

// Paint returns the line on the paper of the theme, filled to width cells.
// A pager uses it to give the paper to the space around the page. If the
// renderer does not paint the paper, Paint returns the line as it is. See
// [WithPaper].
func (r *Renderer) Paint(line string, width int) string {
	if r.paper == "" {
		return line
	}
	return paint(line, ansi.StringWidth(line), width, r.paper)
}

// Band returns the line on the background color, filled to width cells.
// The background stays behind the styles of the line. A pager uses it to
// set a line apart, such as a heading that stays at the top of the view.
// The color can be a name of the palette. A color that is not set, or a
// terminal without colors, returns the line as it is.
func (r *Renderer) Band(line string, width int, background Color) string {
	bg := cstyle{bg: r.c.color(background)}.sgr(r.cfg.profile)
	if bg == "" {
		return line
	}
	return paint(line, ansi.StringWidth(line), width, bg)
}

// PaperColor returns the color of the paper of the theme as "#RRGGBB", or
// the empty string if the paper is the background of the terminal.
func (r *Renderer) PaperColor() string {
	return r.c.paper.hex()
}

// Styled returns the text in the style, in the colors of the theme and for
// the color profile of the renderer. A program uses it to draw its own
// parts, such as a status line, so that they look like a part of the page.
func (r *Renderer) Styled(text string, style Style) string {
	sgr := r.c.style(style).sgr(r.cfg.profile)
	if sgr == "" {
		return text
	}
	return sgr + text + resetSGR
}

// Color returns the color as "#RRGGBB". The color can be a name of the
// palette of the theme, such as "accent". Color returns the empty string
// if the color is not set or not valid.
func (r *Renderer) Color(c Color) string {
	return r.c.color(c).hex()
}

// paint returns the styled line, which is lineWidth cells wide, on the
// paper: the background that the escape sequence selects, to the width.
func paint(text string, lineWidth, width int, paper string) string {
	var b strings.Builder
	b.Grow(len(text) + 2*len(paper) + max(0, width-lineWidth) + len(resetSGR))
	b.WriteString(paper)
	// A style ends with a reset, which takes the paper away too.
	for {
		i := strings.Index(text, resetSGR)
		if i < 0 {
			break
		}
		b.WriteString(text[:i+len(resetSGR)])
		b.WriteString(paper)
		text = text[i+len(resetSGR):]
	}
	b.WriteString(text)
	if width > lineWidth {
		b.WriteString(strings.Repeat(" ", width-lineWidth))
	}
	b.WriteString(resetSGR)
	return b.String()
}

// Render sets the markdown source as a page, with the options. It is a
// short form of [New] and [Renderer.Render]. To render more than one
// document, make a [Renderer] and use it again: it keeps what it has
// learned about the theme.
func Render(source []byte, opts ...Option) (*Page, error) {
	r, err := New(opts...)
	if err != nil {
		return nil, err
	}
	return r.Render(source)
}

// RenderString sets the markdown as a page and returns it as one string.
// See [Render].
func RenderString(markdown string, opts ...Option) (string, error) {
	page, err := Render([]byte(markdown), opts...)
	if page == nil {
		return "", err
	}
	return page.String(), err
}

// title returns the line with the title of the page.
func (l *layout) title(f frame) line {
	style := f.base.with(l.c.style(l.theme.Title))
	var t flow
	t.word(clean(l.cfg.title), style, "")
	tl := truncate(t.atoms, f.width, atom{text: "…", width: 1, style: style})
	return line{text: l.emit(tl.atoms), width: tl.width, src: l.doc.from}
}

// stack sets the block first and the blocks after it, one below the other,
// with space between them.
func (l *layout) stack(first ast.Node, f frame) []line {
	var lines []line
	var prev ast.Node
	for n := first; n != nil; n = n.NextSibling() {
		lines, prev = l.appendBlock(lines, prev, n, f)
	}
	return lines
}

// appendBlock sets the block n and puts it below the lines, after the
// space between the block prev, which the lines end with, and n. It
// returns the lines, and the block that they end with now.
func (l *layout) appendBlock(lines []line, prev, n ast.Node, f frame) ([]line, ast.Node) {
	block := l.block(n, f)
	if len(block) == 0 {
		return lines, prev
	}
	if len(lines) > 0 {
		lines = appendBlank(lines, l.gap(prev, n), block[0].src)
	}
	return append(lines, block...), n
}

// appendBlank puts n blank lines that show the source line below the
// lines.
func appendBlank(lines []line, n, src int) []line {
	for range n {
		lines = append(lines, line{src: src})
	}
	return lines
}

// gap returns the number of blank lines between the block prev and the
// block n below it. The block prev is nil if n is the first block below
// the title.
func (l *layout) gap(prev, n ast.Node) int {
	if h, ok := n.(*ast.Heading); ok {
		return max(1, l.theme.heading(h.Level).SpaceBefore)
	}
	if h, ok := prev.(*ast.Heading); ok {
		return max(0, l.theme.heading(h.Level).SpaceAfter)
	}
	_, prevParagraph := prev.(*ast.Paragraph)
	if _, paragraph := n.(*ast.Paragraph); paragraph && prevParagraph {
		return max(0, l.theme.Layout.ParagraphSpacing)
	}
	return max(0, l.theme.Layout.BlockSpacing)
}

// block sets the block n in the frame.
func (l *layout) block(n ast.Node, f frame) []line {
	f.width = max(f.width, 1)

	if fn := l.cfg.blocks[n.Kind()]; fn != nil {
		if lines, ok := fn(l.context(f, n), n); ok {
			return l.customLines(lines, f, l.doc.lineOf(n))
		}
	}

	switch n := n.(type) {
	case *ast.Heading:
		return l.heading(n, f)
	case *ast.Paragraph, *ast.TextBlock:
		return l.paragraph(n, f)
	case *ast.Blockquote:
		return l.blockquote(n, f)
	case *ast.List:
		return l.list(n, f)
	case *astext.DefinitionList:
		return l.definitionList(n, f)
	case *astext.Table:
		return l.table(n, f)
	case *ast.FencedCodeBlock:
		return l.codeBlock(n, string(n.Language(l.doc.body)), f)
	case *ast.CodeBlock:
		return l.codeBlock(n, "", f)
	case *ast.ThematicBreak:
		return []line{l.thematicBreak(f, l.doc.lineOf(n))}
	case *ast.HTMLBlock:
		return l.htmlBlock(n, f)
	case *astext.FootnoteList:
		return l.footnotes(n, f, nil)
	case *ast.LinkReferenceDefinition:
		return nil // the links that use the definition show its address
	default:
		return l.unknownBlock(n, f)
	}
}

// paragraph sets a paragraph, or the text of an item of a tight list. The
// first line of a paragraph that follows another one has the indent of
// the layout, as in a book.
func (l *layout) paragraph(n ast.Node, f frame) []line {
	t := l.inlineText(n.FirstChild(), f.base)
	_, isParagraph := n.(*ast.Paragraph)
	_, afterParagraph := previousBlock(n).(*ast.Paragraph)
	if indent := min(l.theme.Layout.ParagraphIndent, f.width/4); isParagraph && afterParagraph && indent > 0 &&
		len(t.atoms) > 0 && t.atoms[0].kind == atomWord {
		// The indent and the first word go to a line together.
		t.atoms[0].glue = true
		t.atoms = append([]atom{{text: strings.Repeat(" ", indent), width: indent, style: cstyle{bg: f.base.bg}}}, t.atoms...)
	}
	return l.set(t, f, l.textAlign(), l.doc.lineOf(n))
}

// previousBlock returns the block before n that shows on the page, or nil
// if there is none. The definitions of links show nothing.
func previousBlock(n ast.Node) ast.Node {
	prev := n.PreviousSibling()
	for prev != nil && prev.Kind() == ast.KindLinkReferenceDefinition {
		prev = prev.PreviousSibling()
	}
	return prev
}

// unknownBlock sets a block of a kind that folio does not know, such as
// the block of an extension: the blocks in it, or else its text.
func (l *layout) unknownBlock(n ast.Node, f frame) []line {
	if first := n.FirstChild(); first != nil {
		if first.Type() == ast.TypeInline {
			return l.set(l.inlineText(first, f.base), f, AlignLeft, l.doc.lineOf(n))
		}
		return l.stack(first, f)
	}

	if n.Type() != ast.TypeBlock || n.Lines() == nil || n.Lines().Len() == 0 {
		return nil
	}
	var t flow
	segments := n.Lines()
	for i := range segments.Len() {
		segment := segments.At(i)
		t.add(string(segment.Value(l.doc.body)), f.base, "")
	}
	return l.set(&t, f, AlignLeft, l.doc.lineOf(n))
}

const minRule = 3 // the shortest rule beside a heading

// heading sets a heading: its text between the prefix and the suffix of its
// level, and its rule.
func (l *layout) heading(n *ast.Heading, f frame) []line {
	hs := l.theme.heading(n.Level)
	style := f.base.with(l.c.style(hs.Style))
	src := l.doc.lineOf(n)

	prefix := hs.Prefix
	if l.c.profile <= NoTTY && prefix == "" && hs.Rule != RuleFill && hs.Rule != RuleBelow {
		// Without styles, only a mark tells that the line is a heading.
		prefix = strings.Repeat("#", n.Level) + " "
	}

	in := &inline{l: l}
	if prefix != "" {
		in.text.word(prefix, style, "")
	}
	in.text.upper = hs.Uppercase
	in.siblings(n.FirstChild(), style, "")
	in.text.upper = false
	in.text.trimSpace()
	if hs.Suffix != "" {
		in.text.word(hs.Suffix, style, "")
	}
	if in.text.empty() {
		return nil
	}

	glyph := hs.RuleGlyph
	if glyph == "" {
		glyph = "─"
	}
	ruleStyle := cstyle{fg: style.fg, bg: f.base.bg}
	if hs.RuleColor != "" {
		ruleStyle.fg = l.c.color(hs.RuleColor)
	}
	rule := func(width int) string {
		return l.styled(repeatTo(glyph, width), ruleStyle)
	}

	wrapped := in.text.wrap(f.width)
	lines := make([]line, 0, len(wrapped)+1)
	for i, tl := range wrapped {
		ln := line{text: l.emit(tl.atoms), width: tl.width, src: src}
		if i < len(wrapped)-1 || hs.Rule != RuleFill {
			lines = append(lines, alignLine(ln, f.width, hs.Align))
			continue
		}

		// The rule fills the space that the last line leaves.
		const gap = 2
		switch fill := f.width - ln.width - gap; {
		case hs.Align == AlignCenter:
			if side := (fill - gap) / 2; side >= minRule {
				pad := strings.Repeat(" ", gap)
				ln.text = rule(side) + pad + ln.text + pad + rule(fill-gap-side)
				ln.width = f.width
			} else {
				ln = alignLine(ln, f.width, AlignCenter)
			}
		case fill < minRule:
			ln = alignLine(ln, f.width, hs.Align)
		case hs.Align == AlignRight:
			ln.text = rule(fill) + strings.Repeat(" ", gap) + ln.text
			ln.width = f.width
		default:
			ln.text += strings.Repeat(" ", gap) + rule(fill)
			ln.width = f.width
		}
		lines = append(lines, ln)
	}

	if big := l.bigHeading(n, hs, f, style, rule, lines); big != nil {
		lines = big
	}
	if hs.Rule == RuleBelow {
		lines = append(lines, line{text: rule(f.width), width: f.width, src: src})
	}
	return lines
}

// bigHeading returns the heading in the big letters of its size, with the
// rule of its style, or nil if the heading stays at the normal size: the
// size is normal, the output is not a terminal, the heading is in a block
// such as a quote, or the big letters cannot show it. The lines of the
// heading at its normal size are small.
func (l *layout) bigHeading(n *ast.Heading, hs *HeadingStyle, f frame, style cstyle, rule func(int) string, small []line) []line {
	ft := fontOf(hs.Size)
	if ft == nil || l.c.profile <= NoTTY || len(small) == 0 || n.Parent() == nil || n.Parent().Kind() != ast.KindDocument {
		return nil
	}
	text := strings.Join(strings.Fields(plainText(n, l.doc.body)), " ")
	if hs.Uppercase {
		text = strings.ToUpper(text)
	}
	parts, ok := ft.wrap(withoutSymbols(text), f.width)
	if !ok {
		return nil
	}

	src := l.doc.lineOf(n)
	big := &bigLines{text: text, small: small[0]}
	letters := cstyle{fg: style.fg, bg: style.bg}
	const gap = 2
	var lines []line
	for i, part := range parts {
		rows, _ := ft.draw(part)
		w, _ := ft.width(part)

		// The rule goes beside the middle of the last line of letters.
		ruleRow := -1
		if i == len(parts)-1 && hs.Rule == RuleFill {
			ruleRow = (len(rows) - 1) / 2
		}
		var before, after, offset int // the rules and the space before the letters
		fill := f.width - w - gap
		switch {
		case ruleRow >= 0 && hs.Align == AlignCenter && (fill-gap)/2 >= minRule:
			before, after = (fill-gap)/2, fill-gap-(fill-gap)/2
			offset = before + gap
		case ruleRow >= 0 && hs.Align == AlignRight && fill >= minRule:
			before, offset = fill, fill+gap
		case ruleRow >= 0 && hs.Align != AlignCenter && hs.Align != AlignRight && fill >= minRule:
			after = fill
		case hs.Align == AlignCenter:
			offset = (f.width - w) / 2
		case hs.Align == AlignRight:
			offset = f.width - w
		}

		for r, row := range rows {
			ln := line{text: l.styled(row, letters), width: offset + w, src: src, big: big}
			switch {
			case r == ruleRow && before > 0:
				ln.text = rule(before) + strings.Repeat(" ", gap) + ln.text
			case offset > 0:
				ln.text = strings.Repeat(" ", offset) + ln.text
			}
			if r == ruleRow && after > 0 {
				ln.text += strings.Repeat(" ", gap) + rule(after)
				ln.width += gap + after
			}
			lines = append(lines, ln)
		}
	}
	return lines
}

// repeatTo returns the glyph, repeated to fill width cells. A glyph that is
// wider than one cell can leave cells free at the end.
func repeatTo(glyph string, width int) string {
	w := ansi.StringWidth(glyph)
	if w <= 0 || width <= 0 {
		return ""
	}
	out := strings.Repeat(glyph, width/w)
	return out + strings.Repeat(" ", width-(width/w)*w)
}

// thematicBreak sets a thematic break: its mark in the middle of the
// column, or from edge to edge.
func (l *layout) thematicBreak(f frame, src int) line {
	rs := l.theme.Rule
	style := cstyle{bg: f.base.bg}.with(l.c.style(rs.Style))
	glyph := rs.Glyph
	if glyph == "" {
		glyph = "─"
	}

	if rs.Fill {
		return line{text: l.styled(repeatTo(glyph, f.width), style), width: f.width, src: src}
	}
	w := ansi.StringWidth(glyph)
	if w > f.width {
		glyph, w = ansi.Truncate(glyph, f.width, ""), f.width
	}
	return alignLine(line{text: l.styled(glyph, style), width: w, src: src}, f.width, AlignCenter)
}

const (
	quoteGap  = 1  // the space between the bar of a quote and its text
	minNested = 10 // the narrowest a nested block gets, so its words do not break
)

// nestIndent returns how far to move a block that is in a block of the
// width, when it is meant to be indent cells in. Deep down in a narrow
// column, blocks stop moving to the right, so they keep minNested cells
// and their words do not break into letters.
func nestIndent(width, indent int) int {
	return max(0, min(indent, width-minNested))
}

// blockquote sets a block quote: its blocks in the quiet style of quotes,
// beside a bar. A quote that starts with a mark such as [!NOTE] is an
// alert.
func (l *layout) blockquote(n *ast.Blockquote, f frame) []line {
	if style, rest := l.alertOf(n); style != nil {
		return l.alert(n, style, rest, f)
	}

	bq := l.theme.Blockquote
	inner := f
	inner.base = f.base.with(l.c.quote)
	barStyle := cstyle{fg: l.c.color(bq.BarColor), bg: f.base.bg}
	return l.beside(bq.Bar, barStyle, l.stackIn(n.FirstChild(), inner, bq.Bar), f)
}

// stackIn sets the blocks from first on in the frame, with room on the
// left for the bar.
func (l *layout) stackIn(first ast.Node, f frame, bar string) []line {
	indent := ansi.StringWidth(bar) + quoteGap
	if nestIndent(f.width, indent) < indent {
		return l.stack(first, f)
	}
	return l.stack(first, f.narrow(indent))
}

// beside puts the bar on the left of the lines. A quote that is deep in a
// narrow column has no room for one more bar: its lines stay as they are.
func (l *layout) beside(bar string, barStyle cstyle, lines []line, f frame) []line {
	indent := ansi.StringWidth(bar) + quoteGap
	if nestIndent(f.width, indent) < indent {
		return lines
	}

	mark := l.styled(bar, barStyle)
	if bar == "" {
		mark = ""
	}
	gap := strings.Repeat(" ", quoteGap)
	for i := range lines {
		if lines[i].width == 0 {
			lines[i].text = mark
			lines[i].width = indent - quoteGap
			continue
		}
		lines[i].text = mark + gap + lines[i].text
		lines[i].width += indent
	}
	return lines
}

// alertOf returns the style of the alert that the quote is, and the first
// node of its text after the mark. It returns nil if the quote is not an
// alert.
func (l *layout) alertOf(n *ast.Blockquote) (*AlertStyle, ast.Node) {
	p, ok := n.FirstChild().(*ast.Paragraph)
	if !ok || p.Lines().Len() == 0 {
		return nil, nil
	}
	first := p.Lines().At(0)
	mark := strings.ToLower(strings.TrimSpace(string(first.Value(l.doc.body))))

	var style *AlertStyle
	switch mark {
	case "[!note]":
		style = &l.theme.Alerts.Note
	case "[!tip]":
		style = &l.theme.Alerts.Tip
	case "[!important]":
		style = &l.theme.Alerts.Important
	case "[!warning]":
		style = &l.theme.Alerts.Warning
	case "[!caution]":
		style = &l.theme.Alerts.Caution
	default:
		return nil, nil
	}

	// The text of the alert starts after the line with the mark.
	rest := p.FirstChild()
	for rest != nil {
		t, ok := rest.(*ast.Text)
		if !ok || t.Segment.Start >= first.Stop {
			break
		}
		rest = rest.NextSibling()
	}
	return style, rest
}

// alert sets an alert: a label in the color of its kind, and its blocks as
// body text, beside a bar in the same color.
func (l *layout) alert(n *ast.Blockquote, style *AlertStyle, rest ast.Node, f frame) []line {
	bar := l.theme.Blockquote.Bar
	color := cstyle{fg: l.c.color(style.Color), bg: f.base.bg}
	src := l.doc.lineOf(n)

	inner := f
	if indent := ansi.StringWidth(bar) + quoteGap; nestIndent(f.width, indent) == indent {
		inner = f.narrow(indent)
	}

	label := color
	label.attrs |= attrBold
	var head flow
	if style.Icon != "" {
		head.word(style.Icon+" ", label, "")
	}
	head.add(style.Label, label, "")
	lines := l.set(&head, inner, AlignLeft, src)

	if rest != nil {
		lines = append(lines, l.set(l.inlineText(rest, f.base), inner, l.textAlign(), src)...)
	}
	prev := n.FirstChild()
	for c := prev.NextSibling(); c != nil; c = c.NextSibling() {
		lines, prev = l.appendBlock(lines, prev, c, inner)
	}
	return l.beside(bar, color, lines, f)
}

// footnotes sets the footnotes of the document below a short rule. If only
// is not nil, it sets only the footnotes with these numbers.
func (l *layout) footnotes(n *astext.FootnoteList, f frame, only map[int]bool) []line {
	var lines []line
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		note, ok := c.(*astext.Footnote)
		if !ok || (only != nil && !only[note.Index]) {
			continue
		}
		src := l.doc.lineOf(note)
		if len(lines) == 0 {
			rule := l.styled(repeatTo("─", min(f.width, 12)), cstyle{fg: l.c.color(l.theme.LinkURL.Color), bg: f.base.bg})
			lines = append(lines, line{text: rule, width: min(f.width, 12), src: src}, line{src: src})
		}

		marker := superscript(note.Index) + " "
		hang := ansi.StringWidth(marker)
		inner := f.narrow(nestIndent(f.width, hang))
		body := l.stack(note.FirstChild(), inner)
		if len(body) == 0 {
			continue
		}
		lines = append(lines, l.hang(body, l.styled(marker, f.base.with(l.c.style(l.theme.Footnote))), hang, f.width-inner.width)...)
	}
	return lines
}

// hang moves the lines indent cells to the right, and puts the marker,
// which is markerWidth cells wide, in the space before the first line.
func (l *layout) hang(lines []line, marker string, markerWidth, indent int) []line {
	pad := strings.Repeat(" ", indent)
	for i := range lines {
		switch {
		case i == 0 && indent >= markerWidth:
			lines[i].text = marker + strings.Repeat(" ", indent-markerWidth) + lines[i].text
			lines[i].width += indent
		case lines[i].width > 0:
			lines[i].text = pad + lines[i].text
			lines[i].width += indent
		}
	}
	if indent < markerWidth && len(lines) > 0 {
		// No room to hang the text in a narrow column: the marker goes
		// on a line of its own.
		width := ansi.StringWidth(strings.TrimRight(ansi.Strip(marker), " "))
		lines = append([]line{{text: ansi.Truncate(marker, width, ""), width: width, src: lines[0].src}}, lines...)
	}
	return lines
}

// appendNotes puts the footnotes that the blocks of a part of a document
// refer to below the lines.
func (l *layout) appendNotes(lines []line, blocks []ast.Node, f frame) []line {
	only := map[int]bool{}
	for _, block := range blocks {
		_ = ast.Walk(block, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if link, ok := n.(*astext.FootnoteLink); ok && entering {
				only[link.Index] = true
			}
			return ast.WalkContinue, nil
		})
	}
	if len(only) == 0 {
		return lines
	}

	for n := l.doc.root.LastChild(); n != nil; n = n.PreviousSibling() {
		list, ok := n.(*astext.FootnoteList)
		if !ok {
			continue
		}
		notes := l.footnotes(list, f, only)
		if len(notes) == 0 {
			break
		}
		if len(lines) > 0 {
			lines = appendBlank(lines, 1, lines[len(lines)-1].src)
		}
		// The footnotes are at the end of the page, but they come from
		// other places in the source. A page shows its lines in order.
		last := l.doc.to
		for i := range notes {
			notes[i].src = last
		}
		return append(lines, notes...)
	}
	return lines
}

// clean returns the string without control characters, which could change
// the state of the terminal. Tabs become spaces.
func clean(s string) string {
	dirty := false
	for i := range len(s) {
		if c := s[i]; c < 0x20 || c == 0x7F || c == 0xC2 {
			dirty = true
			break
		}
	}
	if !dirty {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r < 0x20, r == 0x7F, r >= 0x80 && r <= 0x9F:
			return -1
		default:
			return r
		}
	}, s)
}

// customLines returns the lines that a function of the user made as lines
// of the page. A line that is wider than the frame is cut.
func (l *layout) customLines(texts []string, f frame, src int) []line {
	lines := make([]line, 0, len(texts))
	for _, text := range texts {
		for _, part := range strings.Split(text, "\n") {
			w := ansi.StringWidth(part)
			if w > f.width {
				part, w = ansi.Truncate(part, f.width, ""), f.width
			}
			lines = append(lines, line{text: part, width: w, src: src})
		}
	}
	return lines
}

// errorf keeps an error of the render with the source line that it is
// about.
func (l *layout) errorf(src int, format string, args ...any) {
	l.fail(fmt.Errorf("line %d: %s", src, fmt.Sprintf(format, args...)))
}
