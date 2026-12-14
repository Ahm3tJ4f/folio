package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/charmbracelet/x/ansi"
)

// TestSelectedMatch checks that the match that the status bar counts is the
// match that the viewport highlights, also when the page scrolls.
func TestSelectedMatch(t *testing.T) {
	var doc strings.Builder
	for i := range 40 {
		fmt.Fprintf(&doc, "Paragraph %d has a word in it.\n\n", i+1)
	}
	m := newTestModel(t, doc.String())
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	m = update(t, m, keys("/", "w", "o", "r", "d", "enter")...)

	// The steps follow on from each other.
	tt := []struct {
		name string
		msgs []tea.Msg
	}{
		{name: "next match", msgs: keys("n", "n")},
		{name: "scroll down", msgs: keys("j", "j", "j", "j", "j")},
		{name: "next match after a scroll", msgs: keys("n")},
		{name: "page down", msgs: keys("space")},
		{name: "mouse wheel", msgs: []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelDown}}},
		{name: "bottom", msgs: keys("G")},
		{name: "bottom again", msgs: keys("N", "G")},
		{name: "top", msgs: keys("g")},
		{name: "previous match", msgs: keys("N")},
		{name: "up at the top", msgs: keys("g", "n", "k")},
	}
	for _, v := range tt {
		m = update(t, m, v.msgs...)
		want := -1
		if m.current >= 0 {
			want = m.matches[m.current].line
		}
		if got := selectedLine(m); got != want {
			t.Errorf("%s: expected the match on line %d to be selected, got line %d", v.name, want, got)
		}
	}
}

// TestOutline checks that the list of headings scrolls the page to the
// selected heading, and that esc brings the page back.
func TestOutline(t *testing.T) {
	var doc strings.Builder
	for i := range 6 {
		fmt.Fprintf(&doc, "## Section %d\n\n", i+1)
		for range 10 {
			doc.WriteString("A paragraph of the section.\n\n")
		}
	}
	m := newTestModel(t, doc.String())
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})

	m = update(t, m, keys("o", "down", "down")...)
	if m.state != stateOutline {
		t.Fatalf("expected the outline to be open, got %s", m.state)
	}
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[2].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[2].Line, got)
	}

	m = update(t, m, keys("esc")...)
	if m.state != stateBrowse || m.viewport.YOffset() != 0 {
		t.Errorf("expected the page to be back at the top, got %s at line %d", m.state, m.viewport.YOffset())
	}

	// The text that is typed filters the list.
	m = update(t, m, keys("o", "5", "enter")...)
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[4].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[4].Line, got)
	}

	// The next heading and the previous heading.
	m = update(t, m, keys("]", "[", "[")...)
	if got := m.page.SourceLine(m.viewport.YOffset() + 1); got != m.headings[3].Line {
		t.Errorf("expected line %d of the source below the top of the view, got %d", m.headings[3].Line, got)
	}
}

// TestThemes checks that the list of themes shows the page in the selected
// theme, and that esc brings the theme back.
func TestThemes(t *testing.T) {
	m := newTestModel(t, "# Title\n\nSome text.\n")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	before := strings.Join(m.page.Lines, "\n")

	m = update(t, m, keys("T", "t", "o", "k", "y", "o")...)
	if !strings.HasPrefix(m.theme, "tokyo-night") {
		t.Fatalf("expected a Tokyo Night theme, got %q", m.theme)
	}
	if strings.Join(m.page.Lines, "\n") == before {
		t.Error("expected the page to change with the theme")
	}

	m = update(t, m, keys("esc")...)
	if m.theme != folio.DefaultDarkTheme || strings.Join(m.page.Lines, "\n") != before {
		t.Errorf("expected the first theme and page to be back, got theme %q", m.theme)
	}

	m = update(t, m, keys("t")...)
	if m.theme != folio.DefaultLightTheme {
		t.Errorf("expected the light theme, got %q", m.theme)
	}
}

