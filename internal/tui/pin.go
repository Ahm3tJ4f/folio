package tui

import (
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/charmbracelet/x/ansi"
)

// maxPinned is the most headings that stay at the top of the view.
const maxPinned = 3

// A pin is a heading of the page that can stay at the top of the view
// while its section is read.
type pin struct {
	level int
	line  int    // the line of the page that shows the heading
	name  string // for the pin of the file name: the name, and no line
}

// fileName returns the name of the document that is shown, or the empty
// string if it has none.
func (m *model) fileName() string {
	e := m.entry()
	switch {
	case e == nil:
		return ""
	case e.path != "":
		return filepath.Base(e.path)
	default:
		return e.title
	}
}

// headingPins returns where the headings of the document are on the page.
// A first heading that holds all the others, such as the title of the
// document or the heading of a section that the page shows, is left out:
// it would stay at the top all the time.
func headingPins(page *folio.Page, headings []folio.Heading) []pin {
	pins := make([]pin, 0, len(headings))
	for i, h := range headings {
		if i == 0 && holdsAll(headings) {
			continue
		}
		pins = append(pins, pin{level: h.Level, line: headingLine(page, h)})
	}
	return pins
}

// holdsAll reports whether the first heading holds all the headings after
// it: they all have a lower level.
func holdsAll(headings []folio.Heading) bool {
	if len(headings) == 0 {
		return false
	}
	for _, h := range headings[1:] {
		if h.Level <= headings[0].Level {
			return false
		}
	}
	return true
}

// headingLine returns the line of the page that shows the text of the
// heading. The blank lines above a heading belong to it, so they are
// skipped.
func headingLine(page *folio.Page, h folio.Heading) int {
	i := page.LineOf(h.Line)
	for i < len(page.Lines)-1 && strings.TrimSpace(ansi.Strip(page.Lines[i])) == "" {
		i++
	}
	return i
}

// pinned returns the headings that stay at the top of the view now: the
// heading of the section at the top of the view, and the headings of the
// sections that hold it, while they are above the view. The heading of
// the next section takes their place when it reaches them.
func (m model) pinned() []pin {
	if !m.cfg.PinHeadings {
		return nil
	}
	limit := min(maxPinned, m.viewport.Height()/3)
	top := m.viewport.YOffset()
	// The name of the file is the first row, once the page has moved.
	head := make([]pin, 0, 1)
	if name := m.fileName(); name != "" && top > 0 && limit > 0 {
		head = append(head, pin{name: name})
	}
	if len(m.pins) == 0 {
		return head
	}
	base := len(head)
	var stack []pin
	for _, p := range m.pins {
		// A heading that is in view below the pinned headings ends the
		// search: the headings after it are further down.
		row := p.line - top - base
		if row >= min(len(stack), limit) {
			break
		}
		// It ends the sections of its level and of the levels below.
		n := len(stack)
		for n > 0 && stack[n-1].level >= p.level {
			n--
		}
		stack = stack[:n]
		if row >= min(len(stack), limit) {
			break
		}
		stack = append(stack, p)
	}
	// With too many, the headings nearest to the text stay.
	if len(stack) > limit {
		stack = stack[len(stack)-limit:]
	}
	return append(head, stack...)
}

// firstSeen returns the first line of the page that the reader sees: the
// line below the pinned headings.
func (m model) firstSeen() int {
	return min(m.viewport.YOffset()+len(m.pinned()), max(len(m.page.Lines)-1, 0))
}

// scrollToLine scrolls the page so that its line i is the first line that
// the reader sees, below the headings that are pinned there.
func (m *model) scrollToLine(i int) {
	m.viewport.SetYOffset(i)
	// The pinned headings depend on where the view is, so move again
	// until they stay the same.
	for range maxPinned {
		top := max(0, i-len(m.pinned()))
		if top == m.viewport.YOffset() {
			return
		}
		m.viewport.SetYOffset(top)
	}
}

// paintPins draws the pinned headings over the first rows of the view, on
// the band of the theme. The band goes across the whole screen, so that it
// is not mistaken for a code block of the page.
func (m model) paintPins(rows []string, pins []pin) {
	margin := strings.Repeat(" ", m.margin())
	for i, p := range pins {
		if i >= len(rows) {
			break
		}
		if p.name != "" {
			text := m.renderer.Styled(p.name, m.styles.pager.Status)
			rows[i] = m.renderer.Band(margin+text, m.width, m.styles.pager.Pinned)
			continue
		}
		if p.line >= len(m.page.Lines) {
			break
		}
		rows[i] = m.renderer.Band(margin+m.page.Lines[p.line], m.width, m.styles.pager.Pinned)
	}
}

// clickPin scrolls to the heading of the pinned row that is clicked, and
// reports whether the row holds one.
func (m *model) clickPin(row int) bool {
	pins := m.pinned()
	if row < 0 || row >= len(pins) {
		return false
	}
	top := m.viewport.YOffset()
	// The name of the file goes to the top of the page.
	if pins[row].name != "" {
		m.viewport.SetYOffset(0)
		m.followViewport(top)
		return true
	}
	// The line above the heading stays in view, as when the reader goes
	// to a heading with the outline.
	m.viewport.SetYOffset(max(0, pins[row].line-1))
	m.followViewport(top)
	return true
}

// togglePins turns pinned headings on or off.
func (m *model) togglePins() tea.Cmd {
	m.cfg.PinHeadings = !m.cfg.PinHeadings
	message := "headings are not pinned"
	if m.cfg.PinHeadings {
		message = "headings are pinned"
	}
	return m.showStatusMessage(statusMessage{message, false})
}
