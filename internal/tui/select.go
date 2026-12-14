package tui

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// The pager takes the mouse, to scroll with the wheel. Then the terminal
// cannot select text, so the pager selects it. The rules are the rules of
// the full screen mode of pi (pi-tui, tui-alt-screen.js):
//
//   - A click selects nothing. A drag selects the text from the cell where
//     the button went down to the cell under the mouse, both included.
//   - A double click selects a word, and a triple click selects a line. A
//     drag after them adds whole words or whole lines.
//   - At the top row and the bottom row of the page, a drag scrolls the
//     page.
//   - When the button comes up, the text is copied.
//   - A click on a link opens it.

const (
	doubleClickInterval = 500 * time.Millisecond // the longest time between the clicks of a double click
	autoScrollInterval  = 50 * time.Millisecond  // how often a drag at the edge scrolls one line
	copyMessageDuration = time.Second            // how long "copied" shows
	copyErrorDuration   = 5 * time.Second        // how long an error of the clipboard shows
	maxOSC52Length      = 100_000                // the longest text in base64 that the terminal gets

	goosLinux = "linux"
)

// wordJoiners are the characters that join words for a double click. They
// are the "characters considered part of a word" of iTerm2, so a double
// click selects a path or an address.
const wordJoiners = "/-+\\~_."

// A granularity is the unit that a drag adds to a selection.
type granularity int

const (
	byCharacter granularity = iota
	byWord
	byLine
)

// A point is a cell of the page: a line of the page, and a column of the
// text column. A boundary point is the edge after the cell before it, not
// a cell.
type point struct {
	line, col int
	boundary  bool
}

// same reports whether the points are on the same cell.
func (p point) same(q point) bool {
	return p.line == q.line && p.col == q.col
}

// before reports whether the point comes before the point q.
func (p point) before(q point) bool {
	return p.line < q.line || (p.line == q.line && p.col < q.col)
}

// A cellRange is the text between two points.
type cellRange struct{ start, end point }

// A click is the last click, to find double and triple clicks.
type click struct {
	at                 time.Time
	count              int
	line               int
	wordStart, wordEnd int
}

// A selection is the text that is selected with the mouse, and the state
// of the mouse while it selects.
type selection struct {
	anchor, focus point       // the ends of the selection
	set           bool        // anchor and focus are set
	unit          granularity // what a drag adds
	initial       cellRange   // the word or the line of a double or triple click
	pressed       bool        // the button is down
	dragged       bool        // the mouse moved while the button was down
	pressedURL    string      // the link under the mouse when the button went down
	lastClick     *click      // the last click, if it can start a double click

	scrollDir int // the direction of the scroll at an edge: -1, 0, or 1
	scrollX   int // where the mouse is, during the scroll
	scrollY   int
	scrolling bool // a tick of the scroll will come
	scrollGen int  // the number of the ticks that are in use
}

// clear drops the selection. It keeps the last click.
func (s *selection) clear() {
	s.stopScroll()
	s.anchor, s.focus, s.set = point{}, point{}, false
	s.unit = byCharacter
	s.initial = cellRange{}
	s.pressed = false
	s.pressedURL = ""
	s.dragged = false
}

// reset drops the selection and the last click, as when the page changes.
func (s *selection) reset() {
	s.clear()
	s.lastClick = nil
}

// stopScroll stops the scroll at an edge.
func (s *selection) stopScroll() {
	s.scrolling = false
	s.scrollDir = 0
}

// bounds returns the first and the last point of the selection, and false
// if no text is selected. A selection that starts and ends at the same
// cell is empty.
func (s selection) bounds() (start, end point, ok bool) {
	if !s.set || s.anchor.same(s.focus) {
		return point{}, point{}, false
	}
	if s.anchor.before(s.focus) {
		return s.anchor, s.focus, true
	}
	return s.focus, s.anchor, true
}

// A selectScrollMsg scrolls the page while a drag is at an edge.
type selectScrollMsg struct{ gen int }

// A copiedMsg tells that a copy is done.
type copiedMsg struct {
	text    string
	message string // what the status bar shows
	osc52   bool   // the terminal must get the text too
	err     error
}

