package tui

import (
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
	line  int // the first line of the page that shows the heading
	last  int // the last line that shows it, after line for big letters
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
		p := pin{level: h.Level, line: headingLine(page, h)}
		p.last = p.line
		if big, ok := page.BigHeadingAt(p.line); ok {
			p.last = big.Last
		}
		pins = append(pins, p)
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
// the next section takes their place when it reaches them. A heading in
// big letters pins when all its lines are gone, and the headings before
// it go when its first line reaches them.
func (m model) pinned() []pin {
	if !m.cfg.PinHeadings || len(m.pins) == 0 {
		return nil
	}
	limit := min(maxPinned, m.viewport.Height()/3)
	top := m.viewport.YOffset()
	var stack []pin
	for _, p := range m.pins {
		// A heading that is in view below the pinned headings ends the
		// search: the headings after it are further down. The line above
		// a heading counts too, so that a heading that the reader goes
		// to does not show below the heading of the section before it.
		if p.line-1-top >= min(len(stack), limit) {
			break
		}
		// It ends the sections of its level and of the levels below.
		n := len(stack)
		for n > 0 && stack[n-1].level >= p.level {
			n--
		}
		stack = stack[:n]
		if p.last-top >= min(len(stack), limit) {
			break
		}
		stack = append(stack, p)
	}
	// With too many, the headings nearest to the text stay.
	if len(stack) > limit {
		stack = stack[len(stack)-limit:]
	}
	return stack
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
		if i >= len(rows) || p.line >= len(m.page.Lines) {
			break
		}
		text := m.page.Lines[p.line]
		if big, ok := m.page.BigHeadingAt(p.line); ok {
			// Big letters do not fit in one row.
			text = big.Line
		}
		rows[i] = m.renderer.Band(margin+text, m.width, m.styles.pager.Pinned)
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
