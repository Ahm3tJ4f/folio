package folio

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
)

// A BlockFunc draws a block node. It returns the styled lines of the block,
// which must fit in the width of the context. If it returns false, folio
// draws the block in the usual way.
type BlockFunc func(ctx *Context, n ast.Node) (lines []string, ok bool)

// An InlineFunc draws an inline node: it returns the pieces of text that
// take the place of the node in its line. If it returns nil, folio draws
// the node in the usual way.
type InlineFunc func(ctx *Context, n ast.Node) []Span

// A CodeFunc draws a code block. It returns the styled lines of the block,
// which must fit in the width of the context. If it returns false, folio
// draws the block in the usual way.
type CodeFunc func(ctx *Context, block CodeBlock) (lines []string, ok bool)

// A Span is a piece of text in a line, with its style. The style is put
// on top of the style of the text around the span.
type Span struct {
	Text  string
	Style Style
	// Link is the address that the text links to, if any.
	Link string
}

// A Context gives a function that draws a part of a document what it needs:
// the room that the part has, the theme, and the ways of folio to style and
// to wrap text. A Context is good only during the call that it was made
// for.
type Context struct {
	l *layout
	f frame
	n ast.Node
}

// context returns the context for a function that draws the node n in the
// frame.
func (l *layout) context(f frame, n ast.Node) *Context {
	return &Context{l: l, f: f, n: n}
}

// Fail reports that the function could not draw its part, for example
// because a tool that it needs is not there. The render goes on, and
// [Renderer.Render] returns the first error that was reported, with the
// line of the source that the part is on. A function that fails usually
// returns false too, so that folio draws the part in the usual way.
func (c *Context) Fail(err error) {
	if err != nil {
		c.l.fail(fmt.Errorf("line %d: %w", c.l.doc.lineOf(c.n), err))
	}
}

// Width returns the room that the part has, in cells. No line that the
// function returns can be wider.
func (c *Context) Width() int {
	return c.f.width
}

// Theme returns the theme of the page. Do not change it.
func (c *Context) Theme() *Theme {
	return c.l.theme.Clone()
}

// ColorProfile returns the color profile of the page.
func (c *Context) ColorProfile() ColorProfile {
	return c.l.c.profile
}

// Source returns the markdown that the positions in the nodes refer to. It
// is the source of the document without its front matter.
func (c *Context) Source() []byte {
	return c.l.doc.body
}

// Line returns the line of the source that the node n starts on, counting
// from 1.
func (c *Context) Line(n ast.Node) int {
	return c.l.doc.lineOf(n)
}

// Text returns the text of the node n and of the nodes in it, without
// styles, as one line.
func (c *Context) Text(n ast.Node) string {
	return plainText(n, c.l.doc.body)
}

// Styled returns the text in the style, on top of the style of the text
// around the part.
func (c *Context) Styled(text string, style Style) string {
	return c.l.styled(clean(text), c.f.base.with(c.l.c.style(style)))
}

// Wrap cuts the text into lines that fit in the width, and returns them in
// the style. A width of zero or less is the width of the context.
func (c *Context) Wrap(text string, style Style, width int) []string {
	if width <= 0 {
		width = c.f.width
	}
	var t flow
	t.add(text, c.f.base.with(c.l.c.style(style)), "")
	wrapped := t.wrap(width)
	lines := make([]string, len(wrapped))
	for i, tl := range wrapped {
		lines[i] = c.l.emit(tl.atoms)
	}
	return lines
}

// Render returns the lines that folio draws for the nodes in the node n,
// in the width. A width of zero or less is the width of the context. Use
// it to put a frame around a standard block.
func (c *Context) Render(n ast.Node, width int) []string {
	f := c.f
	if width > 0 {
		f.width = width
	}
	first := n.FirstChild()
	if first == nil {
		return nil
	}

	var lines []line
	if first.Type() == ast.TypeInline {
		lines = c.l.set(c.l.inlineText(first, f.base), f, AlignLeft, c.l.doc.lineOf(n))
	} else {
		lines = c.l.stack(first, f)
	}
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = ln.text
	}
	return out
}

// Highlight returns the code as styled lines, in the syntax styles of the
// theme. The lines are not wrapped and have no panel behind them.
func (c *Context) Highlight(code, language string) []string {
	tokenLines, _ := tokenize(code, language)
	lines := make([]string, len(tokenLines))
	for i, tokens := range tokenLines {
		atoms := c.l.codeAtoms(tokens)
		// The panel belongs to the code block of folio, not to the code.
		for j := range atoms {
			atoms[j].style.bg = c.f.base.bg
		}
		lines[i] = c.l.emit(atoms)
	}
	return lines
}

// StringWidth returns the number of cells that the text takes in the
// terminal. Escape sequences take no cells.
func StringWidth(text string) int {
	return ansi.StringWidth(text)
}

// Strip returns the text without escape sequences.
func Strip(text string) string {
	if !strings.Contains(text, "\x1b") {
		return text
	}
	return ansi.Strip(text)
}
