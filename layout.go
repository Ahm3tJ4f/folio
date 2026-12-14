package folio

import (
	"bytes"
	"strings"

	"github.com/charmbracelet/x/ansi"
	emojiast "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

// A line is one line of a page, or of a block of a page.
type line struct {
	text  string    // the styled text
	width int       // the cells that the text takes
	src   int       // the line of the source that it shows
	big   *bigLines // the heading in big letters that the line is a part of, if any
}

// bigLines tells what the lines of a heading in big letters say.
type bigLines struct {
	text  string // the words of the heading
	small line   // the heading at its normal size
}

// A frame tells a block where it is: how much room it has, and what the
// text around it looks like.
type frame struct {
	width int    // the cells that the block can fill
	base  cstyle // the style of plain text
	depth int    // how many lists the block is in
}

// narrow returns the frame with n cells less room.
func (f frame) narrow(n int) frame {
	f.width = max(1, f.width-n)
	return f
}

// A layout sets one document as a page. It is used for one render, by one
// goroutine.
type layout struct {
	doc   *Document
	c     *compiled
	cfg   *config
	theme *Theme
	sgr   map[cstyle]string // the escape sequences of the styles used so far
	err   error             // the first error, if any
}

// fail keeps the first error of the render.
func (l *layout) fail(err error) {
	if l.err == nil {
		l.err = err
	}
}

// open returns the escape sequence that starts the style.
func (l *layout) open(style cstyle) string {
	seq, ok := l.sgr[style]
	if !ok {
		seq = style.sgr(l.c.profile)
		l.sgr[style] = seq
	}
	return seq
}

// styled returns the text in the style.
func (l *layout) styled(s string, style cstyle) string {
	if s == "" {
		return ""
	}
	seq := l.open(style)
	if seq == "" {
		return s
	}
	return seq + s + resetSGR
}

// spaces returns n spaces in the style. Only the background of the style
// shows.
func (l *layout) spaces(n int, style cstyle) string {
	if n <= 0 {
		return ""
	}
	if !style.bg.isSet() {
		return strings.Repeat(" ", n)
	}
	return l.styled(strings.Repeat(" ", n), cstyle{bg: style.bg})
}

// hyperlinks reports whether the page has links that the terminal opens.
func (l *layout) hyperlinks() bool {
	return l.cfg.links == LinksHyperlink && l.c.profile > NoTTY
}

// emit returns the atoms of a line as styled text. Atoms in the same style
// share one escape sequence.
func (l *layout) emit(atoms []atom) string {
	if len(atoms) == 0 {
		return ""
	}

	var b strings.Builder
	hyperlinks := l.hyperlinks()
	for i := 0; i < len(atoms); {
		style, link := atoms[i].style, atoms[i].link
		end := i + 1
		for end < len(atoms) && atoms[end].style == style && atoms[end].link == link {
			end++
		}

		seq := l.open(style)
		if hyperlinks && link != "" {
			b.WriteString(ansi.SetHyperlink(clean(link)))
		}
		b.WriteString(seq)
		for _, a := range atoms[i:end] {
			b.WriteString(a.text)
		}
		if seq != "" {
			b.WriteString(resetSGR)
		}
		if hyperlinks && link != "" {
			b.WriteString(ansi.ResetHyperlink())
		}
		i = end
	}
	return b.String()
}

// set cuts the text into lines for the frame and returns them as lines of
// the page that show the source line. The align is one of the Align
// values.
func (l *layout) set(t *flow, f frame, align string, src int) []line {
	if t.empty() {
		return nil
	}
	wrapped := t.wrap(f.width)
	lines := make([]line, 0, len(wrapped))
	for i, tl := range wrapped {
		if align == alignJustify {
			tl = justify(tl, f.width, i)
		}
		lines = append(lines, alignLine(line{text: l.emit(tl.atoms), width: tl.width, src: src}, f.width, align))
	}
	return lines
}

// textAlign returns the align of the text of paragraphs: alignJustify if
// the layout justifies it, and AlignLeft if not.
func (l *layout) textAlign() string {
	if l.theme.Layout.Justify {
		return alignJustify
	}
	return AlignLeft
}

// alignLine moves the line to its place in a column of the width.
func alignLine(ln line, width int, align string) line {
	var pad int
	switch align {
	case AlignCenter:
		pad = (width - ln.width) / 2
	case AlignRight:
		pad = width - ln.width
	}
	if pad > 0 && ln.width > 0 {
		ln.text = strings.Repeat(" ", pad) + ln.text
		ln.width += pad
	}
	return ln
}

// An inline collects the text of a block from the nodes in it.
type inline struct {
	l    *layout
	text flow
	tags []htmlTag // the HTML elements that are open
}

// An htmlTag is an HTML element in a line of text that is open, such as
// <b>.
type htmlTag struct {
	name  string
	style cstyle // the style before the element
	link  string // the link before the element
}

// inlineText returns the text of the children of the block n, from the
// child first on, in the style.
func (l *layout) inlineText(first ast.Node, style cstyle) *flow {
	in := &inline{l: l}
	in.siblings(first, style, "")
	in.text.trimSpace()
	return &in.text
}

// siblings adds the node and the nodes after it to the text.
func (in *inline) siblings(n ast.Node, style cstyle, link string) {
	base := len(in.tags)
	for ; n != nil; n = n.NextSibling() {
		// An HTML element that is open changes the style of what follows.
		if raw, ok := n.(*ast.RawHTML); ok {
			style, link = in.rawHTML(raw, style, link, base)
			continue
		}
		in.node(n, style, link)
	}
	in.tags = in.tags[:base]
}

// node adds the inline node n to the text, in the style.
func (in *inline) node(n ast.Node, style cstyle, link string) {
	l := in.l
	source := l.doc.body

	if len(l.cfg.inlines) > 0 {
		if fn := l.cfg.inlines[n.Kind()]; fn != nil && in.custom(fn, n, style, link) {
			return
		}
	}

	switch n := n.(type) {
	case *ast.Text:
		value := n.Value(source)
		if !n.IsRaw() {
			value = unescape(value)
		}
		in.text.add(string(value), style, link)
		switch {
		case n.HardLineBreak():
			in.text.lineBreak()
		case n.SoftLineBreak():
			in.text.space(style, link)
		}

	case *ast.String:
		in.text.add(string(n.Value), style, link)

	case *ast.CodeSpan:
		code := l.theme.Code
		style = style.with(l.c.style(code.Style))
		var value strings.Builder
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				value.Write(t.Value(source))
			}
		}
		in.prefix(code.Prefix, style, link)
		in.text.literal(strings.ReplaceAll(value.String(), "\n", " "), style, link)
		in.suffix(code.Suffix, style, link)

	case *ast.Emphasis:
		if n.Level >= 2 {
			style = style.with(l.c.style(l.theme.Strong))
		} else {
			style = style.with(l.c.style(l.theme.Emphasis))
		}
		in.siblings(n.FirstChild(), style, link)

	case *astext.Strikethrough:
		in.siblings(n.FirstChild(), style.with(l.c.style(l.theme.Strikethrough)), link)

	case *ast.Link:
		in.link(n.FirstChild(), string(n.Destination), style, link)

	case *ast.AutoLink:
		url := string(n.URL(source))
		label := string(n.Label(source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
			url = "mailto:" + url
		}
		in.text.add(label, style.with(l.c.style(l.theme.Link)), url)

	case *ast.Image:
		in.image(n, style, link)

	case *astext.TaskCheckBox, *astext.FootnoteBacklink:
		// The list draws the check box. A page has no way back from a
		// footnote.

	case *astext.FootnoteLink:
		in.text.trimSpace()
		in.text.word(superscript(n.Index), style.with(l.c.style(l.theme.Footnote)), link)

	case *emojiast.Emoji:
		if n.Value != nil && len(n.Value.Unicode) > 0 {
			in.text.add(string(n.Value.Unicode), style, link)
		} else {
			in.text.add(":"+string(n.ShortName)+":", style, link)
		}

	default:
		in.siblings(n.FirstChild(), style, link)
	}
}

