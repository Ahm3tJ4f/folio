package folio

import (
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// An htmlToken is a piece of HTML: text, or a tag.
type htmlToken struct {
	text   string // the text, if the token is not a tag
	name   string // the name of the tag, in small letters
	attrs  string // the attributes of the tag, as they are written
	close  bool   // true for a closing tag, such as </b>
	closed bool   // true for a tag that closes itself, such as <svg/>
}

// htmlAttr matches one attribute of a tag, with its value.
var htmlAttr = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)

// attr returns the value of the attribute of the tag, or the empty string
// if the tag does not have it.
func (t htmlToken) attr(name string) string {
	for _, m := range htmlAttr.FindAllStringSubmatch(t.attrs, -1) {
		if strings.EqualFold(m[1], name) {
			return html.UnescapeString(m[2] + m[3] + m[4])
		}
	}
	return ""
}

// tokenizeHTML cuts HTML into text and tags. It drops comments and
// declarations.
func tokenizeHTML(s string) []htmlToken {
	var tokens []htmlToken
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			tokens = append(tokens, htmlToken{text: s})
			break
		}
		if i > 0 {
			tokens = append(tokens, htmlToken{text: s[:i]})
			s = s[i:]
		}

		switch {
		case strings.HasPrefix(s, "<!--"):
			end := strings.Index(s, "-->")
			if end < 0 {
				return tokens
			}
			s = s[end+3:]
		case len(s) > 1 && (s[1] == '!' || s[1] == '?'):
			end := strings.IndexByte(s, '>')
			if end < 0 {
				return tokens
			}
			s = s[end+1:]
		case len(s) > 1 && (isLetter(s[1]) || (s[1] == '/' && len(s) > 2 && isLetter(s[2]))):
			end := tagEnd(s)
			if end < 0 {
				tokens = append(tokens, htmlToken{text: s})
				return tokens
			}
			inner := s[1:end]
			token := htmlToken{close: strings.HasPrefix(inner, "/"), closed: strings.HasSuffix(inner, "/")}
			inner = strings.TrimSuffix(strings.TrimPrefix(inner, "/"), "/")
			name, attrs, _ := strings.Cut(strings.NewReplacer("\n", " ", "\t", " ", "\r", " ").Replace(inner), " ")
			token.name, token.attrs = strings.ToLower(name), attrs
			tokens = append(tokens, token)
			s = s[end+1:]
		default:
			tokens = append(tokens, htmlToken{text: "<"})
			s = s[1:]
		}
	}
	return tokens
}

// isLetter reports whether the byte is an ASCII letter.
func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// tagEnd returns the offset of the ">" that ends the tag at the start of
// the string, or -1 if the tag does not end. A ">" in a quoted value does
// not end the tag.
func tagEnd(s string) int {
	var quote byte
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i
		}
	}
	return -1
}

// rawHTML handles a tag in a line of text. It returns the style and the
// link of the text after the tag. The tags below base in the list of open
// tags belong to other nodes.
func (in *inline) rawHTML(n *ast.RawHTML, style cstyle, link string, base int) (cstyle, string) {
	var raw strings.Builder
	for i := range n.Segments.Len() {
		segment := n.Segments.At(i)
		raw.Write(segment.Value(in.l.doc.body))
	}
	for _, token := range tokenizeHTML(raw.String()) {
		if token.name != "" {
			style, link = in.tag(token, style, link, base)
		}
	}
	return style, link
}