// pointAt returns the cell of the page at the cell of the screen. A cell
// outside the page moves to the nearest cell of the page. The rows of the
// pinned headings hide the page, so a cell on them moves to the row below
// them.
func (m model) pointAt(x, y int) point {
	row := min(max(y, len(m.pinned())), max(m.viewport.Height()-1, 0))
	line := min(max(m.viewport.YOffset()+row, 0), max(len(m.page.Lines)-1, 0))
	col := min(max(x-m.margin(), 0), max(m.page.Width-1, 0))
	return point{line: line, col: col}
}

// lineAt returns the line of the page, with its styles.
func (m model) lineAt(line int) string {
	if line < 0 || line >= len(m.page.Lines) {
		return ""
	}
	return m.page.Lines[line]
}

// A segment is a word, a space, or a mark of a line, and its columns.
type segment struct {
	start, end int
	selectable bool // a word, or a character that joins words
	joiner     bool
}

// wordAt returns the word at the point, for a double click: the word,
// together with the words that the joiners join to it. It returns false
// if the point is after the end of the line.
func (m model) wordAt(p point) (cellRange, bool) {
	var segments []segment
	rest, state, col := ansi.Strip(m.lineAt(p.line)), -1, 0
	for rest != "" {
		var word string
		word, rest, state = uniseg.FirstWordInString(rest, state)
		end := col + ansi.StringWidth(word)
		joiner := len(word) == 1 && strings.Contains(wordJoiners, word)
		segments = append(segments, segment{start: col, end: end, selectable: wordLike(word) || joiner, joiner: joiner})
		col = end
	}

	clicked := -1
	for i, s := range segments {
		if p.col >= s.start && p.col < s.end {
			clicked = i
			break
		}
	}
	if clicked < 0 {
		return cellRange{}, false
	}
	canJoin := func(left, right segment) bool {
		return left.selectable && right.selectable && (left.joiner || right.joiner)
	}
	first, last := clicked, clicked
	for first > 0 && canJoin(segments[first-1], segments[first]) {
		first--
	}
	for last < len(segments)-1 && canJoin(segments[last], segments[last+1]) {
		last++
	}
	return cellRange{
		start: point{line: p.line, col: segments[first].start},
		end:   point{line: p.line, col: segments[last].end, boundary: true},
	}, true
}

// wordLike reports whether a segment of a line is a word: it has a letter
// or a number.
func wordLike(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) >= 0
}

// wholeLine returns the line at the point, for a triple click.
func (m model) wholeLine(p point) cellRange {
	return cellRange{
		start: point{line: p.line},
		end:   point{line: p.line, col: ansi.StringWidth(m.lineAt(p.line)), boundary: true},
	}
}

// updateFocus moves the end of the selection to the point. After a double
// or a triple click, the selection grows by whole words or whole lines,
// and it always holds the first word or line.
func (m *model) updateFocus(p point) {
	if m.sel.unit == byCharacter {
		m.sel.focus = p
		return
	}
	r := m.wholeLine(p)
	if m.sel.unit == byWord {
		var ok bool
		if r, ok = m.wordAt(p); !ok {
			return
		}
	}
	if r.start.before(m.sel.initial.start) {
		m.sel.anchor, m.sel.focus = m.sel.initial.end, r.start
	} else {
		m.sel.anchor, m.sel.focus = m.sel.initial.start, r.end
	}
}

// clickCount returns 1 for a click, 2 for a double click, and 3 for a
// triple click. The clicks of a double click are on the same word. After
// a triple click, the count starts again.
func (m *model) clickCount(p point, word cellRange, onWord bool) int {
	now := time.Now()
	count := 1
	if last := m.sel.lastClick; onWord && last != nil &&
		now.Sub(last.at) <= doubleClickInterval &&
		last.line == p.line && last.wordStart == word.start.col && last.wordEnd == word.end.col {
		count = last.count%3 + 1
	}
	m.sel.lastClick = nil
	if onWord {
		m.sel.lastClick = &click{at: now, count: count, line: p.line, wordStart: word.start.col, wordEnd: word.end.col}
	}
	return count
}

