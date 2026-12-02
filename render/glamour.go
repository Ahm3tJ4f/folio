package render

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	glamansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	goldmarkrenderer "github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// trailingPadding matches the styled spaces that glamour pads each line
// with, for example "\x1b[38;2;206;205;195m \x1b[m".
var trailingPadding = regexp.MustCompile(`(?:\x1b\[[0-9;]*m ?\x1b\[m| )+$`)

// A glamourKey names a glamour renderer by its width and styles.
type glamourKey struct {
	width int
	style *glamansi.StyleConfig
}

// glamourBlock renders the block n alone with glamour. It moves n into a new
// document, so glamour sees it as the first block and puts no space before
// it. Then it puts n back in its place, so a loop over the blocks of the
// document can go on to the next sibling of n.
func (r *renderer) glamourBlock(n ast.Node, width int, style *glamansi.StyleConfig) []string {
	parent, next := n.Parent(), n.NextSibling()

	doc := ast.NewDocument()
	doc.AppendChild(doc, n)
	lines := r.glamourRender(doc, width, style)

	if next != nil {
		parent.InsertBefore(parent, next, n)
	} else {
		parent.AppendChild(parent, n)
	}
	return lines
}

// glamourText renders the inline content of n with glamour, as paragraphs of
// the width. This draws the text of paragraphs, list items, table cells, and
// terms, without the layout that glamour gives to the blocks around them.
// The content goes back to n when it is drawn.
//
// Glamour joins all lines of a paragraph, so the text is cut into one
// paragraph for each hard line break.
func (r *renderer) glamourText(n ast.Node, width int, style *glamansi.StyleConfig) []string {
	paragraphs := []ast.Node{ast.NewParagraph()}
	for c := n.FirstChild(); c != nil; c = n.FirstChild() {
		paragraph := paragraphs[len(paragraphs)-1]
		paragraph.AppendChild(paragraph, c)
		if t, ok := c.(*ast.Text); ok && t.HardLineBreak() && n.HasChildren() {
			paragraphs = append(paragraphs, ast.NewParagraph())
		}
	}

	lines := make([]string, 0, len(paragraphs))
	for _, paragraph := range paragraphs {
		doc := ast.NewDocument()
		doc.AppendChild(doc, paragraph)
		lines = append(lines, r.glamourRender(doc, width, style)...)
		moveChildren(n, paragraph)
	}
	return lines
}

// glamourRender renders the document with glamour. It returns the lines
// without the padding and the blank lines that glamour puts around them.
func (r *renderer) glamourRender(doc ast.Node, width int, style *glamansi.StyleConfig) []string {
	var buf bytes.Buffer
	if err := r.glamourRenderer(width, style).Render(&buf, r.source, doc); err != nil {
		r.fail(fmt.Errorf("unable to render markdown: %w", err))
		return nil
	}

	lines := strings.Split(buf.String(), "\n")
	for i, line := range lines {
		lines[i] = trailingPadding.ReplaceAllString(line, "")
	}
	return trimBlankLines(lines)
}

// glamourRenderer returns a markdown renderer that draws with glamour in the
// style and wraps text at the width. A page asks for the same few widths
// many times, so the renderers are kept.
func (r *renderer) glamourRenderer(width int, style *glamansi.StyleConfig) goldmarkrenderer.Renderer {
	// Glamour does not wrap text at a width below one cell.
	width = max(width, 1)

	key := glamourKey{width: width, style: style}
	if gr, ok := r.glamourRenderers[key]; ok {
		return gr
	}

	ar := glamansi.NewRenderer(glamansi.Options{WordWrap: width, Styles: *style})
	gr := goldmarkrenderer.NewRenderer(goldmarkrenderer.WithNodeRenderers(util.Prioritized(ar, 1000)))
	r.glamourRenderers[key] = gr
	return gr
}

// moveChildren moves the children of src to the end of dst.
func moveChildren(dst, src ast.Node) {
	for c := src.FirstChild(); c != nil; c = src.FirstChild() {
		dst.AppendChild(dst, c)
	}
}

// trimBlankLines removes the blank lines at the start and at the end.
func trimBlankLines(lines []string) []string {
	for len(lines) > 0 && isBlank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && isBlank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// isBlank reports whether the styled line shows nothing.
func isBlank(line string) bool {
	return strings.TrimSpace(ansi.Strip(line)) == ""
}
