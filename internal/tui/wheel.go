package tui

import (
	"math"
	"os"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The pager scrolls as the full screen mode of pi does (pi-tui,
// wheel-scroll.js and tui-alt-screen.js).

const (
	// burstGap is the longest time between events that belong to one
	// notch of the wheel (Ghostty sends them about 4 ms apart), or that
	// come from a source of high resolution. They move one line each, and
	// do not speed up the scroll.
	burstGap = 5 * time.Millisecond
	// gestureGap is the longest pause in one movement of the wheel.
	gestureGap = 200 * time.Millisecond
	// referenceGap is the average time between events that moves one line
	// for each event. Faster events move more lines.
	referenceGap = 100 * time.Millisecond
	// maxWheelLines is the most lines that one event moves.
	maxWheelLines = 6
	// altWheelFactor multiplies the lines of a wheel event with alt held.
	altWheelFactor = 5
	// pageOverlap is the number of lines of the last page that stay on
	// the screen after a page down, and of the next page after a page up.
	pageOverlap = 4
)

// A wheelScroll turns the events of the mouse wheel into a number of lines.
//
// A local terminal on macOS gets the movements of the wheel and of the
// trackpad with the speed-up of the system done, and sends one event for
// each line, so each event moves one line. Other terminals, and sessions
// over ssh, send one event for each notch of the wheel. There, the number
// of lines follows the speed of the events: a notch alone moves one line,
// and a fast spin moves up to six lines for each event. For example,
// notches 100 ms apart move 1 line each, 50 ms apart move 2, and 20 ms
// apart move 5.
type wheelScroll struct {
	lines      int  // the lines of each event, or 0 to follow the speed
	accelerate bool // the terminal does not speed up the wheel itself

	last       time.Time
	direction  int
	averageGap time.Duration // 0 when the movement starts
	carry      float64       // the part of a line that the last event did not move
}

// newWheelScroll returns a wheelScroll. With lines 0, the number of lines
// follows the speed of the wheel.
func newWheelScroll(lines int) wheelScroll {
	return wheelScroll{lines: lines, accelerate: !terminalAcceleratesWheel()}
}

// terminalAcceleratesWheel reports whether the terminal sends the wheel
// with the speed-up of the system done: a local terminal on macOS.
func terminalAcceleratesWheel() bool {
	return runtime.GOOS == "darwin" &&
		os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_CLIENT") == "" && os.Getenv("SSH_TTY") == ""
}

// next returns the number of lines, more than 0, for an event of the wheel
// in the direction, -1 or 1, at the time.
func (w *wheelScroll) next(direction int, now time.Time) int {
	if w.lines > 0 {
		return w.lines
	}
	if !w.accelerate {
		return 1
	}
	gap := now.Sub(w.last)
	sameGesture := direction == w.direction && !w.last.IsZero() && gap <= gestureGap
	w.last = now
	w.direction = direction
	if !sameGesture {
		w.averageGap = 0
		w.carry = 0
		return 1
	}
	if gap < burstGap {
		return 1
	}
	if w.averageGap == 0 {
		w.averageGap = gap
	} else {
		w.averageGap = (w.averageGap + gap) / 2
	}
	lines := min(maxWheelLines, max(1, float64(referenceGap)/float64(w.averageGap))) + w.carry
	whole := math.Floor(lines)
	w.carry = lines - whole
	return int(whole)
}

// scrollWheel scrolls the page for an event of the wheel. With alt held,
// it scrolls five times as far.
func (m *model) scrollWheel(mouse tea.Mouse) {
	direction := 1
	switch mouse.Button {
	case tea.MouseWheelUp:
		direction = -1
	case tea.MouseWheelDown:
	default:
		return
	}
	lines := m.wheel.next(direction, time.Now())
	if mouse.Mod.Contains(tea.ModAlt) {
		lines *= altWheelFactor
	}
	m.scrollBy(direction * lines)
}

// scrollBy scrolls the page by the number of lines: down for more than 0,
// and up for less than 0.
func (m *model) scrollBy(lines int) {
	top := m.viewport.YOffset()
	if lines < 0 {
		m.viewport.ScrollUp(-lines)
	} else {
		m.viewport.ScrollDown(lines)
	}
	m.followViewport(top)
}

// pageLines returns the lines of a page down: the height of the page, less
// the lines that stay on the screen.
func (m model) pageLines() int {
	return max(1, m.viewport.Height()-pageOverlap)
}

// halfPageLines returns the lines of a half page down.
func (m model) halfPageLines() int {
	return max(1, m.viewport.Height()/2)
}
