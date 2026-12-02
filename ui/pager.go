package ui

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio/render"
	"github.com/charmbracelet/x/ansi"
)

const (
	statusBarHeight = 1
	helpColumnGap   = 4 // the space between the columns of the help
)

// helpColumns lists the keys of the pager and what they do, in the columns
// of the help.
var helpColumns = [][][2]string{
	{
		{"k/↑", "up"},
		{"j/↓", "down"},
		{"b/pgup", "page up"},
		{"f/pgdn", "page down"},
		{"u/d", "half page up/down"},
		{"g/home", "top"},
		{"G/end", "bottom"},
	},
	{
		{"/", "search"},
		{"n", "next match"},
		{"N", "previous match"},
		{"esc", "clear search"},
		{"?", "toggle help"},
	},
	{
		{"e", "edit the file"},
		{"c", "copy the markdown"},
		{"r", "reload"},
		{"t", "switch theme"},
		{"q", "quit"},
	},
}

// updateBrowse handles a key press while the page is read.
func (m model) updateBrowse(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg.String() {
	case "q", keyCtrlC:
		return m, tea.Quit

	case keyEsc:
		if m.showHelp {
			m.toggleHelp()
		} else {
			m.find("")
		}

	case "home", "g":
		top := m.viewport.YOffset()
		m.viewport.GotoTop()
		m.followViewport(top)

	case "end", "G":
		m.gotoBottom()

	case "/":
		cmd = m.startSearch()

	case "n":
		m.nextMatch()

	case "N":
		m.previousMatch()

	case "e":
		if m.cfg.Path == "" {
			cmd = m.showStatusMessage(statusMessage{"stdin cannot be edited", true})
		} else {
			// Open the file at the line that is at the top of the screen.
			cmd = openEditor(m.cfg.Path, m.page.SourceLine(m.viewport.YOffset()))
		}

	case "c":
		cmd = tea.Batch(
			tea.SetClipboard(string(m.content)),
			m.showStatusMessage(statusMessage{"copied markdown", false}),
		)

	case "r":
		cmd = m.reload()

	case "t":
		if m.cfg.Theme == "dark" {
			m.cfg.Theme = "light"
		} else {
			m.cfg.Theme = "dark"
		}
		m.setStyles()
		cmd = m.renderPage()

	case "?":
		m.toggleHelp()

	default:
		top := m.viewport.YOffset()
		m.viewport, cmd = m.viewport.Update(msg)
		m.followViewport(top)
	}

	return m, cmd
}

// updateSearch handles a key press while a search is typed.
func (m model) updateSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit

	case keyEsc:
		// Give up the search, and go back to where it started.
		m.state = stateBrowse
		m.search.Blur()
		m.find("")
		m.viewport.SetYOffset(m.origin)
		return m, nil

	case keyEnter:
		m.state = stateBrowse
		m.search.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.findQuery()
	return m, cmd
}

// setSize lays the pager out for a screen of the size. The text column is in
// the middle of the screen. If it changes width, the page is set again.
func (m *model) setSize(width, height int) tea.Cmd {
	m.width, m.height = width, height
	m.viewport.SetWidth(width)
	m.setViewportHeight()

	var cmd tea.Cmd
	if m.page.Width != m.measure() {
		cmd = m.renderPage()
	}

	m.viewport.Style = lipgloss.NewStyle().PaddingLeft(m.margin())
	m.search.SetWidth(m.page.Width - ansi.StringWidth(m.search.Prompt) - 1)
	return cmd
}

// setViewportHeight gives the viewport the height of the screen, except for
// the status bar and the help.
func (m *model) setViewportHeight() {
	height := m.height - statusBarHeight
	if m.showHelp {
		height -= lipgloss.Height(m.helpView())
	}
	m.viewport.SetHeight(max(0, height))
}

// measure returns the width of the text column on the screen.
func (m model) measure() int {
	return render.Measure(m.width, m.cfg.MaxWidth)
}

// margin returns the space on the left of the text column.
func (m model) margin() int {
	return render.Margin(m.width, m.page.Width)
}

// setStyles styles the pager in the colors of the theme.
func (m *model) setStyles() {
	m.styles = newStyles(render.Themes[m.cfg.Theme])
	m.viewport.HighlightStyle = m.styles.match
	m.viewport.SelectedHighlightStyle = m.styles.selected
	m.search.SetStyles(m.styles.search)
}

// renderPage sets the document as a page for the width of the screen. The
// part of the document that is in view stays in view.
func (m *model) renderPage() tea.Cmd {
	// Note the line of the source at the top of the view, and how far into
	// the lines that show it the view starts.
	top := m.viewport.YOffset()
	line := m.page.SourceLine(top)
	offset := top - m.page.LineOf(line)

	page, err := render.Render(m.content, render.Options{
		Title:   m.cfg.Title(),
		Width:   m.measure(),
		Palette: render.Themes[m.cfg.Theme],
	})
	log.Info("page rendered", "width", page.Width, "lines", len(page.Lines), "state", m.state)
	m.page = page
	m.viewport.SetContentLines(page.Lines)
	m.viewport.SetYOffset(page.LineOf(line) + offset)

	// New content clears the highlights, so find the matches again.
	top = m.viewport.YOffset()
	m.find(m.query)
	m.viewport.SetYOffset(top)

	if err != nil {
		log.Error("unable to render markdown", "error", err)
		return m.showStatusMessage(statusMessage{"unable to render part of the document", true})
	}
	return nil
}

// reload reads the file again and shows what it says now.
func (m *model) reload() tea.Cmd {
	if m.cfg.Path == "" {
		return nil
	}

	content, err := os.ReadFile(m.cfg.Path)
	if err != nil {
		log.Error("unable to read file", "path", m.cfg.Path, "error", err)
		return m.showStatusMessage(statusMessage{"unable to read the file", true})
	}
	m.content = content
	return m.renderPage()
}