// tag handles a tag that styles text in a line, such as <b> or <kbd>. It
// returns the style and the link of the text after the tag.
func (in *inline) tag(token htmlToken, style cstyle, link string, base int) (cstyle, string) {
	l := in.l
	theme := l.theme

	if token.close {
		for i := len(in.tags) - 1; i >= base; i-- {
			open := in.tags[i]
			if open.name != token.name {
				continue
			}
			switch token.name {
			case "kbd":
				in.suffix(theme.Key.Suffix, style, link)
			case "code", "tt", "samp":
				in.suffix(theme.Code.Suffix, style, link)
			case "a":
				// Show the address, as for a link in markdown.
				if l.cfg.links == LinksInline && link != open.link && link != "" && !strings.HasPrefix(link, "#") {
					in.text.space(open.style, "")
					in.text.word(link, open.style.with(l.c.style(theme.LinkURL)), link)
				}
			}
			style, link = open.style, open.link
			in.tags = in.tags[:i]
			break
		}
		return style, link
	}

	switch token.name {
	case "br":
		in.text.lineBreak()
		return style, link
	case "img":
		in.picture(token.attr("alt"), token.attr("src"), style, link)
		return style, link
	case "wbr", "hr", "input", "source", "track", "area", "col", "embed", "link", "meta", "param":
		return style, link // these elements have no content and no closing tag
	}

	in.tags = append(in.tags, htmlTag{name: token.name, style: style, link: link})
	switch token.name {
	case "b", "strong":
		style = style.with(l.c.style(theme.Strong))
	case "i", "em", "cite", "var", "dfn":
		style = style.with(l.c.style(theme.Emphasis))
	case "code", "tt", "samp":
		style = style.with(l.c.style(theme.Code.Style))
		in.prefix(theme.Code.Prefix, style, link)
	case "kbd":
		style = style.with(l.c.style(theme.Key.Style))
		in.prefix(theme.Key.Prefix, style, link)
	case "s", "del", "strike":
		style = style.with(l.c.style(theme.Strikethrough))
	case "u", "ins":
		style.attrs |= attrUnderline
	case "mark":
		style.bg = l.c.color("highlight")
	case "a":
		if href := token.attr("href"); href != "" {
			style, link = style.with(l.c.style(theme.Link)), href
		}
	}
	return style, link
}

// prefix puts the text before an element at the end of the line. The
// element starts with it: no line breaks between them.
func (in *inline) prefix(s string, style cstyle, link string) {
	if s != "" {
		in.text.word(s, style, link)
	}
}

// suffix puts the text after an element at the end of the line.
func (in *inline) suffix(s string, style cstyle, link string) {
	if s == "" {
		return
	}
	// A space before the suffix would let the line break there.
	if n := len(in.text.atoms); n > 0 && in.text.atoms[n-1].kind == atomSpace {
		in.text.atoms[n-1].kind = atomWord
	}
	in.text.word(s, style, link)
}

// picture puts an image in the line: its description, after the mark of
// images. A terminal cannot show the image itself.
func (in *inline) picture(alt, url string, style cstyle, outer string) {
	l := in.l
	image := l.theme.Image
	style = style.with(l.c.style(image.Style))
	target := outer
	if target == "" {
		target = url
	}

	in.prefix(image.Prefix, style, target)
	if strings.TrimSpace(alt) == "" {
		alt = "image"
	}
	in.text.add(alt, style, target)
	in.suffix(image.Suffix, style, target)
}

// An htmlLayout sets a block of HTML as text. It knows the elements that
// READMEs use: paragraphs and headings in the middle of the column, images,
// line breaks, lists, and the summary of details.
type htmlLayout struct {
	l     *layout
	f     frame
	src   int
	in    inline
	lines []line

	style cstyle
	link  string
	align string
	gap   bool        // true if a blank line comes before the next text
	skip  string      // the element whose content is not shown, if any
	open  []htmlBlock // the block elements that are open
}

// An htmlBlock is a block element that is open, with the state before it.
type htmlBlock struct {
	name  string
	style cstyle
	align string
}

// htmlBlock sets a block of HTML. A block that shows nothing, such as a
// comment, takes no room on the page.
func (l *layout) htmlBlock(n *ast.HTMLBlock, f frame) []line {
	var raw strings.Builder
	segments := n.Lines()
	for i := range segments.Len() {
		segment := segments.At(i)
		raw.Write(segment.Value(l.doc.body))
	}
	if n.HasClosure() {
		raw.Write(n.ClosureLine.Value(l.doc.body))
	}

	h := &htmlLayout{l: l, f: f, src: l.doc.lineOf(n), style: f.base, align: AlignLeft}
	h.in.l = l
	for _, token := range tokenizeHTML(raw.String()) {
		h.token(token)
	}
	h.flush()
	return h.lines
}

