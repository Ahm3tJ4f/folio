package render

import (
	"slices"
	"strings"

	glamansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
	astext "github.com/yuin/goldmark/extension/ast"
)

const (
	columnGap = 2 // the space between the columns of a table
	minColumn = 4 // the narrowest a column gets, unless its words are shorter
)

// table renders a table in the style of booktabs: the header in bold, one
// rule under it, and space between the columns instead of lines. The table
// spans the width of the text column. A table with too many columns to fit
// is cut at the edge of the column.
func (r *renderer) table(n *astext.Table, width int) []row {
	columns := len(n.Alignments)
	if columns == 0 {
		return nil
	}

	// Collect the cells. The first row is the header.
	var grid [][]*astext.TableCell
	for tr := n.FirstChild(); tr != nil; tr = tr.NextSibling() {
		cells := make([]*astext.TableCell, columns)
		i := 0
		for c := tr.FirstChild(); c != nil && i < columns; c = c.NextSibling() {
			cells[i], _ = c.(*astext.TableCell)
			i++
		}
		grid = append(grid, cells)
	}

	// Measure the cells to share the width out between the columns.
	available := width - columnGap*(columns-1)
	natural := make([]int, columns)
	words := make([]int, columns)
	for i, cells := range grid {
		for j, cell := range cells {
			lines := r.cell(cell, max(available, minColumn), r.cellStyle(i))
			natural[j] = max(natural[j], maxWidth(lines))
			words[j] = max(words[j], longestWord(lines))
		}
	}
	widths := fitColumns(natural, words, available)

	line := r.lineOf(n)
	var rows []row
	for i, cells := range grid {
		// The header is on the first line of the table, and each row
		// after it on a line of its own after the delimiter row.
		rowLine := line
		if i > 0 {
			rowLine = line + 1 + i
		}

		texts := make([][]string, columns)
		height := 1
		for j, cell := range cells {
			texts[j] = r.cell(cell, widths[j], r.cellStyle(i))
			height = max(height, len(texts[j]))
		}

		for k := range height {
			parts := make([]string, columns)
			for j := range columns {
				var s string
				if k < len(texts[j]) {
					s = texts[j][k]
				}
				parts[j] = align(s, widths[j], n.Alignments[j])
			}
			text := strings.Join(parts, strings.Repeat(" ", columnGap))
			text = ansi.Truncate(strings.TrimRight(text, " "), width, "")
			rows = append(rows, row{text: text, line: rowLine})
		}

		if i == 0 {
			rule := r.styles.tableRule.Render(strings.Repeat("─", width))
			rows = append(rows, row{text: rule, line: line + 1})
		}
	}
	return rows
}

// cell renders the text of a table cell, which may be missing.
func (r *renderer) cell(cell *astext.TableCell, width int, style *glamansi.StyleConfig) []string {
	if cell == nil {
		return nil
	}
	return r.glamourText(cell, width, style)
}

// cellStyle returns the glamour styles for the cells of row i of a table.
func (r *renderer) cellStyle(i int) *glamansi.StyleConfig {
	if i == 0 {
		return &r.styles.strong
	}
	return &r.styles.body
}

// fitColumns returns the widths of the columns of a table that is width
// cells wide. Each column wants the width of its widest cell. If the columns
// do not fit, the widest one gives up space first, but none gets narrower
// than its longest word, so words do not break. Only when the longest words
// do not fit side by side, the longest of them break, down to minColumn
// cells. If the columns do not fit even then, the table is wider than the
// width. Space that is left over is shared out evenly.
func fitColumns(natural, words []int, width int) []int {
	least := make([]int, len(words))
	for i, w := range words {
		least[i] = min(w, minColumn)
	}
	floor := shrink(words, least, width)
	widths := shrink(natural, floor, width)

	if spare := width - total(widths); spare > 0 {
		for i := range widths {
			widths[i] += spare / len(widths)
			if i < spare%len(widths) {
				widths[i]++
			}
		}
	}
	return widths
}

// shrink takes space from the widest of the columns, one cell at a time,
// until they fit in the width. No column gets narrower than its floor.
func shrink(columns, floor []int, width int) []int {
	widths := slices.Clone(columns)
	for total(widths) > width {
		widest := -1
		for i, w := range widths {
			if w > floor[i] && (widest == -1 || w > widths[widest]) {
				widest = i
			}
		}
		if widest == -1 {
			break
		}
		widths[widest]--
	}
	return widths
}

// align pads the text of a cell to the width of its column.
func align(s string, width int, alignment astext.Alignment) string {
	pad := max(0, width-ansi.StringWidth(s))

	var left int
	switch alignment {
	case astext.AlignRight:
		left = pad
	case astext.AlignCenter:
		left = pad / 2
	case astext.AlignLeft, astext.AlignNone:
		left = 0
	}
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", pad-left)
}

// maxWidth returns the width of the widest line.
func maxWidth(lines []string) int {
	var w int
	for _, line := range lines {
		w = max(w, ansi.StringWidth(line))
	}
	return w
}

// longestWord returns the width of the longest word in the lines.
func longestWord(lines []string) int {
	var w int
	for _, line := range lines {
		for _, word := range strings.Fields(ansi.Strip(line)) {
			w = max(w, ansi.StringWidth(word))
		}
	}
	return w
}

// total returns the sum of the numbers.
func total(numbers []int) int {
	var sum int
	for _, n := range numbers {
		sum += n
	}
	return sum
}
