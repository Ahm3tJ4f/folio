package tui

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/charmbracelet/x/ansi"
)

const (
	statusBarHeight = 1
	helpColumnGap   = 4 // the space between the columns of the help
	searchPrompt    = "/"
	pickerPrompt    = "› "
)

// helpColumns lists the keys of the pager and what they do, in the columns
// of the help.
var helpColumns = [][][2]string{
	{
		{"k/↑", keyUp},
		{"j/↓", keyDown},
		{"b/pgup", "page up"},
		{"f/pgdn", "page down"},
		{"u/d", "half page up/down"},
		{"g/home", "top"},
		{"G/end", "bottom"},
	},
	{
		{"/", "search"},
		{"n/N", "next/prev match"},
		{"o", "outline"},
		{"[/]", "prev/next heading"},
		{"p", "pin headings"},
		{"t", "dark/light theme"},
		{"T", "choose a theme"},
		{"tab", "next document"},
		{"D", "documents"},
		{"esc", "clear"},
	},
	{
		{"e", "edit the file"},
		{"c", "copy the markdown"},
		{"drag", "select and copy"},
		{"2×/3×", "select word/line"},
		{"r", "reload"},
		{"?", "toggle help"},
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
		switch {
		case m.showHelp:
			m.toggleHelp()
		case m.sel.set:
			m.sel.clear()
		default:
			m.find("")
		}

	case "home", "g":
		top := m.viewport.YOffset()
		m.viewport.GotoTop()
		m.followViewport(top)

	case "end", "G":
		m.gotoBottom()

	case keyDown, "j":
		m.scrollBy(1)

	case keyUp, "k":
		m.scrollBy(-1)

	case "pgdown", "space", "f":
		m.scrollBy(m.pageLines())

	case "pgup", "b":
		m.scrollBy(-m.pageLines())

	case "d", "ctrl+d":
		m.scrollBy(m.halfPageLines())

	case "u", "ctrl+u":
		m.scrollBy(-m.halfPageLines())

	case "/":
		cmd = m.startSearch()

	case "n":
		m.nextMatch()

	case "N":
		m.previousMatch()

	case "o":
		cmd = m.openOutline()

	case "]":
		m.gotoHeading(1)

	case "[":
		m.gotoHeading(-1)

	case "p":
		cmd = m.togglePins()

	case "e":
		if e := m.entry(); e == nil || e.path == "" {
			cmd = m.showStatusMessage(statusMessage{"the document has no file to edit", true})
		} else {
			// Open the file at the first line that the reader sees.
			cmd = openEditor(e.path, m.page.SourceLine(m.firstSeen()))
		}

	case "tab":
		cmd = m.cycle(1)

	case "shift+tab":
		cmd = m.cycle(-1)

	case "D":
		cmd = m.openDocs()

	case "x":
		if e := m.entry(); e != nil && e.path == "" && m.cfg.Viewer != "" {
			title := e.title
			cmd = tea.Batch(m.closeEntry(m.cur), m.showStatusMessage(statusMessage{"closed: " + title, false}))
		}

	case "c":
		if _, _, ok := m.sel.bounds(); ok {
			cmd = m.copySelection()
			break
		}
		// Copy what the page shows, which can be a part of the file.
		cmd = copyText(string(m.doc.Source()), "copied markdown")

	case "r":
		cmd = m.reload()

	case "t":
		cmd = m.toggleTheme()

	case "T":
		cmd = m.openThemes()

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
		m.input.Blur()
		m.find("")
		m.viewport.SetYOffset(m.origin)
		return m, nil

	case keyEnter:
		m.state = stateBrowse
		m.input.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.findQuery()
	return m, cmd
}

// updatePicker handles a key press while a list is open.
func (m model) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit

	case keyEsc:
		cmd = m.closePicker(false)

	case keyEnter:
		cmd = m.closePicker(true)

	case keyUp, "ctrl+p", "ctrl+k":
		m.picker.move(-1)
		cmd = m.pickerMoved()

	case keyDown, "ctrl+n", "ctrl+j":
		m.picker.move(1)
		cmd = m.pickerMoved()

	case "pgup":
		m.picker.move(-m.picker.rows)
		cmd = m.pickerMoved()

	case "pgdown":
		m.picker.move(m.picker.rows)
		cmd = m.pickerMoved()

	default:
		var typed tea.Cmd
		m.input, typed = m.input.Update(msg)
		cmd = tea.Batch(typed, m.inputChanged())
	}

	return m, cmd
}

