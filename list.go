package folio

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	astext "github.com/yuin/goldmark/extension/ast"
)

// list sets a list. Each item starts with its marker, and the lines after
// the first hang under the start of its text.
func (l *layout) list(n *ast.List, f frame) []line {
	ls := &l.theme.List
	markerStyle := cstyle{fg: f.base.fg, bg: f.base.bg}.with(l.c.style(ls.Marker))

	// The numbers of an ordered list end in one column, so the text of
	// all items starts in one column.
	digits := len(strconv.Itoa(n.Start + n.ChildCount() - 1))
	number := n.Start

	var lines []line
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		marker := l.c.bullet(f.depth)
		if n.IsOrdered() {
			marker = strings.Repeat(" ", digits-len(strconv.Itoa(number))) + strconv.Itoa(number) + string(n.Marker)
		}

		itemFrame := f
		if box := taskCheckBox(item); box != nil {
			task := ls.TaskTodo
			if box.IsChecked {
				task = ls.TaskDone
				itemFrame.base = f.base.with(l.c.style(ls.Done))
			}
			if n.IsOrdered() {
				marker += " " + task
			} else {
				marker = task
			}
		}
		marker += " "

		if item != n.FirstChild() && !n.IsTight {
			lines = appendBlank(lines, max(0, l.theme.Layout.BlockSpacing), l.doc.lineOf(item))
		}
		lines = append(lines, l.listItem(item, l.styled(marker, markerStyle), ansi.StringWidth(marker), itemFrame, f, n.IsTight)...)
		number++
	}
	return lines
}

// taskCheckBox returns the check box of a task list item, or nil if the
// item is not a task.
func taskCheckBox(item ast.Node) *astext.TaskCheckBox {
	if first := item.FirstChild(); first != nil {
		if box, ok := first.FirstChild().(*astext.TaskCheckBox); ok {
			return box
		}
	}
	return nil
}

// listItem sets a list item. Its blocks start where its text starts, and a
// list in it one level further than the item. A long marker, such as
// "10.", pushes the list in it to the start of the text too. The text of
// the item is set in the frame f, and the lists in it in the frame outer.
func (l *layout) listItem(item ast.Node, marker string, hang int, f, outer frame, tight bool) []line {
	level := max(1, l.theme.List.Indent)

	var lines []line
	for c := item.FirstChild(); c != nil; c = c.NextSibling() {
		indent := nestIndent(f.width, hang)
		inner := f
		if c.Kind() == ast.KindList {
			indent = nestIndent(f.width, max(level, hang))
			inner = outer
			inner.depth++
		}

		block := l.block(c, inner.narrow(indent))
		if len(block) == 0 {
			continue
		}
		if len(lines) > 0 && !tight {
			lines = appendBlank(lines, max(0, l.theme.Layout.BlockSpacing), block[0].src)
		}
		if len(lines) == 0 {
			// The marker takes the place of the indent on the first line.
			lines = l.hang(block, marker, hang, indent)
			continue
		}
		lines = append(lines, indentLines(block, indent)...)
	}

	if len(lines) == 0 {
		return []line{{text: marker, width: hang, src: l.doc.lineOf(item)}}
	}
	return lines
}

// indentLines moves the text of the lines n cells to the right. Blank
// lines stay empty.
func indentLines(lines []line, n int) []line {
	if n <= 0 {
		return lines
	}
	pad := strings.Repeat(" ", n)
	for i := range lines {
		if lines[i].width > 0 {
			lines[i].text = pad + lines[i].text
			lines[i].width += n
		}
	}
	return lines
}

// definitionList sets a definition list: each term in the style of terms,
// and the descriptions of the term below it, moved to the right.
func (l *layout) definitionList(n *astext.DefinitionList, f frame) []line {
	indent := nestIndent(f.width, max(1, l.theme.List.Indent))

	var lines []line
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *astext.DefinitionTerm:
			src := l.doc.lineOf(c)
			// A term after a description starts a new entry.
			if prev := c.PreviousSibling(); prev != nil && prev.Kind() == astext.KindDefinitionDescription {
				lines = append(lines, line{src: src})
			}
			term := l.inlineText(c.FirstChild(), f.base.with(l.c.style(l.theme.Term)))
			lines = append(lines, l.set(term, f, AlignLeft, src)...)
		case *astext.DefinitionDescription:
			lines = append(lines, indentLines(l.stack(c.FirstChild(), f.narrow(indent)), indent)...)
		}
	}
	return lines
}