// TestReloadSettings checks that the pager sets the page again when the
// settings change: in a new style of the same theme, in a new theme, and
// in a new width.
func TestReloadSettings(t *testing.T) {
	settings := Settings{Theme: folio.DefaultDarkTheme, MaxWidth: 78}
	style := `{}`
	m := newTestModel(t, "# Title\n\n## Part\n\nSome text that is long enough to wrap at a narrow width.\n"+
		strings.Repeat("\n## More\n\nMore text.\n", 20))
	m.cfg.Reload = func() (Settings, error) { return settings, nil }
	m.cfg.LoadTheme = func(name string) (*folio.Theme, error) {
		theme, err := folio.LookupTheme(name)
		if err != nil {
			return nil, err
		}
		return theme.Patch([]byte(style))
	}
	m = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	page := func() string { return strings.Join(m.page.Lines, "\n") }
	before := page()

	style = `{"h2": {"uppercase": true, "size": "normal"}}`
	m = update(t, m, settingsChangedMsg{})
	if !strings.Contains(ansi.Strip(page()), "PART") || m.theme != folio.DefaultDarkTheme {
		t.Errorf("expected the new style in the same theme, got theme %s:\n%s", m.theme, ansi.Strip(page()))
	}

	// A theme that the user picks stays, while the settings name the
	// same theme as before.
	m = update(t, m, keys("t")...)
	m = update(t, m, settingsChangedMsg{})
	if m.theme != folio.DefaultLightTheme {
		t.Errorf("expected the theme that the user picked, got %s", m.theme)
	}
	settings.Theme = "dracula"
	m = update(t, m, settingsChangedMsg{})
	if m.theme != "dracula" {
		t.Errorf("expected the theme of the new settings, got %s", m.theme)
	}

	settings.MaxWidth = 40
	m = update(t, m, settingsChangedMsg{})
	if m.page.Width != 40 {
		t.Errorf("expected a column of 40 cells, got %d", m.page.Width)
	}

	// A reader at the end of the page stays at the end.
	m = update(t, m, keys("G")...)
	lines := len(m.page.Lines)
	style = `{"h2": {"uppercase": true, "rule": "below", "space_before": 3}}`
	m = update(t, m, settingsChangedMsg{})
	if len(m.page.Lines) <= lines || !m.viewport.AtBottom() {
		t.Error("expected the view to stay at the end of the page")
	}

	// A bad style keeps the page as it is, and says why.
	shown := page()
	style = `{"h2": {"colour": "red"}}`
	m = update(t, m, settingsChangedMsg{})
	if page() != shown || !m.statusMessage.isError || !strings.Contains(m.statusMessage.message, "colour") {
		t.Errorf("expected the page to stay and an error, got %+v", m.statusMessage)
	}
	if before == shown {
		t.Error("expected the page to change with the settings")
	}
}

// newTestModel returns a pager for the markdown.
func newTestModel(t *testing.T, markdown string) model {
	t.Helper()
	m, err := newModel(Config{
		Theme:      folio.DefaultDarkTheme,
		DarkTheme:  folio.DefaultDarkTheme,
		LightTheme: folio.DefaultLightTheme,
		MaxWidth:   78,
		Options:    []folio.Option{folio.WithColorProfile(folio.TrueColor)},
	}, []byte(markdown), nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// update gives the messages to the model, one after the other, and returns
// the model that they make.
func update(t *testing.T, m model, msgs ...tea.Msg) model {
	t.Helper()
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		var ok bool
		if m, ok = next.(model); !ok {
			t.Fatalf("expected a model, got %T", next)
		}
	}
	return m
}

// keys returns the messages of the keys being pressed.
func keys(names ...string) []tea.Msg {
	msgs := make([]tea.Msg, len(names))
	for i, name := range names {
		switch name {
		case "enter":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyDown}
		case "tab":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeyTab}
		case "space":
			msgs[i] = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		default:
			msgs[i] = tea.KeyPressMsg{Code: rune(name[0]), Text: name}
		}
	}
	return msgs
}