// inputChanged follows the text that the user types: it searches the page
// for it, or filters the list with it.
func (m *model) inputChanged() tea.Cmd {
	switch m.state {
	case stateSearch:
		m.findQuery()
	case stateOutline, stateThemes, stateDocs:
		if m.input.Value() != m.picker.query {
			m.picker.filter(m.input.Value())
			return m.pickerMoved()
		}
	case stateBrowse:
	}
	return nil
}

// LAYOUT

// setSize lays the pager out for a screen of the size. The text column is in
// the middle of the screen. If it changes width, the page is set again.
func (m *model) setSize(width, height int) tea.Cmd {
	m.width, m.height = width, height
	m.viewport.SetWidth(width)
	m.picker.rows = pickerRows(height)
	m.picker.scroll()
	m.setViewportHeight()

	var cmd tea.Cmd
	if m.page.Width != m.measure() {
		cmd = m.renderPage()
	}

	m.viewport.Style = lipgloss.NewStyle().PaddingLeft(m.margin())
	m.setInputWidth()
	return cmd
}

// setInputWidth gives the input the width of the text column, except for
// the room of the count beside it.
func (m *model) setInputWidth() {
	m.input.SetWidth(max(1, m.page.Width-ansi.StringWidth(m.input.Prompt)-10))
}

// setViewportHeight gives the viewport the height of the screen, except for
// the status bar, and the help or the list if one is open.
func (m *model) setViewportHeight() {
	height := m.height - statusBarHeight
	switch {
	case m.picking():
		height -= lipgloss.Height(m.pickerView())
	case m.showHelp:
		height -= lipgloss.Height(m.helpView())
	}
	m.viewport.SetHeight(max(0, height))
}

// measure returns the width of the text column on the screen.
func (m model) measure() int {
	return m.renderer.Measure(m.width, m.cfg.MaxWidth)
}

// margin returns the space on the left of the text column.
func (m model) margin() int {
	return m.renderer.Margin(m.width, m.page.Width)
}

// setStyles styles the pager in the colors of the theme.
func (m *model) setStyles() {
	m.styles = newStyles(m.renderer)
	m.viewport.HighlightStyle = m.styles.match
	m.viewport.SelectedHighlightStyle = m.styles.selected
	m.input.SetStyles(m.styles.input)
}

// THE PAGE

// parse reads the markdown again. It keeps the part of the document that
// the configuration selects.
func (m *model) parse() {
	e := m.entry()
	if e == nil {
		m.doc = m.renderer.Parse([]byte(welcome))
		return
	}
	m.doc = m.renderer.Parse(e.content)
	if m.cfg.Select == nil || !e.part {
		return
	}
	part, err := m.cfg.Select(m.doc)
	if err != nil {
		// The part is gone, for example because its heading has a new
		// name. The whole document is better than nothing.
		log.Error("unable to select the part of the document", "error", err)
		return
	}
	m.doc = part
}

// renderPage sets the document as a page for the width of the screen. The
// part of the document that is in view stays in view.
func (m *model) renderPage() tea.Cmd {
	// Note the line of the source at the top of the view, and how far into
	// the lines that show it the view starts.
	top := m.viewport.YOffset()
	line := m.page.SourceLine(top)
	offset := top - m.page.LineOf(line)
	if m.gotoLine > 0 && m.width > 0 {
		line, offset, m.gotoLine, m.gotoOffset = m.gotoLine, m.gotoOffset, 0, 0
	}
	// A search or a list goes back to where it started when it is given
	// up. Keep that place on the new page too.
	originLine := m.page.SourceLine(m.origin)
	originOffset := m.origin - m.page.LineOf(originLine)

	title := ""
	if e := m.entry(); e != nil {
		title = e.title
	}
	page := &folio.Page{Width: m.measure()}
	renderer, err := m.renderer.With(folio.WithWidth(m.measure()), folio.WithTitle(title))
	if err == nil {
		m.renderer = renderer
		if p, renderErr := renderer.RenderDocument(m.doc); p != nil {
			page, err = p, renderErr
		}
	}
	log.Info("page rendered", "width", page.Width, "lines", len(page.Lines), "state", m.state)
	m.page = page
	m.pins = headingPins(page, m.doc.Outline())
	m.sel.reset() // the cells of the selection are on the old page
	m.viewport.SetContentLines(page.Lines)
	m.viewport.SetYOffset(page.LineOf(line) + offset)
	m.origin = page.LineOf(originLine) + originOffset

	// New content clears the highlights, so find the matches again.
	top = m.viewport.YOffset()
	m.find(m.query)
	m.viewport.SetYOffset(top)

	if err != nil {
		return m.showError("unable to render part of the document", err)
	}
	return nil
}