// mouseDown starts a selection at the cell under the mouse. A double click
// selects the word, and a triple click selects the line.
func (m *model) mouseDown(mouse tea.Mouse) {
	if mouse.Button != tea.MouseLeft {
		return
	}
	m.sel.clear()
	if mouse.Y >= m.viewport.Height() || len(m.page.Lines) == 0 {
		return
	}
	// A click on a pinned heading goes to the heading.
	if m.clickPin(mouse.Y) {
		return
	}
	m.sel.pressed = true

	anchor := m.pointAt(mouse.X, mouse.Y)
	word, onWord := m.wordAt(anchor)
	r, unit := cellRange{start: anchor, end: anchor}, byCharacter
	switch m.clickCount(anchor, word, onWord) {
	case 2:
		r, unit = word, byWord
	case 3:
		r, unit = m.wholeLine(anchor), byLine
	}
	m.sel.unit = unit
	m.sel.initial = r
	m.sel.anchor, m.sel.focus, m.sel.set = r.start, r.end, true
	if unit == byCharacter {
		m.sel.pressedURL = linkAt(m.lineAt(anchor.line), mouse.X-m.margin())
	}
}

// mouseDrag moves the end of the selection to the cell under the mouse. At
// the top row and the bottom row of the page, the page scrolls.
func (m *model) mouseDrag(mouse tea.Mouse) tea.Cmd {
	if !m.sel.pressed || !m.sel.set {
		return nil
	}
	m.sel.dragged = true
	m.sel.lastClick = nil
	m.sel.pressedURL = ""
	m.updateFocus(m.pointAt(mouse.X, mouse.Y))
	return m.updateAutoScroll(mouse)
}

// updateAutoScroll starts the scroll when the mouse is at the top row or
// the bottom row of the page, and stops it when it is not. The top row is
// the row below the pinned headings.
func (m *model) updateAutoScroll(mouse tea.Mouse) tea.Cmd {
	m.sel.scrollX, m.sel.scrollY = mouse.X, mouse.Y
	switch {
	case mouse.Y <= len(m.pinned()):
		m.sel.scrollDir = -1
	case mouse.Y >= m.viewport.Height()-1:
		m.sel.scrollDir = 1
	default:
		m.sel.stopScroll()
		return nil
	}
	if m.sel.scrolling {
		return nil
	}
	m.sel.scrolling = true
	m.sel.scrollGen++
	return m.scrollTick()
}

// scrollTick returns the command that scrolls one line after a time.
func (m *model) scrollTick() tea.Cmd {
	gen := m.sel.scrollGen
	return tea.Tick(autoScrollInterval, func(time.Time) tea.Msg { return selectScrollMsg{gen} })
}

// autoScroll scrolls the page one line while a drag is at an edge, and
// moves the end of the selection with it. It stops at the ends of the
// page.
func (m *model) autoScroll(msg selectScrollMsg) tea.Cmd {
	if msg.gen != m.sel.scrollGen || !m.sel.scrolling || m.sel.scrollDir == 0 || !m.sel.set {
		m.sel.scrolling = false
		return nil
	}
	top := m.viewport.YOffset()
	if m.sel.scrollDir < 0 {
		m.viewport.ScrollUp(1)
	} else {
		m.viewport.ScrollDown(1)
	}
	if m.viewport.YOffset() == top {
		m.sel.stopScroll()
		return nil
	}
	m.followViewport(top)
	m.updateFocus(m.pointAt(m.sel.scrollX, m.sel.scrollY))
	return m.scrollTick()
}

// mouseUp ends the selection and copies its text. A click on a link opens
// the link.
func (m *model) mouseUp(mouse tea.Mouse) tea.Cmd {
	if !m.sel.pressed {
		return nil
	}
	m.sel.pressed = false
	m.sel.stopScroll()
	if !m.sel.set {
		return nil
	}
	p := m.pointAt(mouse.X, mouse.Y)
	m.updateFocus(p)
	isClick := !m.sel.dragged && m.sel.anchor.same(p)
	url := m.sel.pressedURL
	m.sel.pressedURL = ""
	if isClick && url != "" {
		m.sel.anchor, m.sel.focus, m.sel.set = point{}, point{}, false
		return openLink(url)
	}
	return m.copySelection()
}

