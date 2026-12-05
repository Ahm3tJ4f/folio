package folio

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	astext "github.com/yuin/goldmark/extension/ast"
)

const (
	columnGap = 2 // the space between the columns of a table without lines
	minColumn = 4 // the narrowest a column gets, unless its words are shorter
)

// The characters of the lines of a table: the corners and the joins, from
// the top left to the bottom right, and then the two lines.
type tableGlyphs struct {
	topLeft, top, topRight          string
	left, cross, right              string
	bottomLeft, bottom, bottomRight string
	horizontal, vertical            string
}

var (
	gridGlyphs    = tableGlyphs{"┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘", "─", "│"}
	roundedGlyphs = tableGlyphs{"╭", "┬", "╮", "├", "┼", "┤", "╰", "┴", "╯", "─", "│"}
)

// table sets a table. In the style of booktabs, the header is above one
// rule, and space is between the columns instead of lines. A table with
// too many columns to fit is cut at the edge of the column.
func (l *layout) table(n *astext.Table, f frame) []line {
	columns := len(n.Alignments)
	if columns == 0 {
		return nil
	}
	ts := &l.theme.Table
	headerStyle := f.base.with(l.c.style(ts.Header))
	boxed := ts.Border == BorderGrid || ts.Border == BorderRounded

	// Collect the text of the cells. The first row is the header.
	var grid [][]*flow
	for tr := n.FirstChild(); tr != nil; tr = tr.NextSibling() {
		style := f.base
		if len(grid) == 0 {
			style = headerStyle
		}
		cells := make([]*flow, columns)
		i := 0
		for c := tr.FirstChild(); c != nil && i < columns; c = c.NextSibling() {
			cells[i] = l.inlineText(c.FirstChild(), style)
			i++
		}
		grid = append(grid, cells)
	}

	// Share the width out between the columns.
	available := f.width - columnGap*(columns-1)
	if boxed {
		available = f.width - (columns + 1) - 2*columns
	}
	natural := make([]int, columns)
	words := make([]int, columns)
	for _, cells := range grid {
		for j, cell := range cells {
			if cell == nil {
				continue
			}
			lineWidth, chunk := cell.naturalWidth()
			natural[j] = max(natural[j], lineWidth)
			words[j] = max(words[j], chunk)
		}
	}
	widths := fitColumns(natural, words, max(available, columns), ts.Expand && !boxed)

	// Set the cells. If a cell of the body takes more than one line, the
	// rows need space between them to stay apart.
	type row struct {
		cells  [][]textLine
		height int
	}
	rows := make([]row, len(grid))
	loose := false
	for i, cells := range grid {
		rows[i] = row{cells: make([][]textLine, columns), height: 1}
		for j, cell := range cells {
			if cell == nil || cell.empty() {
				continue
			}
			rows[i].cells[j] = cell.wrap(widths[j])
			rows[i].height = max(rows[i].height, len(rows[i].cells[j]))
		}
		loose = loose || (i > 0 && rows[i].height > 1)
	}

	tableWidth := total(widths) + columnGap*(columns-1)
	if boxed {
		tableWidth = total(widths) + (columns + 1) + 2*columns
	}
	borderStyle := cstyle{fg: l.c.color(ts.BorderColor), bg: f.base.bg}
	glyphs := gridGlyphs
	if ts.Border == BorderRounded {
		glyphs = roundedGlyphs
	}
	// border returns a line of the frame of the table.
	border := func(left, join, right string, src int) line {
		var b strings.Builder
		b.WriteString(left)
		for j, w := range widths {
			if j > 0 {
				b.WriteString(join)
			}
			b.WriteString(strings.Repeat(glyphs.horizontal, w+2))
		}
		b.WriteString(right)
		return l.fit(line{text: l.styled(b.String(), borderStyle), width: tableWidth, src: src}, f.width)
	}
	bar := l.styled(glyphs.vertical, borderStyle)

	first := l.doc.lineOf(n)
	var lines []line
	if boxed {
		lines = append(lines, border(glyphs.topLeft, glyphs.top, glyphs.topRight, first))
	}
	for i, r := range rows {
		// The header is on the first line of the table, and each row
		// after it on a line of its own after the delimiter row.
		src := first
		if i > 0 {
			src = first + 1 + i
		}

		if i > 1 && loose {
			if boxed {
				lines = append(lines, border(glyphs.left, glyphs.cross, glyphs.right, src))
			} else {
				lines = append(lines, line{src: src})
			}
		}

		for k := range r.height {
			var b strings.Builder
			width := 0
			for j := range columns {
				var cell textLine
				if k < len(r.cells[j]) {
					cell = r.cells[j][k]
				}
				left, right := alignCell(cell.width, widths[j], n.Alignments[j])

				switch {
				case boxed:
					b.WriteString(bar)
					b.WriteString(strings.Repeat(" ", left+1))
					b.WriteString(l.emit(cell.atoms))
					b.WriteString(strings.Repeat(" ", right+1))
					width += widths[j] + 3
				default:
					if j > 0 {
						b.WriteString(strings.Repeat(" ", columnGap))
						width += columnGap
					}
					b.WriteString(strings.Repeat(" ", left))
					b.WriteString(l.emit(cell.atoms))
					// The space after the last column is not needed.
					if j < columns-1 {
						b.WriteString(strings.Repeat(" ", right))
						width += widths[j]
					} else {
						width += left + cell.width
					}
				}
			}
			if boxed {
				b.WriteString(bar)
				width++
			}
			text := b.String()
			if !boxed {
				trimmed := strings.TrimRight(text, " ")
				width -= len(text) - len(trimmed)
				text = trimmed
			}
			lines = append(lines, l.fit(line{text: text, width: width, src: src}, f.width))
		}

		if i == 0 {
			switch {
			case boxed:
				lines = append(lines, border(glyphs.left, glyphs.cross, glyphs.right, first+1))
			case ts.Border != BorderNone:
				w := min(tableWidth, f.width)
				lines = append(lines, line{text: l.styled(strings.Repeat("─", w), borderStyle), width: w, src: first + 1})
			}
		}
	}
	if boxed {
		lines = append(lines, border(glyphs.bottomLeft, glyphs.bottom, glyphs.bottomRight, lines[len(lines)-1].src))
	}
	return lines
}