// link adds a link to the text: the nodes from first on are its text.
func (in *inline) link(first ast.Node, url string, style cstyle, outer string) {
	l := in.l
	target := url
	if target == "" {
		target = outer
	}

	start := len(in.text.atoms)
	in.siblings(first, style.with(l.c.style(l.theme.Link)), target)

	// Show the address after the text, if the reader cannot follow the
	// link in another way. The address of a place on the same page tells
	// the reader nothing.
	if l.cfg.links != LinksInline || url == "" || strings.HasPrefix(url, "#") {
		return
	}
	var shown strings.Builder
	for _, a := range in.text.atoms[start:] {
		shown.WriteString(a.text)
	}
	if label := shown.String(); label == url || "mailto:"+label == url || label == "" {
		if label == "" {
			in.text.add(url, style.with(l.c.style(l.theme.Link)), target)
		}
		return
	}
	in.text.space(style, "")
	in.text.word(url, style.with(l.c.style(l.theme.LinkURL)), target)
}

// image adds an image to the text: its description, after the mark of
// images.
func (in *inline) image(n *ast.Image, style cstyle, outer string) {
	in.picture(plainText(n, in.l.doc.body), string(n.Destination), style, outer)
}

// custom adds the text that a function of the user makes for the node n.
// It reports whether the function made any: if not, the node is drawn in
// the usual way.
func (in *inline) custom(fn InlineFunc, n ast.Node, style cstyle, link string) bool {
	ctx := &Context{l: in.l, f: frame{width: in.l.cfg.width, base: style}, n: n}
	spans := fn(ctx, n)
	if spans == nil {
		return false
	}
	for _, span := range spans {
		spanStyle := style.with(in.l.c.style(span.Style))
		spanLink := link
		if span.Link != "" {
			spanLink = span.Link
		}
		in.text.add(span.Text, spanStyle, spanLink)
	}
	return true
}