// blur drops a selection that is not done when the terminal loses the
// focus: the release of the button goes to another window.
func (m *model) blur() {
	pressed := m.sel.pressed
	m.sel.pressed = false
	m.sel.stopScroll()
	m.sel.pressedURL = ""
	m.sel.dragged = false
	if pressed {
		m.sel.anchor, m.sel.focus, m.sel.set = point{}, point{}, false
		m.sel.unit = byCharacter
		m.sel.initial = cellRange{}
	}
	m.sel.lastClick = nil
}

// columns returns the columns of the line that the selection holds, the
// end not included. The ends of the selection take the whole character,
// such as both cells of a wide character.
func columns(line string, lineNo int, start, end point) (from, to int) {
	width := ansi.StringWidth(line)
	from, to = 0, width
	if lineNo == start.line {
		from = min(start.col, width)
		if s, _, ok := cellOf(line, start.col); ok {
			from = s
		}
	}
	if lineNo == end.line {
		switch {
		case end.boundary:
			to = min(end.col, width)
		default:
			to = min(end.col+1, width)
			if _, e, ok := cellOf(line, end.col); ok {
				to = e
			}
		}
	}
	return from, to
}

// cellOf returns the columns of the character at the column of the line,
// and false if the line is shorter.
func cellOf(line string, col int) (start, end int, ok bool) {
	text, state, at := ansi.Strip(line), -1, 0
	for text != "" {
		var cluster string
		cluster, text, _, state = uniseg.FirstGraphemeClusterInString(text, state)
		width := ansi.StringWidth(cluster)
		if col >= at && col < at+width {
			return at, at + width, true
		}
		at += width
	}
	return 0, 0, false
}

// selectedText returns the text of the selection, as the page shows it,
// without styles and without the spaces at the ends of lines.
func (m model) selectedText() string {
	start, end, ok := m.sel.bounds()
	if !ok {
		return ""
	}
	lines := make([]string, 0, end.line-start.line+1)
	for i := start.line; i <= end.line; i++ {
		// Big letters copy as the words of the heading, once.
		if big, ok := m.page.BigHeadingAt(i); ok {
			if i == big.First || i == start.line {
				lines = append(lines, big.Text)
			}
			continue
		}
		line := m.lineAt(i)
		from, to := columns(line, i, start, end)
		lines = append(lines, strings.TrimRightFunc(ansi.Strip(ansi.Cut(line, from, max(from, to))), unicode.IsSpace))
	}
	return strings.Join(lines, "\n")
}

// paintSelection shows the selection on the rows of the viewport, in
// reverse video, so the text keeps its colors.
func (m model) paintSelection(rows []string) {
	start, end, ok := m.sel.bounds()
	if !ok {
		return
	}
	margin := m.margin()
	for r, row := range rows {
		line := m.viewport.YOffset() + r
		if line < start.line || line > end.line || line >= len(m.page.Lines) {
			continue
		}
		from, to := columns(m.page.Lines[line], line, start, end)
		width := ansi.StringWidth(row)
		from, to = min(margin+from, width), min(margin+to, width)
		if from >= to {
			continue
		}
		rows[r] = ansi.Cut(row, 0, from) + reverse(ansi.Cut(row, from, to)) + ansi.Cut(row, to, width)
	}
}

// reverse shows the text in reverse video. It turns reverse video on
// again after each change of style in the text, which can turn it off.
func reverse(text string) string {
	var b strings.Builder
	b.WriteString(ansi.SGR(ansi.AttrReverse))
	state := byte(0)
	for text != "" {
		seq, _, n, newState := ansi.DecodeSequence(text, state, nil)
		b.WriteString(seq)
		if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
			b.WriteString(ansi.SGR(ansi.AttrReverse))
		}
		text, state = text[n:], newState
	}
	b.WriteString(ansi.SGR(ansi.AttrNoReverse))
	return b.String()
}

