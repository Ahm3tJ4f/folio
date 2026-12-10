package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	minPickerRows = 3  // the fewest items that a list shows
	maxPickerRows = 12 // the most items that a list shows
)

// A pickerItem is one item of a list.
type pickerItem struct {
	label  string // what the item is
	detail string // quiet text at the right of the item
	indent int    // the cells that the label is indented
}

// A picker is a list to choose an item from. The text that the user types
// filters the list.
type picker struct {
	items  []pickerItem
	query  string // the text that filters the items
	shown  []int  // the items that the filter keeps
	cursor int    // the selected item, in shown
	top    int    // the first item in view, in shown
	rows   int    // how many items are in view
}

// newPicker returns a list of the items with the item selected.
func newPicker(items []pickerItem, selected, rows int) picker {
	p := picker{items: items, rows: rows}
	p.filter("")
	p.cursor = min(max(selected, 0), max(len(items)-1, 0))
	p.scroll()
	return p
}

// filter keeps the items that have each word of the query in their label.
// The filter ignores case.
func (p *picker) filter(query string) {
	p.query = query
	words := strings.Fields(strings.ToLower(query))
	p.shown = p.shown[:0]
	for i, item := range p.items {
		label := strings.ToLower(item.label)
		keep := true
		for _, word := range words {
			if !strings.Contains(label, word) {
				keep = false
				break
			}
		}
		if keep {
			p.shown = append(p.shown, i)
		}
	}
	p.cursor, p.top = 0, 0
}

// move moves the selection by n items. It stops at the ends of the list.
func (p *picker) move(n int) {
	p.cursor = min(max(p.cursor+n, 0), max(len(p.shown)-1, 0))
	p.scroll()
}

// scroll brings the selected item into view.
func (p *picker) scroll() {
	if p.cursor < p.top {
		p.top = p.cursor
	}
	if p.cursor >= p.top+p.rows {
		p.top = p.cursor - p.rows + 1
	}
	p.top = max(0, min(p.top, len(p.shown)-p.rows))
}

// selected returns the index of the selected item in the items, or -1 if
// the filter keeps no item.
func (p *picker) selected() int {
	if len(p.shown) == 0 {
		return -1
	}
	return p.shown[p.cursor]
}

// view returns the rows of the list, each width cells wide. The style
// functions draw an item, the selected item, and the detail of an item.
func (p *picker) view(width int, item, selected, detail func(string) string) []string {
	lines := make([]string, p.rows)
	for row := range p.rows {
		i := p.top + row
		if i >= len(p.shown) {
			continue
		}
		it := p.items[p.shown[i]]

		right := printable(it.detail)
		room := width - 2 - ansi.StringWidth(right)
		if right != "" {
			room -= 2
		}
		label := ansi.Truncate(strings.Repeat(" ", it.indent)+printable(it.label), max(room, 1), "…")
		gap := strings.Repeat(" ", max(1, width-1-ansi.StringWidth(label)-ansi.StringWidth(right)-1))
		if i == p.cursor {
			lines[row] = selected(" " + label + gap + right + " ")
		} else {
			lines[row] = item(" "+label+gap) + detail(right) + " "
		}
	}
	return lines
}

// pickerRows returns how many items a list shows on a screen of the
// height.
func pickerRows(height int) int {
	return min(max(height/3, minPickerRows), maxPickerRows)
}

// printable returns the text without control characters, which could
// change the state of the terminal.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			return -1
		}
		return r
	}, text)
}
