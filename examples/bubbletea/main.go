// The bubbletea example shows a document in a small Bubble Tea program: a
// viewport that scrolls a page, set again when the window changes size.
//
//	go run ./examples/bubbletea README.md
package main

import (
	"fmt"
	"os"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
)

type model struct {
	renderer *folio.Renderer
	doc      *folio.Document
	viewport viewport.Model
	err      error
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.viewport.SetWidth(msg.Width)
		m.viewport.SetHeight(msg.Height)
		m.setPage(msg.Width)
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

// setPage sets the document for the width of the window, in the middle of
// it. Bubble Tea brings the colors down to what the terminal can show.
func (m *model) setPage(width int) {
	r, err := m.renderer.With(folio.WithWidth(folio.Measure(width, 80)))
	if err != nil {
		m.err = err
		return
	}
	page, err := r.RenderDocument(m.doc)
	if err != nil {
		m.err = err
		return
	}
	margin := strings.Repeat(" ", folio.Margin(width, page.Width))
	lines := make([]string, len(page.Lines))
	for i, line := range page.Lines {
		lines[i] = margin + line
	}
	m.viewport.SetContentLines(lines)
}

func (m model) View() tea.View {
	content := m.viewport.View()
	if m.err != nil {
		content = m.err.Error()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: bubbletea FILE")
		os.Exit(2)
	}
	source, err := os.ReadFile(os.Args[1]) //nolint:gosec // the user names the file
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r, err := folio.New(folio.WithThemeName(folio.DefaultDarkTheme), folio.WithColorProfile(folio.TrueColor))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	m := model{renderer: r, doc: r.Parse(source), viewport: viewport.New()}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