// linkAt returns the address of the hyperlink at the column of the line,
// or "" if the column is not on a hyperlink.
func linkAt(line string, col int) string {
	var url string
	state, at := byte(0), 0
	for line != "" {
		seq, width, n, newState := ansi.DecodeSequence(line, state, nil)
		line, state = line[n:], newState
		if strings.HasPrefix(seq, "\x1b]8;") {
			body := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b]8;"), "\a"), "\x1b\\")
			_, url, _ = strings.Cut(body, ";")
			continue
		}
		if width > 0 {
			if col >= at && col < at+width {
				return url
			}
			at += width
		}
	}
	return ""
}

// openLink returns a command that opens the address in the browser. Only
// web and mail addresses open: a document can link to a program.
func openLink(url string) tea.Cmd {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "mailto:") {
		return nil
	}
	return func() tea.Msg {
		if err := browse(url); err != nil {
			log.Debug("unable to open the link", "url", url, "error", err)
		}
		return nil
	}
}

// browse opens the address in the browser of the system. It never uses a
// shell, which would read the marks in the address.
var browse = func(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	cmd := exec.Command(name, args...) // the address is an argument, not a command
	cmd.Dir = "/"
	if err := cmd.Start(); err != nil {
		return err //nolint:wrapcheck // the caller adds the context
	}
	go cmd.Wait() //nolint:errcheck // the browser opens on its own
	return nil
}

// copySelection copies the text of the selection.
func (m *model) copySelection() tea.Cmd {
	text := m.selectedText()
	if text == "" {
		return nil
	}
	return copyText(text, "copied")
}

// copyText returns a command that copies the text to the clipboard, and
// then shows the message. It uses the clipboard of the system first. Over
// ssh, and on a system without a display, it asks the terminal to copy
// the text too (OSC 52), because the terminal is the clipboard of the
// user there.
func copyText(text, message string) tea.Cmd {
	return func() tea.Msg {
		copied := false
		if err := writeClipboard(text); err == nil {
			copied = true
		} else {
			log.Debug("unable to use the clipboard of the system", "error", err)
		}

		osc52 := false
		headless := runtime.GOOS == goosLinux && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("TERMUX_VERSION") == ""
		if remoteSession() || (!copied && headless) {
			if base64.StdEncoding.EncodedLen(len(text)) > maxOSC52Length {
				if !copied {
					return copiedMsg{err: errors.New("the text is too long for the clipboard of the terminal")}
				}
			} else {
				osc52, copied = true, true
			}
		}
		if !copied {
			return copiedMsg{err: clipboardError()}
		}
		return copiedMsg{text: text, message: message, osc52: osc52}
	}
}

// writeClipboard writes the text to the clipboard of the system.
var writeClipboard = clipboard.WriteAll

// remoteSession reports whether folio runs over ssh or mosh, or whether
// FOLIO_CLIPBOARD_OSC52 asks for the clipboard of the terminal.
func remoteSession() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" ||
		os.Getenv("MOSH_CONNECTION") != "" || os.Getenv("FOLIO_CLIPBOARD_OSC52") == "1"
}

// clipboardError tells what to install to copy text.
func clipboardError() error {
	switch {
	case os.Getenv("TERMUX_VERSION") != "":
		return errors.New("install the Termux:API app and the termux-api package")
	case runtime.GOOS == goosLinux && os.Getenv("WAYLAND_DISPLAY") != "":
		return errors.New("install wl-clipboard")
	case runtime.GOOS == goosLinux && os.Getenv("DISPLAY") != "":
		return errors.New("install xclip or xsel")
	}
	return errors.New("no clipboard")
}

// copied shows that a copy is done, or why it failed. When the terminal
// must get the text too, it sends the text to the terminal.
func (m *model) copied(msg copiedMsg) tea.Cmd {
	if msg.err != nil {
		return m.showStatusFor(statusMessage{"unable to copy: " + msg.err.Error(), true}, copyErrorDuration)
	}
	cmd := m.showStatusFor(statusMessage{msg.message, false}, copyMessageDuration)
	if msg.osc52 {
		return tea.Batch(tea.SetClipboard(msg.text), cmd)
	}
	return cmd
}