// selectedLine returns the line of the page that shows the selected match,
// or -1 if no line in view does.
func selectedLine(m model) int {
	style, _, _ := strings.Cut(m.styles.selected.Render("x"), "x")
	for i, line := range strings.Split(m.viewport.View(), "\n") {
		if strings.Contains(line, style) {
			return m.viewport.YOffset() + i
		}
	}
	return -1
}

// screenOf returns the row and the column of the text on the screen.
func screenOf(t *testing.T, m model, text string) (row, col int) {
	t.Helper()
	for i, line := range strings.Split(m.viewport.View(), "\n") {
		if c := strings.Index(ansi.Strip(line), text); c >= 0 {
			return i, ansi.StringWidth(ansi.Strip(line)[:c])
		}
	}
	t.Fatalf("expected %q on the screen", text)
	return 0, 0
}

// TestSelection checks the selection with the mouse: a drag selects the
// cells at both ends and the cells between them, a click selects nothing,
// a double click selects a word, and a triple click selects a line.
func TestSelection(t *testing.T) {
	m := newTestModel(t, "First paragraph of text.\n\nSecond paragraph, see example.com/a-b now.\n\nThird.\n")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	row, col := screenOf(t, m, "First")
	left := tea.MouseLeft
	defer func(old func(string) error) { writeClipboard = old }(writeClipboard)
	writeClipboard = func(string) error { return nil }

	// A press selects nothing, and a click copies nothing.
	m = update(t, m, tea.MouseClickMsg{X: col + 6, Y: row, Button: left})
	if m.selectedText() != "" || strings.Contains(m.View().Content, "\x1b[7m") {
		t.Errorf("expected no selection after a press, got %q", m.selectedText())
	}
	next, cmd := m.Update(tea.MouseReleaseMsg{X: col + 6, Y: row, Button: left})
	if m = next.(model); cmd != nil || m.selectedText() != "" {
		t.Errorf("expected a click to select and copy nothing, got %q", m.selectedText())
	}

	// Drag from "paragraph" on the first line to the "o" of "Second", two
	// lines down. The cells at both ends are selected. (The click before
	// is not the first click of a double click: it is too long ago.)
	m.sel.lastClick.at = m.sel.lastClick.at.Add(-time.Second)
	m = update(t, m,
		tea.MouseClickMsg{X: col + 6, Y: row, Button: left},
		tea.MouseMotionMsg{X: col + 3, Y: row + 2, Button: left},
	)
	if got, want := m.selectedText(), "paragraph of text.\n\nSeco"; got != want {
		t.Errorf("expected the selection %q, got %q", want, got)
	}
	if !strings.Contains(m.View().Content, "\x1b[7m") {
		t.Error("expected the view to show the selection in reverse video")
	}

	// Letting go copies the selection, and keeps it.
	next, cmd = m.Update(tea.MouseReleaseMsg{X: col + 3, Y: row + 2, Button: left})
	m = next.(model)
	if msg, ok := cmd().(copiedMsg); !ok || msg.text != "paragraph of text.\n\nSeco" {
		t.Errorf("expected the selection to be copied, got %+v", cmd())
	}
	if m.selectedText() == "" {
		t.Error("expected the selection to stay after the copy")
	}

	// A double click selects the word, with the characters that join
	// words. A third click selects the line. A fourth click starts again.
	row, col = screenOf(t, m, "example.com")
	m = update(t, m,
		tea.MouseClickMsg{X: col + 4, Y: row, Button: left},
		tea.MouseReleaseMsg{X: col + 4, Y: row, Button: left},
		tea.MouseClickMsg{X: col + 4, Y: row, Button: left},
	)
	if got := m.selectedText(); got != "example.com/a-b" {
		t.Errorf("expected a double click to select the word, got %q", got)
	}
	m = update(t, m,
		tea.MouseReleaseMsg{X: col + 4, Y: row, Button: left},
		tea.MouseClickMsg{X: col + 4, Y: row, Button: left},
	)
	if got := m.selectedText(); got != "Second paragraph, see example.com/a-b now." {
		t.Errorf("expected a triple click to select the line, got %q", got)
	}
	m = update(t, m,
		tea.MouseReleaseMsg{X: col + 4, Y: row, Button: left},
		tea.MouseClickMsg{X: col + 4, Y: row, Button: left},
	)
	if got := m.selectedText(); got != "" {
		t.Errorf("expected a fourth click to select nothing, got %q", got)
	}

	// A drag after a double click adds whole words.
	m.sel.lastClick = nil
	row, col = screenOf(t, m, "paragraph, see")
	m = update(t, m,
		tea.MouseClickMsg{X: col + 2, Y: row, Button: left},
		tea.MouseReleaseMsg{X: col + 2, Y: row, Button: left},
		tea.MouseClickMsg{X: col + 2, Y: row, Button: left},
		tea.MouseMotionMsg{X: col + 12, Y: row, Button: left},
	)
	if got := m.selectedText(); got != "paragraph, see" {
		t.Errorf("expected a drag after a double click to add words, got %q", got)
	}

	// When the terminal loses the focus during a drag, the selection
	// goes.
	m = update(t, m, tea.BlurMsg{})
	if m.selectedText() != "" || m.sel.pressed {
		t.Errorf("expected no selection after the focus is lost, got %q", m.selectedText())
	}
}

