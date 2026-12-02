// Package render sets markdown documents as styled lines of text for the
// terminal.
//
// Folio parses the markdown with goldmark and lays out the page itself:
// headings, lists, tables, code blocks, and rules. Glamour draws the text
// inside them, so inline styles, links, wrapping, and wide characters work
// as they do in glow.
package render

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strings"

	glamansi "charm.land/glamour/v2/ansi"
	"github.com/alecthomas/chroma/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	astext "github.com/yuin/goldmark/extension/ast"
	goldmarkrenderer "github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
)

const (
	// MinMeasure is the narrowest the text column gets, in cells.
	MinMeasure = 20

	sideMargin  = 3           // the least space on each side of the text column
	pageMargin  = 3           // blank lines above and below the document
	levelIndent = 3           // how far each level of a nested list is indented
	minNested   = 10          // the narrowest a nested block gets, so its words do not break
	minRule     = 3           // the shortest rule after a heading
	ornament    = "·   ◆   ·" // the mark of a thematic break
)

// frontMatter matches YAML front matter at the start of a document, for
// example "---\ntitle: Notes\n---\n".
var frontMatter = regexp.MustCompile(`(?ms)\A---\r?\n.*?^---\r?(?:\n|\z)`)

// Options configure a render.
type Options struct {
	Title   string  // the name shown above the document; empty for none
	Width   int     // the width of the text column, in cells
	Palette Palette // the colors
}

// A Page is a rendered document.
type Page struct {
	// Lines holds the styled lines of the page. They fit in Width, except
	// that wrapping can let a run of hyphens at the end of a line hang past
	// it, as in glow.
	Lines []string

	// Width is the width of the text column that the page is set in.
	Width int

	// sources holds, for each line of the page, the line of the source
	// that it belongs to. The blank lines before a block belong to it.
	sources []int
}

// SourceLine returns the line of the source, counting from 1, that line i
// of the page belongs to.
func (p *Page) SourceLine(i int) int {
	if len(p.sources) == 0 {
		return 1
	}
	return p.sources[min(max(i, 0), len(p.sources)-1)]
}

// LineOf returns the first line of the page that belongs to the source
// line n, or to a source line after it.
func (p *Page) LineOf(n int) int {
	return min(sort.SearchInts(p.sources, n), max(len(p.sources)-1, 0))
}

// Measure returns the width of the text column on a screen that is width
// cells wide. The column is at most limit cells wide and keeps a margin on
// each side, but it never gets narrower than MinMeasure.
func Measure(width, limit int) int {
	return min(limit, max(MinMeasure, width-2*sideMargin))
}

// Margin returns the space on the left of a text column that is measure
// cells wide, in the middle of a screen that is width cells wide. A column
// that is wider than the screen starts at its left edge.
func Margin(width, measure int) int {
	return max(0, (width-measure)/2)
}

// Render sets the markdown source as a page. If a part of the document fails
// to render, Render returns the rest of the page with the error.
func Render(source []byte, opts Options) (*Page, error) {
	r := newRenderer(source, opts)
	page := r.page()
	return page, r.err
}

// A row is one line of a page.
type row struct {
	text string // the styled text
	line int    // the line of the source that it shows
}

// A renderer sets one document. It keeps the glamour renderers and the
// lexers it finds, so it is not safe for use by more than one goroutine.
type renderer struct {
	source           []byte                                   // the markdown, without front matter
	breaks           []int                                    // the offsets of the line breaks in the source
	skipped          int                                      // the lines of front matter cut from the source
	title            string                                   // the name shown above the document
	width            int                                      // the width of the text column
	styles           *styles                                  // the styles of the palette
	glamourRenderers map[glamourKey]goldmarkrenderer.Renderer // the glamour renderers made so far
	languages        map[string]chroma.Lexer                  // the lexers of the languages of code blocks
	err              error                                    // the first error, if any
}

// newRenderer returns a renderer for the markdown source. It cuts the front
// matter from the source, and notes where the lines of the source start.
func newRenderer(source []byte, opts Options) *renderer {
	r := &renderer{
		title:            opts.Title,
		width:            opts.Width,
		styles:           newStyles(opts.Palette),
		glamourRenderers: map[glamourKey]goldmarkrenderer.Renderer{},
		languages:        map[string]chroma.Lexer{},
	}

	// Front matter is metadata for other tools, so it is not shown.
	if loc := frontMatter.FindIndex(source); loc != nil {
		r.skipped = bytes.Count(source[:loc[1]], []byte("\n"))
		source = source[loc[1]:]
	}
	r.source = source

	for i, c := range source {
		if c == '\n' {
			r.breaks = append(r.breaks, i)
		}
	}
	return r
}