// reload reads the file of the document again and shows what it says
// now. It is the file that the pager watches, if the reader sees another
// document.
func (m *model) reload() tea.Cmd {
	i := m.cur
	if e := m.entry(); e == nil || e.path == "" {
		i = -1
		for j, d := range m.docs {
			if d.path != "" && d.path == m.cfg.Path {
				i = j
			}
		}
	}
	if i < 0 {
		return nil
	}

	content, err := os.ReadFile(m.docs[i].path)
	if err != nil {
		return m.showError("unable to read the file", err)
	}
	m.docs[i].content = content
	if i != m.cur {
		return nil
	}
	m.parse()
	return m.renderPage()
}

// setTheme sets the page in the theme with the name.
func (m *model) setTheme(name string) tea.Cmd {
	if name == m.theme {
		return nil
	}
	theme, err := m.cfg.loadTheme(name)
	if err == nil {
		var renderer *folio.Renderer
		if renderer, err = m.renderer.With(folio.WithTheme(theme)); err == nil {
			m.renderer, m.theme = renderer, name
			m.setStyles()
			return m.renderPage()
		}
	}
	return m.showError("unable to use the theme "+name, err)
}

// reloadSettings reads the settings again, and sets the page in them. The
// part of the document that is in view stays in view.
func (m *model) reloadSettings() tea.Cmd {
	if m.cfg.Reload == nil {
		return nil
	}
	s, err := m.cfg.Reload()
	if err != nil {
		log.Error("unable to read the settings", "error", err)
		return m.showStatusMessage(statusMessage{err.Error(), true})
	}
	if s.DarkTheme != "" {
		m.cfg.DarkTheme = s.DarkTheme
	}
	if s.LightTheme != "" {
		m.cfg.LightTheme = s.LightTheme
	}
	if s.MaxWidth > 0 {
		m.cfg.MaxWidth = s.MaxWidth
	}
	if s.PinHeadings != m.settingPins {
		m.cfg.PinHeadings, m.settingPins = s.PinHeadings, s.PinHeadings
	}
	name := m.theme
	if s.Theme != "" && s.Theme != m.cfg.Theme {
		name, m.cfg.Theme = s.Theme, s.Theme
	}

	theme, err := m.cfg.loadTheme(name)
	if err != nil {
		log.Error("unable to use the theme", "theme", name, "error", err)
		return m.showStatusMessage(statusMessage{err.Error(), true})
	}
	renderer, err := m.renderer.With(folio.WithTheme(theme))
	if err != nil {
		return m.showError("unable to use the theme "+name, err)
	}
	m.renderer, m.theme = renderer, name
	m.setStyles()
	if m.width == 0 {
		return nil // the page is set when the pager learns the size of the screen
	}
	// A reader at the end of the page stays at the end, though the page
	// gets longer or shorter.
	atBottom := m.viewport.AtBottom()
	render := m.renderPage()
	if atBottom {
		m.gotoBottom()
	}
	return tea.Batch(render, m.setSize(m.width, m.height), m.showStatusMessage(statusMessage{"settings changed", false}))
}