// unescape returns the text of a text node as it reads: without the
// backslashes that escape punctuation, and with the characters that its
// entities stand for.
func unescape(value []byte) []byte {
	if bytes.IndexByte(value, '\\') >= 0 {
		value = util.UnescapePunctuations(value)
	}
	if bytes.IndexByte(value, '&') >= 0 {
		value = util.ResolveNumericReferences(value)
		value = util.ResolveEntityNames(value)
	}
	return value
}

// superscript returns the number in superscript digits.
func superscript(n int) string {
	const digits = "⁰¹²³⁴⁵⁶⁷⁸⁹"
	if n <= 0 {
		return "⁰"
	}
	var out []rune
	for ; n > 0; n /= 10 {
		out = append([]rune{[]rune(digits)[n%10]}, out...)
	}
	return string(out)
}

// plainText returns the text of the node n without styles, as one line.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		switch n := n.(type) {
		case *ast.Text:
			value := n.Value(source)
			if !n.IsRaw() {
				value = unescape(value)
			}
			b.Write(value)
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(n.Value)
		case *ast.AutoLink:
			b.Write(n.Label(source))
		case *emojiast.Emoji:
			if n.Value != nil && len(n.Value.Unicode) > 0 {
				b.WriteString(string(n.Value.Unicode))
			}
		case *ast.RawHTML, *astext.TaskCheckBox, *astext.FootnoteLink, *astext.FootnoteBacklink:
		default:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				walk(c)
			}
		}
	}
	walk(n)
	return strings.Join(strings.Fields(clean(b.String())), " ")
}