// fail keeps the first error of the render.
func (r *renderer) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// page lays out the page: the title and the blocks of the document, with
// space between them and a margin around them.
func (r *renderer) page() *Page {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList))
	doc := md.Parser().Parse(text.NewReader(r.source))

	var rows []row
	if r.title != "" {
		title := ansi.Truncate(r.title, r.width, "…")
		rows = append(rows, row{text: r.styles.title.Render(title), line: 1})
	}
	rows = r.stack(rows, doc.FirstChild(), r.width, &r.styles.body)

	line := 1
	if len(rows) > 0 {
		line = rows[len(rows)-1].line
	}
	rows = slices.Concat(blankRows(pageMargin, 1), rows, blankRows(pageMargin, line))

	page := &Page{Width: r.width}
	for _, row := range rows {
		page.Lines = append(page.Lines, row.text)
		page.sources = append(page.sources, row.line)
	}
	return page
}

// stack renders the block n and the blocks after it, and puts them below the
// rows, with space between them.
func (r *renderer) stack(rows []row, n ast.Node, width int, style *glamansi.StyleConfig) []row {
	for ; n != nil; n = n.NextSibling() {
		block := r.block(n, width, style)
		if len(block) == 0 {
			continue
		}
		if len(rows) > 0 {
			rows = append(rows, blankRows(spaceBefore(n), block[0].line)...)
		}
		rows = append(rows, block...)
	}
	return rows
}

// block renders the block n to fit the width. Its text is drawn in the
// style.
func (r *renderer) block(n ast.Node, width int, style *glamansi.StyleConfig) []row {
	width = max(width, 1)

	switch n := n.(type) {
	case *ast.Heading:
		return rowsOf(r.heading(n, width, style), r.lineOf(n))
	case *ast.Paragraph, *ast.TextBlock:
		return rowsOf(r.glamourText(n, width, style), r.lineOf(n))
	case *ast.Blockquote:
		return r.blockquote(n, width)
	case *ast.List:
		return r.list(n, width, style)
	case *astext.DefinitionList:
		return r.definitionList(n, width, style)
	case *astext.Table:
		return r.table(n, width)
	case *ast.FencedCodeBlock:
		return r.codeBlock(n, string(n.Language(r.source)), width)
	case *ast.CodeBlock:
		return r.codeBlock(n, "", width)
	case *ast.ThematicBreak:
		return rowsOf([]string{r.thematicBreak(width)}, r.lineOf(n))
	default:
		// Glamour draws the other blocks, such as HTML, whole.
		return rowsOf(r.glamourBlock(n, width, style), r.lineOf(n))
	}
}

// spaceBefore returns the number of blank lines before the block n. The
// first two levels of headings open sections, so they get more space.
func spaceBefore(n ast.Node) int {
	if h, ok := n.(*ast.Heading); ok && h.Level <= 2 {
		return 2
	}
	return 1
}

// heading renders a heading. A second-level heading opens a section, so a
// rule runs from its title to the edge of the column.
func (r *renderer) heading(n *ast.Heading, width int, style *glamansi.StyleConfig) []string {
	lines := r.glamourBlock(n, width, style)
	if n.Level != 2 || len(lines) == 0 {
		return lines
	}

	last := len(lines) - 1
	if fill := width - ansi.StringWidth(lines[last]) - 2; fill >= minRule {
		lines[last] += "  " + r.styles.rule.Render(strings.Repeat("─", fill))
	}
	return lines
}

// thematicBreak renders a thematic break: an ornament in the middle of the
// column.
func (r *renderer) thematicBreak(width int) string {
	indent := max(0, (width-ansi.StringWidth(ornament))/2)
	return strings.Repeat(" ", indent) + r.styles.ornament.Render(ornament)
}

// lineOf returns the line of the source, counting from 1, where the block n
// starts.
func (r *renderer) lineOf(n ast.Node) int {
	pos := n.Pos()
	if pos < 0 && n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
		pos = n.Lines().At(0).Start
	}
	switch {
	case pos >= 0:
		return r.lineAt(pos)
	case n.Parent() != nil:
		return r.lineOf(n.Parent())
	default:
		return 1
	}
}

// lineAt returns the line of the source, counting from 1, that holds the
// byte at offset pos.
func (r *renderer) lineAt(pos int) int {
	return sort.SearchInts(r.breaks, pos) + 1 + r.skipped
}

// rowsOf returns the lines as rows that show the source line.
func rowsOf(lines []string, line int) []row {
	rows := make([]row, len(lines))
	for i, text := range lines {
		rows[i] = row{text: text, line: line}
	}
	return rows
}

// nestIndent returns how far to indent a block that is nested in a block of
// the width, when it is meant to be indent cells in. Deep down in a narrow
// column, nested blocks stop moving to the right, so they keep minNested
// cells and their words do not break into letters.
func nestIndent(width, indent int) int {
	return max(0, min(indent, width-minNested))
}

// indentRows moves the text of the rows n cells to the right. Blank rows
// stay empty.
func indentRows(rows []row, n int) []row {
	for i := range rows {
		if rows[i].text != "" {
			rows[i].text = strings.Repeat(" ", n) + rows[i].text
		}
	}
	return rows
}

// blankRows returns n blank rows that show the source line.
func blankRows(n int, line int) []row {
	rows := make([]row, n)
	for i := range rows {
		rows[i].line = line
	}
	return rows
}
