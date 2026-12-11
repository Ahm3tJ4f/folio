package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
)

// The pager takes the mouse, to scroll with the wheel. Then the terminal
// cannot select text, so the pager selects it: drag over the page to
// select text, and let go to copy it.

// A point is a cell of the page: a line of the page, and a column of the
// text column.
type point struct{ line, col int }

// before reports whether the point comes before the point q.
func (p point) before(q point) bool {
	return p.line < q.line || (p.line == q.line && p.col < q.col)
}

// A selection is the text between two cells of the page, both included.
type selection struct {
	anchor point // where the drag started
	head   point // where the mouse is now
	active bool  // the button is still down
}

// bounds returns the first cell of the selection, and the cell after the
// last one.
func (s selection) bounds() (start, end point) {
	start, end = s.anchor, s.head
	if end.before(start) {
		start, end = end, start
	}
	end.col++
	return start, end
}

// span returns the columns of the line that the selection holds, the end
// not included, and false if it holds none of the line. An end of -1
// stands for the end of the line.
func (s selection) span(line int) (from, to int, ok bool) {
	start, end := s.bounds()
	if line < start.line || line > end.line {
		return 0, 0, false
	}
	from, to = 0, -1
	if line == start.line {
		from = start.col
	}
	if line == end.line {
		to = end.col
	}
	return from, to, true
}

// pointAt returns the cell of the page at the cell of the screen. A cell
// outside the page is moved to the nearest cell of the page.
func (m model) pointAt(x, y int) point {
	line := m.viewport.YOffset() + min(max(y, 0), max(m.viewport.Height()-1, 0))
	line = min(line, max(len(m.page.Lines)-1, 0))
	col := min(max(x-m.margin(), 0), m.page.Width)
	return point{line: line, col: col}
}

// mouseDown starts a selection at the cell under the mouse, if the mouse
// is over the page.
func (m *model) mouseDown(mouse tea.Mouse) {
	m.sel = nil
	if mouse.Button != tea.MouseLeft || mouse.Y >= m.viewport.Height() || len(m.page.Lines) == 0 {
		return
	}
	p := m.pointAt(mouse.X, mouse.Y)
	m.sel = &selection{anchor: p, head: p, active: true}
}

// mouseDrag moves the end of the selection to the cell under the mouse.
// At the top and the bottom of the page, the page scrolls.
func (m *model) mouseDrag(mouse tea.Mouse) {
	if m.sel == nil || !m.sel.active {
		return
	}
	top := m.viewport.YOffset()
	switch {
	case mouse.Y >= m.viewport.Height():
		m.viewport.ScrollDown(1)
	case mouse.Y <= 0 && top > 0:
		m.viewport.ScrollUp(1)
	}
	m.followViewport(top)
	m.sel.head = m.pointAt(mouse.X, mouse.Y)
}

// mouseUp ends the selection and copies its text. A click without a drag
// selects nothing.
func (m *model) mouseUp() tea.Cmd {
	if m.sel == nil || !m.sel.active {
		return nil
	}
	m.sel.active = false
	if m.sel.anchor == m.sel.head {
		m.sel = nil
		return nil
	}
	return m.copySelection()
}

// copySelection copies the text of the selection.
func (m *model) copySelection() tea.Cmd {
	text := m.selectedText()
	if text == "" {
		return nil
	}
	n := strings.Count(text, "\n") + 1
	message := fmt.Sprintf("copied %d characters", len([]rune(text)))
	if n > 1 {
		message = fmt.Sprintf("copied %d lines", n)
	}
	return tea.Batch(copyText(text), m.showStatusMessage(statusMessage{message, false}))
}

// selectedText returns the text of the selection, as the page shows it,
// without styles and without the spaces at the ends of lines.
func (m model) selectedText() string {
	if m.sel == nil {
		return ""
	}
	start, end := m.sel.bounds()
	var lines []string
	for i := start.line; i <= end.line && i < len(m.page.Lines); i++ {
		from, to, _ := m.sel.span(i)
		plain := ansi.Strip(m.page.Lines[i])
		if to < 0 {
			to = ansi.StringWidth(plain)
		}
		lines = append(lines, strings.TrimRight(ansi.Cut(plain, from, to), " "))
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// paintSelection shows the selection on the rows of the viewport.
func (m model) paintSelection(rows []string) {
	if m.sel == nil {
		return
	}
	margin := m.margin()
	for r, row := range rows {
		line := m.viewport.YOffset() + r
		from, to, ok := m.sel.span(line)
		if !ok || line >= len(m.page.Lines) {
			continue
		}
		// The selection ends where the text of the line ends, as the
		// copied text does.
		text := ansi.StringWidth(strings.TrimRight(ansi.Strip(m.page.Lines[line]), " "))
		if to < 0 || to > text {
			to = text
		}
		width := ansi.StringWidth(row)
		from, to = min(margin+from, width), min(margin+to, width)
		if from >= to {
			continue
		}
		middle := m.renderer.Styled(ansi.Strip(ansi.Cut(row, from, to)), m.styles.pager.Selection)
		rows[r] = ansi.Cut(row, 0, from) + middle + ansi.Cut(row, to, width)
	}
}

// copyText returns a command that copies the text to the clipboard. It
// asks the terminal, which works over ssh too, and it uses the clipboard
// of the system, which works in terminals that do not let programs set
// the clipboard.
func copyText(text string) tea.Cmd {
	return tea.Batch(tea.SetClipboard(text), func() tea.Msg {
		if err := clipboard.WriteAll(text); err != nil {
			log.Debug("unable to use the clipboard of the system", "error", err)
		}
		return nil
	})
}
