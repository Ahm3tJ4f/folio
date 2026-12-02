package render

import (
	"fmt"
	"strconv"
	"strings"

	glamansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

// list renders a list. Each item starts with its marker, and the lines after
// the first hang under the start of its text.
func (r *renderer) list(n *ast.List, width int, style *glamansi.StyleConfig) []row {
	// The numbers of an ordered list are right-aligned, so the text of
	// all items starts in one column.
	digits := len(strconv.Itoa(n.Start + n.ChildCount() - 1))
	number := n.Start

	var rows []row
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		if item != n.FirstChild() && !n.IsTight {
			rows = append(rows, row{line: r.lineOf(item)})
		}
		marker := r.marker(n, item, number, digits)
		rows = append(rows, r.listItem(item, marker, width, n.IsTight, style)...)
		number++
	}
	return rows
}

// marker returns the styled marker of a list item: a bullet or a number, or
// a mark that tells whether a task is done.
func (r *renderer) marker(list *ast.List, item ast.Node, number, digits int) string {
	marker := "•"
	if list.IsOrdered() {
		marker = fmt.Sprintf("%*d.", digits, number)
	}

	if box := taskCheckBox(item); box != nil {
		task := "○"
		if box.IsChecked {
			task = "✓"
		}
		if list.IsOrdered() {
			marker += " " + task
		} else {
			marker = task
		}
	}

	return r.styles.marker.Render(marker) + " "
}

// taskCheckBox returns the check box of a task list item, or nil if the item
// is not a task.
func taskCheckBox(item ast.Node) *astext.TaskCheckBox {
	if text := item.FirstChild(); text != nil {
		if box, ok := text.FirstChild().(*astext.TaskCheckBox); ok {
			return box
		}
	}
	return nil
}

// listItem renders a list item. Its blocks are indented to the start of its
// text, and a nested list one level further than the item. A long marker,
// such as "10.", pushes the nested list to the start of the text too.
func (r *renderer) listItem(item ast.Node, marker string, width int, tight bool, style *glamansi.StyleConfig) []row {
	hang := ansi.StringWidth(marker)

	var rows []row
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		indent := hang
		if c.Kind() == ast.KindList {
			indent = nestIndent(width, max(levelIndent, hang))
		}
		if c != item.FirstChild() && !tight {
			rows = append(rows, row{line: r.lineOf(c)})
		}
		rows = append(rows, indentRows(r.block(c, width-indent, style), indent)...)
	}

	if len(rows) == 0 {
		return []row{{text: marker, line: r.lineOf(item)}}
	}
	// The marker takes the place of the indent on the first line.
	rows[0].text = marker + strings.TrimPrefix(rows[0].text, strings.Repeat(" ", hang))
	return rows
}

// definitionList renders a definition list: each term in bold, and the
// descriptions of the term indented below it.
func (r *renderer) definitionList(n *astext.DefinitionList, width int, style *glamansi.StyleConfig) []row {
	var rows []row
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *astext.DefinitionTerm:
			// A term after a description starts a new entry.
			if prev := c.PreviousSibling(); prev != nil && prev.Kind() == astext.KindDefinitionDescription {
				rows = append(rows, row{line: r.lineOf(c)})
			}
			rows = append(rows, rowsOf(r.glamourText(c, width, &r.styles.strong), r.lineOf(c))...)
		case *astext.DefinitionDescription:
			indent := nestIndent(width, levelIndent)
			blocks := r.stack(nil, c.FirstChild(), width-indent, style)
			rows = append(rows, indentRows(blocks, indent)...)
		}
	}
	return rows
}