// flush sets the text that was collected as lines of the block.
func (h *htmlLayout) flush() {
	h.in.text.trimSpace()
	if !h.in.text.empty() {
		if h.gap && len(h.lines) > 0 {
			h.lines = appendBlank(h.lines, 1, h.src)
		}
		h.lines = append(h.lines, h.l.set(&h.in.text, h.f, h.align, h.src)...)
		h.gap = false
	}
	h.in.text = flow{}
}

// push opens a block element.
func (h *htmlLayout) push(token htmlToken) {
	h.open = append(h.open, htmlBlock{name: token.name, style: h.style, align: h.align})
	switch strings.ToLower(token.attr("align")) {
	case AlignCenter:
		h.align = AlignCenter
	case AlignRight:
		h.align = AlignRight
	case AlignLeft:
		h.align = AlignLeft
	}
	if token.name == "center" {
		h.align = AlignCenter
	}
}

// pop closes the block element with the name, and the elements in it.
func (h *htmlLayout) pop(name string) {
	for i := len(h.open) - 1; i >= 0; i-- {
		if h.open[i].name == name {
			h.style, h.align = h.open[i].style, h.open[i].align
			h.open = h.open[:i]
			return
		}
	}
}

// token handles one piece of the HTML.
func (h *htmlLayout) token(token htmlToken) {
	l := h.l
	if h.skip != "" {
		if token.close && token.name == h.skip {
			h.skip = ""
		}
		return
	}
	if token.name == "" {
		h.in.text.add(html.UnescapeString(token.text), h.style, h.link)
		return
	}

	switch token.name {
	case "script", "style", "head", "template", "svg":
		if !token.close && !token.closed {
			h.skip = token.name
		}

	case "p", "blockquote", "ul", "ol", "dl", "table", "details", "pre", "figure",
		"h1", "h2", "h3", "h4", "h5", "h6":
		h.flush()
		h.gap = true
		if token.close {
			h.pop(token.name)
			return
		}
		h.push(token)
		if len(token.name) == 2 && token.name[0] == 'h' {
			hs := l.theme.heading(int(token.name[1] - '0'))
			h.style = h.f.base.with(l.c.style(hs.Style))
			h.in.prefix(hs.Prefix, h.style, "")
		}

	case "div", "center", "section", "article", "header", "footer", "main", "nav",
		"figcaption", "thead", "tbody", "tfoot", "tr", "dd", "form":
		h.flush()
		if token.close {
			h.pop(token.name)
			return
		}
		h.push(token)

	case "li", "summary", "dt":
		h.flush()
		if token.close {
			h.pop(token.name)
			return
		}
		h.push(token)
		marker := h.f.base.with(l.c.style(l.theme.List.Marker))
		switch token.name {
		case "li":
			h.in.text.word(l.c.bullet(h.f.depth)+" ", marker, "")
		case "summary":
			h.in.text.word("▸ ", marker, "")
			h.style = h.style.with(l.c.style(l.theme.Strong))
		case "dt":
			h.style = h.style.with(l.c.style(l.theme.Term))
		}

	case "td", "th":
		// The cells of a row are side by side, with space between them.
		if !token.close && !h.in.text.empty() {
			h.in.text.trimSpace()
			h.in.text.word("   ", h.f.base, "")
		}

	case "hr":
		h.flush()
		if len(h.lines) > 0 {
			h.lines = appendBlank(h.lines, 1, h.src)
		}
		h.lines = append(h.lines, l.thematicBreak(h.f, h.src))
		h.gap = true

	default:
		h.style, h.link = h.in.tag(token, h.style, h.link, 0)
	}
}
