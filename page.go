package folio

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

const (
	// MinMeasure is the narrowest the text column gets, in cells.
	MinMeasure = 20

	sideMargin = 3 // the least space on each side of the text column
)

// A Page is a document that was set for the terminal: styled lines of text
// in a column.
type Page struct {
	// Lines holds the styled lines of the page, without line breaks. They
	// fit in Width.
	Lines []string

	// Width is the width of the text column that the page is set in.
	Width int

	// sources holds, for each line of the page, the line of the source
	// that it belongs to. The blank lines before a block belong to it.
	sources []int

	// bigs holds the headings in big letters, in the order of the page.
	bigs []BigHeading
}

// A BigHeading is a heading that a page draws in big letters, on more than
// one line. See [HeadingStyle.Size].
type BigHeading struct {
	// First and Last are the first and the last line of the page that the
	// letters take.
	First, Last int

	// Text is the words of the heading.
	Text string

	// Line is the heading at its normal size, on one line, with its
	// styles. A pager can show it where the big letters do not fit, such
	// as at the top of the screen.
	Line string
}

// BigHeadingAt returns the heading in big letters that the line i of the
// page is a part of. It reports false if the line is not a part of one.
func (p *Page) BigHeadingAt(i int) (BigHeading, bool) {
	k, _ := slices.BinarySearchFunc(p.bigs, i, func(h BigHeading, i int) int { return cmp.Compare(h.Last, i) })
	if k < len(p.bigs) && p.bigs[k].First <= i {
		return p.bigs[k], true
	}
	return BigHeading{}, false
}

// String returns the page as one string, with a line break after each
// line.
func (p *Page) String() string {
	var b strings.Builder
	for _, line := range p.Lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// WriteTo writes the page to w, with a line break after each line.
func (p *Page) WriteTo(w io.Writer) (int64, error) {
	n, err := io.WriteString(w, p.String())
	if err != nil {
		return int64(n), fmt.Errorf("unable to write page: %w", err)
	}
	return int64(n), nil
}

// Indent returns the lines of the page, each moved n cells to the right.
// Blank lines stay empty. Use it with [Margin] to put the text column in
// the middle of the screen.
func (p *Page) Indent(n int) []string {
	if n <= 0 {
		return p.Lines
	}
	pad := strings.Repeat(" ", n)
	lines := make([]string, len(p.Lines))
	for i, line := range p.Lines {
		if line != "" {
			lines[i] = pad + line
		}
	}
	return lines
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
// cells wide, in the standard layout. The column is at most limit cells
// wide and keeps a margin on each side, but it never gets narrower than
// [MinMeasure]. A limit of zero or less is no limit. [Renderer.Measure]
// uses the layout of the theme.
func Measure(width, limit int) int {
	return baseTheme().Layout.measure(width, limit)
}

// Margin returns the space on the left of a text column that is measure
// cells wide, in the middle of a screen that is width cells wide. A column
// that is wider than the screen starts at its left edge.
// [Renderer.Margin] uses the layout of the theme.
func Margin(width, measure int) int {
	return max(0, (width-measure)/2)
}

// measure returns the width of the text column on a screen that is width
// cells wide, in the layout. See [Measure].
func (l LayoutStyle) measure(width, limit int) int {
	measure := max(MinMeasure, width-2*max(0, l.Margin))
	if limit > 0 {
		measure = min(limit, measure)
	}
	return measure
}

// margin returns the space on the left of a text column that is measure
// cells wide on a screen that is width cells wide, in the layout.
func (l LayoutStyle) margin(width, measure int) int {
	room := max(0, width-measure)
	if l.Align == AlignLeft {
		return min(max(0, l.Margin), room)
	}
	return room / 2
}