// toggleHelp shows or hides the help below the page.
func (m *model) toggleHelp() {
	m.showHelp = !m.showHelp
	m.setViewportHeight()
	if m.viewport.PastBottom() {
		m.gotoBottom()
	}
}

// gotoBottom scrolls to the bottom of the page.
func (m *model) gotoBottom() {
	m.viewport.GotoBottom()
	// The viewport selects the first match in view again, even when the
	// view was at the bottom already.
	m.current = nearestMatch(m.matches, m.viewport.YOffset())
}

// SEARCH

// startSearch opens the search bar.
func (m *model) startSearch() tea.Cmd {
	m.state = stateSearch
	m.origin = m.viewport.YOffset()
	m.search.Reset()
	m.find("")
	return m.search.Focus()
}

// findQuery searches the page as the query is typed: when the text in the
// search bar changes, it searches again from where the search started.
func (m *model) findQuery() {
	if m.search.Value() == m.query {
		return
	}
	m.viewport.SetYOffset(m.origin)
	m.find(m.search.Value())
}

// find searches the page for the query, highlights the matches, and selects
// the first match in view or after it. If that match is out of view, the
// page scrolls to it.
func (m *model) find(query string) {
	m.query = query
	m.matches = nil
	m.current = -1
	m.viewport.ClearHighlights()
	if query == "" {
		return
	}

	m.matches = search(m.page.Lines, pattern(query))
	if len(m.matches) == 0 {
		return
	}
	top := m.viewport.YOffset()
	m.current = nearestMatch(m.matches, top)
	m.viewport.SetHighlights(highlights(m.matches))
	m.showMatch(top)
}

// nextMatch selects the next match, after the last one the first.
func (m *model) nextMatch() {
	if len(m.matches) == 0 {
		return
	}
	top := m.viewport.YOffset()
	m.current = (m.current + 1) % len(m.matches)
	m.viewport.HighlightNext()
	m.showMatch(top)
}

// previousMatch selects the previous match, before the first one the last.
func (m *model) previousMatch() {
	if len(m.matches) == 0 {
		return
	}
	top := m.viewport.YOffset()
	m.current = (m.current - 1 + len(m.matches)) % len(m.matches)
	m.viewport.HighlightPrevious()
	m.showMatch(top)
}

// followViewport selects the match that the viewport selects when it has
// scrolled from top: the first match in view, or after it. When it did not
// move, the selection stays.
func (m *model) followViewport(top int) {
	if m.viewport.YOffset() != top {
		m.current = nearestMatch(m.matches, m.viewport.YOffset())
	}
}

// showMatch places the selected match a third of the way down the screen,
// if the viewport scrolled from top to bring it into view. The viewport puts
// it at the top, without the text that leads up to it.
func (m *model) showMatch(top int) {
	if m.current < 0 || m.viewport.YOffset() == top {
		return
	}
	m.viewport.SetYOffset(m.matches[m.current].line - m.viewport.Height()/3)
}

// VIEW

// statusBarView returns the status bar, in the text column: the search bar,
// or a message on the left and how far down the page the view is on the
// right.
func (m model) statusBarView() string {
	margin := strings.Repeat(" ", m.margin())
	if m.state == stateSearch {
		return margin + m.search.View()
	}

	var left string
	switch {
	case m.statusMessage.message != "" && m.statusMessage.isError:
		left = m.styles.error.Render(m.statusMessage.message)
	case m.statusMessage.message != "":
		left = m.styles.status.Render(m.statusMessage.message)
	case m.query != "":
		left = m.styles.status.Render(m.searchSummary())
	}

	right := m.styles.position.Render(fmt.Sprintf("%3.f%%", m.viewport.ScrollPercent()*100))
	gap := max(1, m.page.Width-ansi.StringWidth(left)-ansi.StringWidth(right))
	return margin + left + strings.Repeat(" ", gap) + right
}

// searchSummary returns the query and where the selected match is among the
// matches, for example "/word  2 of 7".
func (m model) searchSummary() string {
	switch {
	case len(m.matches) == 0:
		return fmt.Sprintf("/%s  no matches", m.query)
	case m.current < 0:
		return fmt.Sprintf("/%s  %d matches", m.query, len(m.matches))
	default:
		return fmt.Sprintf("/%s  %d of %d", m.query, m.current+1, len(m.matches))
	}
}

// helpView returns the help: the keys of the pager in columns, in the text
// column, with a blank line above and below.
func (m model) helpView() string {
	columns := make([]string, 0, 2*len(helpColumns))
	for i, entries := range helpColumns {
		if i > 0 {
			columns = append(columns, strings.Repeat(" ", helpColumnGap))
		}
		columns = append(columns, m.helpColumnView(entries))
	}
	help := lipgloss.JoinHorizontal(lipgloss.Top, columns...)

	margin := strings.Repeat(" ", m.margin())
	lines := strings.Split(help, "\n")
	for i, line := range lines {
		lines[i] = margin + ansi.Truncate(line, m.page.Width, "")
	}
	return "\n" + strings.Join(lines, "\n") + "\n"
}

// helpColumnView returns a column of the help: keys, and what they do.
func (m model) helpColumnView(entries [][2]string) string {
	var keyWidth int
	for _, entry := range entries {
		keyWidth = max(keyWidth, ansi.StringWidth(entry[0]))
	}

	lines := make([]string, len(entries))
	for i, entry := range entries {
		key := m.styles.helpKey.Width(keyWidth + 2).Render(entry[0])
		lines[i] = key + m.styles.helpText.Render(entry[1])
	}
	return strings.Join(lines, "\n")
}