// TestSelectionScroll checks that a drag at the bottom row of the page
// scrolls the page, and that the selection grows with it.
func TestSelectionScroll(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "Paragraph %d.\n\n", i)
	}
	m := newTestModel(t, b.String())
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	row, col := screenOf(t, m, "Paragraph 0.")
	bottom := m.viewport.Height() - 1

	next, cmd := m.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft})
	m = next.(model)
	next, cmd = m.Update(tea.MouseMotionMsg{X: col, Y: bottom, Button: tea.MouseLeft})
	m = next.(model)
	if cmd == nil || !m.sel.scrolling {
		t.Fatal("expected a drag at the bottom row to start a scroll")
	}
	before := m.selectedText()
	for range 3 {
		next, _ = m.Update(selectScrollMsg{m.sel.scrollGen})
		m = next.(model)
	}
	if m.viewport.YOffset() != 3 || !strings.HasPrefix(m.selectedText(), before) || len(m.selectedText()) <= len(before) {
		t.Errorf("expected the page to scroll 3 lines and the selection to grow, got %d and %q", m.viewport.YOffset(), m.selectedText())
	}

	// Away from the edge, the scroll stops.
	m = update(t, m, tea.MouseMotionMsg{X: col, Y: bottom / 2, Button: tea.MouseLeft})
	next, _ = m.Update(selectScrollMsg{m.sel.scrollGen})
	if m = next.(model); m.viewport.YOffset() != 3 || m.sel.scrolling {
		t.Errorf("expected the scroll to stop, got %d", m.viewport.YOffset())
	}
}