// toggleTheme switches between the dark theme and the light theme.
func (m *model) toggleTheme() tea.Cmd {
	name := m.cfg.DarkTheme
	if m.renderer.Theme().Appearance == folio.Dark {
		name = m.cfg.LightTheme
	}
	if name == "" {
		return nil
	}
	return m.setTheme(name)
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

// gotoHeading scrolls to the next heading after the top of the view, or
// with a negative direction, to the previous one.
func (m *model) gotoHeading(direction int) {
	top := m.viewport.YOffset()
	target := -1
	for _, h := range m.doc.Outline() {
		at := m.headingOffset(h)
		if direction > 0 && at > top {
			target = at
			break
		}
		if direction < 0 && at < top {
			target = at
		}
	}
	if target < 0 {
		return
	}
	m.viewport.SetYOffset(target)
	m.followViewport(top)
}

// headingOffset returns the line of the page to scroll to, to read from
// the heading. The line above the heading stays in view, so the heading
// does not stick to the edge of the screen.
func (m model) headingOffset(h folio.Heading) int {
	return max(0, headingLine(m.page, h)-1)
}

// LISTS

// openOutline opens the list of the headings of the document. The heading
// of the part in view is selected.
func (m *model) openOutline() tea.Cmd {
	m.headings = m.doc.Outline()
	if len(m.headings) == 0 {
		return m.showStatusMessage(statusMessage{"the document has no headings", false})
	}

	highest := m.headings[0].Level
	for _, h := range m.headings {
		highest = min(highest, h.Level)
	}
	top := m.viewport.YOffset()
	items := make([]pickerItem, len(m.headings))
	selected := 0
	for i, h := range m.headings {
		items[i] = pickerItem{label: h.Text, indent: 2 * (h.Level - highest)}
		if m.headingOffset(h) <= top {
			selected = i
		}
	}
	return m.openPicker(stateOutline, items, selected, "go to a heading")
}

// openThemes opens the list of the themes. The theme in use is selected.
// The page shows the selected theme.
func (m *model) openThemes() tea.Cmd {
	m.themes = folio.Themes()
	m.themeBefore = m.theme
	items := make([]pickerItem, len(m.themes))
	selected := 0
	for i, info := range m.themes {
		items[i] = pickerItem{label: info.Name, detail: info.Appearance}
		if info.ID == folio.ThemeID(m.theme) {
			selected = i
		}
	}
	return m.openPicker(stateThemes, items, selected, "choose a theme")
}

// openPicker opens a list of the items, with the item selected.
func (m *model) openPicker(state state, items []pickerItem, selected int, placeholder string) tea.Cmd {
	m.state = state
	m.showHelp = false
	m.origin = m.viewport.YOffset()
	m.picker = newPicker(items, selected, pickerRows(m.height))

	m.input.Reset()
	m.input.Prompt = pickerPrompt
	m.input.Placeholder = placeholder
	m.setInputWidth()
	m.setViewportHeight()
	return m.input.Focus()
}

// pickerMoved shows what the selected item of the list stands for: the
// part of the page under the heading, or the page in the theme.
func (m *model) pickerMoved() tea.Cmd {
	i := m.picker.selected()
	if i < 0 {
		return nil
	}
	switch m.state {
	case stateOutline:
		m.viewport.SetYOffset(m.headingOffset(m.headings[i]))
	case stateThemes:
		return m.setTheme(m.themes[i].ID)
	case stateDocs:
		return m.switchTo(i)
	case stateBrowse, stateSearch:
	}
	return nil
}

// closePicker closes the list. If the choice is not accepted, the page
// goes back to what it was when the list opened.
func (m *model) closePicker(accept bool) tea.Cmd {
	state := m.state
	if accept && m.picker.selected() < 0 {
		accept = false
	}
	m.state = stateBrowse
	m.input.Blur()
	m.setViewportHeight()

	var cmd tea.Cmd
	switch {
	case state == stateOutline && accept:
		m.viewport.SetYOffset(m.headingOffset(m.headings[m.picker.selected()]))
	case state == stateOutline:
		m.viewport.SetYOffset(m.origin)
	case state == stateThemes && accept:
		cmd = m.showStatusMessage(statusMessage{"theme: " + m.theme, false})
	case state == stateThemes:
		cmd = m.setTheme(m.themeBefore)
	case state == stateDocs && !accept:
		cmd = m.switchTo(m.docsBefore)
	}
	m.current = nearestMatch(m.matches, m.viewport.YOffset())
	return cmd
}

// SEARCH

// startSearch opens the search bar.
func (m *model) startSearch() tea.Cmd {
	m.state = stateSearch
	m.origin = m.viewport.YOffset()
	m.input.Reset()
	m.input.Prompt = searchPrompt
	m.input.Placeholder = "search"
	m.setInputWidth()
	m.find("")
	return m.input.Focus()
}

// findQuery searches the page as the query is typed: when the text in the
// search bar changes, it searches again from where the search started.
func (m *model) findQuery() {
	if m.input.Value() == m.query {
		return
	}
	m.viewport.SetYOffset(m.origin)
	m.find(m.input.Value())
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
	if m.current < 0 {
		return
	}
	line := m.matches[m.current].line
	// A match under a pinned heading cannot be seen either.
	hidden := line-m.viewport.YOffset() < len(m.pinned())
	if m.viewport.YOffset() == top && !hidden {
		return
	}
	m.viewport.SetYOffset(line - m.viewport.Height()/3)
}

// VIEW

// statusBarView returns the status bar, in the text column: the input with
// a count, or a message on the left and how far down the page the view is
// on the right.
func (m model) statusBarView() string {
	var left, right string
	pager := m.styles.pager
	switch {
	case m.state == stateSearch:
		left = m.input.View()
	case m.picking():
		left = m.input.View()
		count := fmt.Sprintf("%d/%d", min(m.picker.cursor+1, len(m.picker.shown)), len(m.picker.shown))
		right = m.renderer.Styled(count, pager.Position)
	case m.statusMessage.message != "" && m.statusMessage.isError:
		left = m.renderer.Styled(m.statusMessage.message, pager.Error)
	case m.statusMessage.message != "":
		left = m.renderer.Styled(m.statusMessage.message, pager.Status)
	case m.query != "":
		left = m.renderer.Styled(m.searchSummary(), pager.Status)
	case len(m.docs) > 1:
		left = m.renderer.Styled(fmt.Sprintf("%d/%d  %s", m.cur+1, len(m.docs), printable(m.entry().name())), pager.Status)
	}
	if m.state == stateBrowse {
		right = m.renderer.Styled(fmt.Sprintf("%3.f%%", m.viewport.ScrollPercent()*100), pager.Position)
	}

	left = ansi.Truncate(left, max(0, m.page.Width-ansi.StringWidth(right)-1), "…")
	gap := max(1, m.page.Width-ansi.StringWidth(left)-ansi.StringWidth(right))
	return strings.Repeat(" ", m.margin()) + left + strings.Repeat(" ", gap) + right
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

// pickerView returns the open list, in the text column, below a rule.
func (m model) pickerView() string {
	pager := m.styles.pager
	style := func(s folio.Style) func(string) string {
		return func(text string) string { return m.renderer.Styled(text, s) }
	}
	width := max(m.page.Width, folio.MinMeasure)
	rows := m.picker.view(width, style(pager.Item), style(pager.SelectedItem), style(pager.ItemDetail))

	margin := strings.Repeat(" ", m.margin())
	lines := make([]string, 0, len(rows)+1)
	lines = append(lines, margin+m.renderer.Styled(strings.Repeat("─", width), pager.Border))
	for _, row := range rows {
		lines = append(lines, margin+row)
	}
	return strings.Join(lines, "\n")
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

	// The help can be wider than the text column. It starts at the column,
	// or further to the left if it does not fit on the screen.
	left := max(0, min(m.margin(), m.width-lipgloss.Width(help)))
	margin := strings.Repeat(" ", left)
	lines := strings.Split(help, "\n")
	for i, line := range lines {
		lines[i] = margin + ansi.Truncate(line, max(m.width-left, m.page.Width), "")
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
		key := entry[0] + strings.Repeat(" ", keyWidth+2-ansi.StringWidth(entry[0]))
		lines[i] = m.renderer.Styled(key, m.styles.pager.HelpKey) + m.renderer.Styled(entry[1], m.styles.pager.HelpText)
	}
	return strings.Join(lines, "\n")
}