// fit cuts the line at the width, if it is wider.
func (l *layout) fit(ln line, width int) line {
	if ln.width > width {
		ln.text = ansi.Truncate(ln.text, width, "")
		ln.width = width
	}
	return ln
}

// alignCell returns the space on the left and on the right of the text of
// a cell that is cell cells wide, in a column of the width.
func alignCell(cell, width int, alignment astext.Alignment) (left, right int) {
	pad := max(0, width-cell)
	switch alignment {
	case astext.AlignRight:
		left = pad
	case astext.AlignCenter:
		left = pad / 2
	case astext.AlignLeft, astext.AlignNone:
		left = 0
	}
	return left, pad - left
}

// fitColumns returns the widths of the columns of a table that is width
// cells wide. Each column wants the width of its widest cell. If the
// columns do not fit, the widest one gives up space first, but none gets
// narrower than its longest word, so words do not break. Only when the
// longest words do not fit side by side, the longest of them break, down
// to minColumn cells. If the columns do not fit even then, the table is
// wider than the width. If expand is true, space that is left over is
// shared out evenly.
func fitColumns(natural, words []int, width int, expand bool) []int {
	least := make([]int, len(words))
	for i, w := range words {
		least[i] = max(1, min(w, minColumn))
	}
	floor := shrink(words, least, width)
	for i := range floor {
		floor[i] = max(floor[i], 1)
	}
	widths := shrink(natural, floor, width)

	if spare := width - total(widths); expand && spare > 0 {
		for i := range widths {
			widths[i] += spare / len(widths)
			if i < spare%len(widths) {
				widths[i]++
			}
		}
	}
	for i := range widths {
		widths[i] = max(widths[i], 1)
	}
	return widths
}

// shrink takes space from the widest of the columns until they fit in the
// width. No column gets narrower than its floor.
func shrink(columns, floor []int, width int) []int {
	widths := slices.Clone(columns)
	for over := total(widths) - width; over > 0; {
		// Find the widest column that can give, and the next widest.
		widest, next := -1, 0
		for i, w := range widths {
			if w <= floor[i] {
				continue
			}
			if widest == -1 || w > widths[widest] {
				if widest != -1 {
					next = max(next, widths[widest])
				}
				widest = i
			} else {
				next = max(next, w)
			}
		}
		if widest == -1 {
			break
		}
		// Take it down to the next widest in one step.
		take := min(over, max(1, widths[widest]-max(next, floor[widest])))
		widths[widest] -= take
		over -= take
	}
	return widths
}

// total returns the sum of the numbers.
func total(numbers []int) int {
	var sum int
	for _, n := range numbers {
		sum += n
	}
	return sum
}