// TestSelectionLink checks that a click on a hyperlink opens it, and that
// a drag over it does not.
func TestSelectionLink(t *testing.T) {
	m, err := newModel(Config{
		Theme: folio.DefaultDarkTheme, DarkTheme: folio.DefaultDarkTheme, LightTheme: folio.DefaultLightTheme,
		MaxWidth: 78,
		Options:  []folio.Option{folio.WithColorProfile(folio.TrueColor), folio.WithLinks(folio.LinksHyperlink)},
	}, []byte("Read [the guide](https://example.com/guide) and [this](file:///etc/hosts).\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	opened := ""
	defer func(old func(string) error) { browse = old }(browse)
	browse = func(url string) error { opened = url; return nil }

	row, col := screenOf(t, m, "the guide")
	m = update(t, m, tea.MouseClickMsg{X: col + 2, Y: row, Button: tea.MouseLeft})
	next, cmd := m.Update(tea.MouseReleaseMsg{X: col + 2, Y: row, Button: tea.MouseLeft})
	if m = next.(model); cmd == nil {
		t.Fatal("expected a click on a link to open it")
	}
	cmd()
	if opened != "https://example.com/guide" {
		t.Errorf("expected the link to open, got %q", opened)
	}

	// A link to a file does not open: a document can link to a program.
	row, col = screenOf(t, m, "this")
	m = update(t, m, tea.MouseClickMsg{X: col + 1, Y: row, Button: tea.MouseLeft})
	if _, cmd = m.Update(tea.MouseReleaseMsg{X: col + 1, Y: row, Button: tea.MouseLeft}); cmd != nil {
		t.Error("expected a link to a file not to open")
	}
}

// TestReverse checks that the selection keeps the colors of the text, and
// stays in reverse video after each change of style.
func TestReverse(t *testing.T) {
	got := reverse("a\x1b[31mb\x1b[0mc")
	want := "\x1b[7ma\x1b[31m\x1b[7mb\x1b[0m\x1b[7mc\x1b[27m"
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
	if linkAt("ab\x1b]8;;https://x.y\x07cd\x1b]8;;\x07ef", 2) != "https://x.y" || linkAt("ab\x1b]8;;https://x.y\x07cd\x1b]8;;\x07ef", 4) != "" {
		t.Error("expected the link at the columns of its text only")
	}
}

// TestRemote checks the requests that programs send to a viewer: show
// documents, change them, add to them, move the view, and close them.
func TestRemote(t *testing.T) {
	m, err := newModel(Config{
		Theme: folio.DefaultDarkTheme, MaxWidth: 78, Viewer: "test",
		Options: []folio.Option{folio.WithColorProfile(folio.TrueColor)},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	if !strings.Contains(ansi.Strip(m.viewport.View()), "Waiting for a document") {
		t.Fatal("expected the welcome page")
	}

	send := func(req remote.Request) remote.Response {
		t.Helper()
		reply := make(chan remote.Response, 1)
		m = update(t, m, remoteMsg{req: req, reply: reply})
		return <-reply
	}

	var long strings.Builder
	long.WriteString("# Design notes\n\n")
	for i := range 30 {
		fmt.Fprintf(&long, "## Part %d\n\nText of part %d.\n\n", i+1, i+1)
	}
	resp := send(remote.Request{Cmd: remote.CmdShow, Markdown: long.String()})
	if !resp.OK || resp.ID != "design-notes" || m.entry().title != "Design notes" {
		t.Fatalf("expected the document design-notes, got %+v", resp)
	}

	resp = send(remote.Request{Cmd: remote.CmdShow, Title: "Plan", Markdown: "# Plan\n\nStep one.\n"})
	if resp.ID != "plan" || m.cur != 1 || len(resp.Status.Documents) != 2 {
		t.Fatalf("expected a second document in view, got %+v", resp)
	}

	// A document in the background does not take the view.
	resp = send(remote.Request{Cmd: remote.CmdShow, ID: "log", Markdown: "Started.\n", Background: true})
	if m.cur != 1 || resp.ID != "log" {
		t.Errorf("expected the view to stay on the plan, got document %d", m.cur)
	}

	// Text that is added shows at once, and a reader at the bottom
	// follows it.
	send(remote.Request{Cmd: remote.CmdShow, ID: "plan", Markdown: "\nStep two.\n", Append: true})
	if !strings.Contains(string(m.entry().content), "Step one.\n\nStep two.") {
		t.Errorf("expected the text to be added, got %q", m.entry().content)
	}

	// Go to a section of the first document.
	resp = send(remote.Request{Cmd: remote.CmdGoto, ID: "design-notes", Section: "part 20"})
	if !resp.OK || resp.Status.View.ID != "design-notes" || resp.Status.View.Slug != "part-20" {
		t.Errorf("expected the view at part 20, got %+v, %+v", resp, resp.Status.View)
	}
	resp = send(remote.Request{Cmd: remote.CmdGoto, Section: "nothing like this"})
	if resp.OK || !strings.Contains(resp.Error, "section not found") {
		t.Errorf("expected an error for a missing section, got %+v", resp)
	}

	// The place in a document is kept while the reader reads another one.
	m = update(t, m, keys("tab")...)
	m = update(t, m, keys("tab", "tab")...)
	if got := m.status().View.Slug; m.cur != 0 || got != "part-20" {
		t.Errorf("expected to be back at part 20 of the first document, got %d, %q", m.cur, got)
	}

	resp = send(remote.Request{Cmd: remote.CmdTheme, Theme: "gruvbox-light"})
	if !resp.OK || m.theme != "gruvbox-light" {
		t.Errorf("expected the theme to change, got %+v", resp)
	}
	if resp := send(remote.Request{Cmd: remote.CmdTheme, Theme: "no-such-theme"}); resp.OK {
		t.Error("expected an error for a missing theme")
	}

	resp = send(remote.Request{Cmd: remote.CmdClose, ID: "plan"})
	if !resp.OK || len(resp.Status.Documents) != 2 || m.entry().id != "design-notes" {
		t.Errorf("expected the plan to be closed, got %+v", resp.Status.Documents)
	}
	if resp := send(remote.Request{Cmd: "dance"}); resp.OK || !strings.Contains(resp.Error, "unknown command") {
		t.Errorf("expected an error for an unknown command, got %+v", resp)
	}
}

// TestPinnedHeadings checks the headings that stay at the top of the view:
// when they pin, when the next section takes their place, the key that
// turns them off, a click on one, and a match under one.
func TestPinnedHeadings(t *testing.T) {
	defer func(old func(string) error) { writeClipboard = old }(writeClipboard)
	writeClipboard = func(string) error { return nil }

	var b strings.Builder
	b.WriteString("# Guide\n\nThe title of the document is not pinned.\n\n## Install\n\n")
	for i := range 30 {
		fmt.Fprintf(&b, "Line %d of install.\n\n", i)
	}
	b.WriteString("### macOS\n\n")
	for i := range 30 {
		fmt.Fprintf(&b, "Line %d of macOS.\n\n", i)
	}
	b.WriteString("## Use\n\n")
	for i := range 30 {
		fmt.Fprintf(&b, "Line %d of use.\n\n", i)
	}

	m := newTestModel(t, b.String())
	m.cfg.PinHeadings = true
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	lineOf := func(text string) int {
		t.Helper()
		for i, line := range m.page.Lines {
			big, ok := m.page.BigHeadingAt(i)
			if strings.Contains(ansi.Strip(line), text) || ok && big.Text == text {
				return i
			}
		}
		t.Fatalf("no line with %q", text)
		return 0
	}
	rows := func() []string {
		return strings.Split(ansi.Strip(m.View().Content), "\n")
	}
	pinnedText := func() []string {
		var texts []string
		for i := range m.pinned() {
			texts = append(texts, strings.TrimSpace(strings.TrimRight(rows()[i], "─ ")))
		}
		return texts
	}
	scrollTo := func(line int) {
		m.viewport.SetYOffset(line)
	}

	if got := pinnedText(); len(got) != 0 {
		t.Errorf("expected no pinned heading at the top, got %q", got)
	}
	scrollTo(lineOf("Line 10 of install."))
	if got := pinnedText(); strings.Join(got, "|") != "Install" {
		t.Errorf("expected Install pinned, got %q", got)
	}
	scrollTo(lineOf("Line 10 of macOS."))
	if got := pinnedText(); strings.Join(got, "|") != "Install|◆ macOS" {
		t.Errorf("expected Install and macOS pinned, got %q", got)
	}
	// When the next section reaches the top, its heading shows in its
	// place, and the old ones go.
	scrollTo(lineOf("Use"))
	if got := pinnedText(); len(got) != 0 {
		t.Errorf("expected no pinned heading at the next section, got %q", got)
	}

	// While the big letters of the next section are in view, no heading
	// is pinned over them. When they are gone, their heading pins.
	use, _ := m.page.BigHeadingAt(lineOf("Use"))
	scrollTo(use.First + 1)
	if got := pinnedText(); len(got) != 0 {
		t.Errorf("expected no pinned heading over big letters, got %q", got)
	}
	scrollTo(use.Last + 1)
	if got := pinnedText(); strings.Join(got, "|") != "Use" {
		t.Errorf("expected Use pinned after its big letters, got %q", got)
	}

	// A search finds the words of big letters, once, on the middle line.
	m.find("use")
	found := false
	for _, mt := range m.matches {
		if mt.line >= use.First && mt.line <= use.Last {
			if found || mt.line != (use.First+use.Last)/2 {
				t.Errorf("expected one match on the middle line %d, got line %d", (use.First+use.Last)/2, mt.line)
			}
			found = true
		}
	}
	if !found {
		t.Error("expected a match for the words of the big letters")
	}
	m.find("")

	// A selection over big letters copies the words of the heading.
	m.sel.anchor, m.sel.focus, m.sel.set = point{line: use.First + 1}, point{line: use.Last + 2, col: 4}, true
	if got := m.selectedText(); !strings.HasPrefix(got, "Use\n") || strings.ContainsAny(got, "▀▄█") {
		t.Errorf("expected the words of the heading in the copy, got %q", got)
	}
	m.sel.clear()

	// A click on a pinned heading goes to it.
	scrollTo(lineOf("Line 20 of macOS."))
	m = update(t, m, tea.MouseClickMsg{X: 10, Y: 1, Button: tea.MouseLeft})
	if want := lineOf("macOS") - 1; m.viewport.YOffset() != want || m.sel.set {
		t.Errorf("expected the click to go to macOS at %d without a selection, got %d", want, m.viewport.YOffset())
	}

	// A drag over the pinned headings selects up to the first line that
	// the reader sees, and scrolls up.
	scrollTo(lineOf("Line 10 of macOS."))
	m = update(t, m, tea.MouseClickMsg{X: 10, Y: 8, Button: tea.MouseLeft})
	m = update(t, m, tea.MouseMotionMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	if m.sel.focus.line != m.firstSeen() || m.sel.scrollDir != -1 {
		t.Errorf("expected the selection to end at line %d and to scroll up, got line %d and direction %d", m.firstSeen(), m.sel.focus.line, m.sel.scrollDir)
	}
	m = update(t, m, tea.MouseReleaseMsg{X: 10, Y: 0, Button: tea.MouseLeft})
	m.sel.clear()

	// A heading that the reader goes to shows without the heading of the
	// section before it above it.
	scrollTo(lineOf("Line 25 of macOS."))
	m = update(t, m, keys("]")...)
	if got := pinnedText(); len(got) != 0 || m.viewport.YOffset() != use.First-1 {
		t.Errorf("expected Use at the top without pinned headings, got %q at %d", got, m.viewport.YOffset())
	}

	// A match under a pinned heading moves into view.
	scrollTo(lineOf("Line 12 of macOS.") - 1)
	m.find("Line 12 of macOS")
	m.current = 0
	scrollTo(lineOf("Line 12 of macOS.") - 1)
	m.showMatch(m.viewport.YOffset())
	if row := lineOf("Line 12 of macOS.") - m.viewport.YOffset(); row < len(m.pinned()) {
		t.Errorf("expected the match below the pinned headings, got row %d with %d pinned", row, len(m.pinned()))
	}

	// A line that a program goes to shows below the pinned headings, and
	// the viewer status reports the first line that the reader sees.
	// The lines of a paragraph start with the space above it.
	target := m.page.LineOf(m.page.SourceLine(lineOf("Line 25 of macOS.")))
	if err := m.moveTo("", m.page.SourceLine(target)); err != nil {
		t.Fatal(err)
	}
	if row := target - m.viewport.YOffset(); row != len(m.pinned()) || row != 2 {
		t.Errorf("expected the line at row 2, below 2 pinned headings, got row %d with %d pinned", row, len(m.pinned()))
	}
	if got, want := m.status().View.FirstLine, m.page.SourceLine(target); got != want {
		t.Errorf("expected the first line seen, %d, in the status, got %d", want, got)
	}

	// The key p turns them off, and on again.
	scrollTo(lineOf("Line 10 of macOS."))
	m = update(t, m, keys("p")...)
	if got := pinnedText(); len(got) != 0 || !strings.Contains(m.statusMessage.message, "not pinned") {
		t.Errorf("expected no pinned heading after p, got %q and %q", got, m.statusMessage.message)
	}
	m = update(t, m, keys("p")...)
	if got := pinnedText(); len(got) != 2 {
		t.Errorf("expected the pinned headings back after p, got %q", got)
	}
}

// TestPinSettings checks that a choice of the reader with the key p stays
// when other settings change, and that a change of the setting wins.
func TestPinSettings(t *testing.T) {
	settings := Settings{Theme: folio.DefaultDarkTheme, MaxWidth: 78, PinHeadings: true}
	m := newTestModel(t, "# Title\n\n## Part\n\nText.\n")
	m.cfg.PinHeadings, m.settingPins = true, true
	m.cfg.Reload = func() (Settings, error) { return settings, nil }
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})

	m = update(t, m, keys("p")...)
	m = update(t, m, settingsChangedMsg{})
	if m.cfg.PinHeadings {
		t.Error("expected the choice of the reader to stay when the setting did not change")
	}
	settings.PinHeadings = false
	m = update(t, m, settingsChangedMsg{})
	settings.PinHeadings = true
	m = update(t, m, settingsChangedMsg{})
	if !m.cfg.PinHeadings {
		t.Error("expected a change of the setting to turn pinned headings on")
	}
}

// TestHeadingPins checks which headings can be pinned: not a first
// heading that holds all the others.
func TestHeadingPins(t *testing.T) {
	tests := []struct {
		markdown string
		want     []int
	}{
		{"# Title\n\n## A\n\n## B\n", []int{2, 2}},
		{"## Section\n\n### A\n\n### B\n", []int{3, 3}},
		{"# One\n\n## A\n\n# Two\n", []int{1, 2, 1}},
		{"## A\n\n## B\n", []int{2, 2}},
		{"Text only.\n", nil},
	}
	for _, tt := range tests {
		r, err := folio.New()
		if err != nil {
			t.Fatal(err)
		}
		doc := r.Parse([]byte(tt.markdown))
		page, err := r.RenderDocument(doc)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, p := range headingPins(page, doc.Outline()) {
			got = append(got, p.level)
		}
		if fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("%q: expected the levels %v, got %v", tt.markdown, tt.want, got)
		}
	}
}

// TestHelpFits checks that the help shows all its text in a terminal of 80
// columns, also where it is wider than the text column.
func TestHelpFits(t *testing.T) {
	m := newTestModel(t, "# Title\n\nText.\n")
	m.cfg.MaxWidth = 60
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 30})
	m = update(t, m, keys("?")...)
	help := ansi.Strip(m.helpView())
	for _, entries := range helpColumns {
		for _, entry := range entries {
			if !strings.Contains(help, entry[1]) {
				t.Errorf("expected %q in the help", entry[1])
			}
		}
	}
	for line := range strings.SplitSeq(help, "\n") {
		if w := ansi.StringWidth(line); w > 80 {
			t.Errorf("expected the help in 80 columns, got a line of %d: %q", w, line)
		}
	}
}
